package home

import (
	"context"
	"image"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/lib/musicassistant"
	"github.com/HuskerMinion/techo5/echod/internal/lib/radiometa"
)

// A BBC network that Music Assistant plays here, from its BBC Sounds provider, has the BBC's page (look.go):
// the network's color and roundel, its schedule and its programme's picture (bbc_look.go).
//
// Over Sendspin a track is a title, an artist and an album, and nothing says it is the BBC's. What does
// is the album: BBC Sounds names the network there. Live, it is the network as the BBC names it ("BBC
// Radio 4") and the title is the slot and the programme ("16:30 - 17:00 • The Kitchen Cabinet"). An
// episode on demand has the network without BBC ("Radio 3") and the programme and the episode for its
// title ("Choral Evensong • A Service for Advent"). "Radio 3" alone could be anybody's album, so an
// episode is only taken as the BBC's with that title's shape too.
//
// A podcast's episode (Newscast, Americast) says less still: its title is the episode alone, and the
// album is the title again. Music Assistant knows more, and with a token for it (config.MusicAssistant)
// the device asks it what its player plays: a bbc_sounds URI, the podcast, and the network it gives
// for the episode ("Radio 3", or "News", which has no network's page). That is asked once for each track
// with a length, whatever its artist: Music Assistant leaves out an episode's empty artist rather than
// clear it, so over Sendspin an episode can come with the artist of what played before it.
//
// Live, the page is the network's own: its schedule, the programme on now and what is next, asked of
// the BBC by the poller (refreshBBC). On demand the schedule is not what plays: the page is the episode, its
// picture Music Assistant's, and how far through it is, from Music Assistant's position. An episode of
// no network is drawn as BBC Sounds, in its orange.

// maBBCSlot is the start of a live BBC Sounds title: the programme's slot, "16:30 - 17:00 • ".
var maBBCSlot = regexp.MustCompile(`^\d{1,2}:\d{2}\s*[-–]\s*\d{1,2}:\d{2}\s*•\s*`)

// maBBCSep is what BBC Sounds puts between a programme and its episode in a title.
const maBBCSep = " • "

// maBBCListingDate is the date BBC Sounds puts at the end of an episode's listing: " · 1 Apr 2026".
var maBBCListingDate = regexp.MustCompile(`\s+·\s+\d{1,2} \S+ \d{4}$`)

// maBBCListing is the podcast and the episode of a podcast episode's track as Music Assistant's BBC
// Sounds names it since its naming was made one (its naming.py). The episode's listing is the episode,
// its synopsis and its date ("1026: As simple as do-re-mi: The year is 1026 · 1 Apr 2026"), and one of
// the title and the album is the podcast and the other the podcast and the listing, "Key Changes • 1026:
// …": the podcast is the title and the listing the album's for the episode played, and the other way
// about for the next in the queue. The episode comes without the date; ok is false for any other track.
func maBBCListing(title, album string) (podcast, episode string, ok bool) {
	title, album = strings.TrimSpace(title), strings.TrimSpace(album)
	if title == "" || album == "" {
		return "", "", false
	}
	podcast = title
	listing, ok := strings.CutPrefix(album, title+maBBCSep)
	if !ok {
		podcast, ok = strings.CutSuffix(title, maBBCSep+album)
		listing = album
	}
	if !ok || strings.TrimSpace(podcast) == "" {
		return "", "", false
	}
	episode = strings.TrimSpace(maBBCListingDate.ReplaceAllString(listing, ""))
	return strings.TrimSpace(podcast), episode, episode != ""
}

// maBBCTrack is a Music Assistant track that is a BBC network's: which network, and whether it is an
// episode on demand rather than the network live.
type maBBCTrack struct {
	st       radiometa.Station // zero for an episode of no network the BBC has a page for
	onDemand bool
	podcast  string // the podcast an episode is of, where Music Assistant said
	// episode is the episode where the track's album gave it (maBBCListing); empty when the title is the
	// episode, as it was before.
	episode string
}

// maBBCOf is the BBC network a Music Assistant track is, from its title and album as Sendspin gives them;
// ok is false for anything else. live is the track having no length, which is known only once its
// position has come: a slot in the title is live whatever has come yet.
func maBBCOf(title, album string, live bool) (t maBBCTrack, ok bool) {
	title = strings.TrimSpace(title)
	if title == "" || strings.TrimSpace(album) == "" {
		return maBBCTrack{}, false
	}
	if live || maBBCSlot.MatchString(title) {
		st, ok := radiometa.BBCNetworkNamed(album, false)
		return maBBCTrack{st: st}, ok
	}
	if !strings.Contains(title, maBBCSep) {
		return maBBCTrack{}, false
	}
	st, ok := radiometa.BBCNetworkNamed(album, true)
	return maBBCTrack{st: st, onDemand: true}, ok
}

// maOrigin is where a Music Assistant track comes from and what kind of media it is there, as Music
// Assistant says over Sendspin since it was taught to (bbc_sounds://radio/bbc_6music, "radio";
// bbc_sounds://podcast_episode/p0abc123, "podcast_episode"); zero from one that does not say.
type maOrigin struct{ uri, kind string }

// maKindEpisode is the media type of a podcast's episode, as Music Assistant names it.
const maKindEpisode = "podcast_episode"

// maBBCByURI places a track by its uri, with nothing to guess from its title or to ask Music Assistant:
// a station live is the network its id names, and an episode is BBC Sounds' and the network the BBC
// gives its programme id (maBBCNetworkOf). known is false where the uri does not settle it (none was
// given, or a kind of the BBC's that is neither), and the track is placed as it was before.
func maBBCByURI(title, album string, o maOrigin) (t maBBCTrack, ok, known bool) {
	if o.uri == "" {
		return maBBCTrack{}, false, false
	}
	if maServiceOf(o.uri) != maServiceBBCSounds {
		return maBBCTrack{}, false, true
	}
	id := o.uri[strings.LastIndex(o.uri, "/")+1:]
	switch o.kind {
	case media.MediaTypeRadio:
		st, ok := radiometa.BBCKnown(id)
		return maBBCTrack{st: st}, ok, true
	case maKindEpisode:
		t := maBBCTrack{onDemand: true}
		if old, ok := maBBCOf(title, album, false); ok && old.onDemand {
			// A programme's episode, its network in the album ("Radio 3").
			t = old
		} else if podcast, episode, listed := maBBCListing(title, album); listed {
			t.podcast, t.episode = podcast, episode
		} else if ep, said := maBBCEpisodeFor(title); said {
			// Named as Music Assistant's BBC Sounds named an episode before: only it knows the podcast.
			t.podcast = ep.podcast
		}
		if t.st.ID == "" {
			t.st = maBBCNetworkOf(id, t.podcast)
		}
		return t, true, true
	}
	return maBBCTrack{}, false, false
}

// maBBCTrackOf is maBBCOf, and for a track it cannot place that may be a podcast's episode, what Music
// Assistant said of it (maBBCEpisodeFor), once it has. The artist is not asked about: it may be stale.
// A track whose uri Music Assistant gave is placed by that instead (maBBCByURI).
//
// An episode BBC Sounds lists in its album (maBBCListing) is the BBC's without asking, but only Music
// Assistant knows its network: until it has said, or where it cannot be asked, the episode has BBC
// Sounds' own page.
func maBBCTrackOf(title, album string, live bool, o maOrigin) (maBBCTrack, bool) {
	if t, ok, known := maBBCByURI(title, album, o); known {
		return t, ok
	}
	if t, ok := maBBCOf(title, album, live); ok {
		return t, true
	}
	if live || strings.TrimSpace(title) == "" {
		return maBBCTrack{}, false
	}
	podcast, episode, listed := maBBCListing(title, album)
	ep, said := maBBCEpisodeFor(title)
	if !listed && !said {
		return maBBCTrack{}, false
	}
	t := maBBCTrack{onDemand: true, podcast: ep.podcast, episode: episode}
	if t.podcast == "" {
		t.podcast = podcast
	}
	t.st = ep.st
	if t.st.ID == "" {
		t.st, _ = radiometa.BBCNetworkNamed(ep.network, true)
	}
	return t, true
}

// maBBCPlaying is the BBC network of the Music Assistant track on the page in s, carried or held.
func maBBCPlaying(s playingSnapshot) (maBBCTrack, bool) {
	switch whosePlaying(s, false) {
	case playingCarried:
		return maBBCTrackOf(s.extTitle, s.extAlbum, s.extLive, maOrigin{s.extURI, s.extKind})
	case playingHeld:
		return maBBCTrackOf(s.heldTitle, s.heldAlbum, s.heldLive, maOrigin{s.heldURI, s.heldKind})
	}
	return maBBCTrack{}, false
}

// maBBC is the network's page as the poller last made it (meta's, refreshBBC), and the episode's made
// from it, kept while the episode and its picture stay the same so the page is not a new one each frame.
var maBBC struct {
	mu sync.Mutex
	m  meta

	episode        *Look
	episodeOf      *Look  // the network's page it was made from
	episodeFor     string // its title
	episodePodcast string
	episodeText    string // the episode, where the album gave it
	episodeArt     *image.RGBA
}

// maBBCWanted is told when a page is wanted for a network the poller has not made one for yet; it has
// the poller look now rather than at its next tick. Tests put their own in.
var maBBCWanted = func() { Get().pokeMeta() }

// refreshMABBC is refreshMeta for the BBC network Music Assistant plays here, if it plays one.
func (f *Feature) refreshMABBC(ctx context.Context) {
	t, ok := maBBCPlaying(snapshotOf(media.Get()))
	maBBC.mu.Lock()
	cur := maBBC.m
	maBBC.mu.Unlock()
	if !ok || t.st.ID == "" {
		// Nothing of the BBC's, or an episode of no network: no network's page to keep.
		if cur.bbc.look != nil {
			maBBC.mu.Lock()
			maBBC.m = meta{}
			maBBC.mu.Unlock()
			f.Changed.Emit(struct{}{})
		}
		return
	}
	next := cur
	if cur.st.ID != t.st.ID {
		next = meta{st: t.st}
	}
	// An episode on demand is drawn with Music Assistant's picture, not the programme's on now.
	if refreshBBC(ctx, &next, time.Now(), !t.onDemand) {
		defer f.pokeMeta()
	}
	maBBC.mu.Lock()
	maBBC.m = next
	maBBC.mu.Unlock()
	if next.bbc.look != cur.bbc.look {
		slog.Info("music assistant: a BBC network's page", "service", t.st.ID, "on demand", t.onDemand)
		f.Changed.Emit(struct{}{})
	}
}

// maBBCLook is the page for t, a track titled title with Music Assistant's picture art; nil until the
// poller has made the network's.
func maBBCLook(t maBBCTrack, title string, art *image.RGBA) *Look {
	maBBC.mu.Lock()
	defer maBBC.mu.Unlock()
	var base *Look
	switch {
	case t.st.ID == "":
		// An episode of no network: BBC Sounds' own, in its orange (a look with no accent).
		base = &maBBCSounds
	case maBBC.m.st.ID == t.st.ID:
		base = maBBC.m.bbc.look
	}
	if base == nil {
		maBBCWanted()
		// Drawn now from what was kept of the network, where anything was, rather than once the poller
		// has asked the BBC; the poller fills in its schedule.
		kept, ok := bbcKeptPage(t.st)
		if !ok {
			return nil
		}
		maBBC.m = meta{st: t.st, bbc: kept}
		base = kept.look
	}
	if !t.onDemand {
		return base
	}
	if maBBC.episode != nil && maBBC.episodeOf == base && maBBC.episodeFor == title &&
		maBBC.episodePodcast == t.podcast && maBBC.episodeText == t.episode && maBBC.episodeArt == art {
		return maBBC.episode
	}
	l := *base
	programme, episode := maEpisodeLines(t.podcast, title)
	if t.episode != "" {
		programme, episode = t.podcast, t.episode
	}
	l.On = radiometa.Programme{Title: programme, Subtitle: episode}
	l.Next = radiometa.Programme{}
	l.Art = art
	l.OnDemand = true
	maBBC.episode, maBBC.episodeOf, maBBC.episodeFor, maBBC.episodePodcast, maBBC.episodeArt = &l, base, title, t.podcast, art
	maBBC.episodeText = t.episode
	return &l
}

// maBBCSounds is the page an episode of no network is drawn on: BBC Sounds', with no roundel.
var maBBCSounds = Look{Name: "BBC Sounds"}

// maEpisodeLines is an episode's programme and the episode itself, from the podcast Music Assistant
// named, if it did, and the title: "Americast • Rubio v Vance" of Americast is Americast and Rubio v
// Vance, as is a title that is only the episode's.
func maEpisodeLines(podcast, title string) (programme, episode string) {
	title, podcast = strings.TrimSpace(title), strings.TrimSpace(podcast)
	if podcast == "" {
		p, e, _ := strings.Cut(title, maBBCSep)
		return strings.TrimSpace(p), strings.TrimSpace(e)
	}
	if p, e, ok := strings.Cut(title, maBBCSep); ok && sameTitle(p, podcast) {
		return podcast, strings.TrimSpace(e)
	}
	if sameTitle(title, podcast) {
		return podcast, ""
	}
	return podcast, title
}

// withMABBC puts the BBC's page on r, a Music Assistant track titled title from album, where it is the
// BBC's.
func withMABBC(r Radio, title, album string, live bool, o maOrigin) Radio {
	t, ok := maBBCTrackOf(title, album, live, o)
	if !ok {
		return r
	}
	look := maBBCLook(t, title, r.Art)
	if look == nil {
		return r
	}
	r.Look, r.Music = look, t.st.Music
	// The title is kept, as what the track's position and the star go by; the page shows a song only
	// when it is one, not the programme Music Assistant names.
	r.NotSong = t.onDemand || maBBCSlot.MatchString(strings.TrimSpace(title)) || sameTitle(title, look.On.Title)
	return r
}

// maBBCEpisode is what Music Assistant said of a track that may be a podcast's episode: whether it is
// BBC Sounds', the network it gives the episode ("Radio 3", "News") and the podcast's name.
type maBBCEpisode struct {
	bbc              bool
	network, podcast string
	// st is the network as the BBC gave it for the episode (bbcEpisodeNetwork), where it did: Music
	// Assistant's BBC Sounds names a podcast episode's network nowhere since its naming was made one.
	st radiometa.Station
}

// maEpisode is the episode asked about last, kept by its title as maSource keeps a track's service: a
// title asked about once stays answered.
var maEpisode struct {
	mu     sync.Mutex
	title  string
	known  bool
	ep     maBBCEpisode
	asking bool
}

// maBBCEpisodeFor is what Music Assistant said of the track titled title, ok once it has said it is BBC
// Sounds'. A title not asked about yet is asked about in the background, when the device has a token for
// Music Assistant; the answer has the page and the poller look again.
func maBBCEpisodeFor(title string) (maBBCEpisode, bool) {
	maEpisode.mu.Lock()
	defer maEpisode.mu.Unlock()
	if title == maEpisode.title {
		return maEpisode.ep, maEpisode.known && maEpisode.ep.bbc
	}
	if !maEpisodeCanAsk() {
		return maBBCEpisode{}, false
	}
	maEpisode.title, maEpisode.known, maEpisode.ep = title, false, maBBCEpisode{}
	if !maEpisode.asking {
		maEpisode.asking = true
		go maEpisodeLookup()
	}
	return maBBCEpisode{}, false
}

// maEpisodeCanAsk is whether Music Assistant can be asked; tests put their own in.
var maEpisodeCanAsk = func() bool { return config.Get().MusicAssistant.Set() }

// maEpisodeLookup finds out about maEpisode.title, and whatever title is asked about while it runs,
// until it has caught up with the last.
func maEpisodeLookup() {
	for {
		maEpisode.mu.Lock()
		title := maEpisode.title
		maEpisode.mu.Unlock()

		ep := maEpisodeAsk(title)

		maEpisode.mu.Lock()
		if maEpisode.title != title {
			maEpisode.mu.Unlock()
			continue
		}
		maEpisode.known, maEpisode.ep, maEpisode.asking = true, ep, false
		maEpisode.mu.Unlock()
		if ep.bbc {
			slog.Info("music assistant: a BBC Sounds episode", "podcast", ep.podcast, "network", ep.st.ID)
			maBBCWanted()
			maSourceFound()
		}
		return
	}
}

// maEpisodeAsk asks Music Assistant what this device's player plays, until it names title or the tries
// run out (Music Assistant can tell Sendspin of a track before its player says it), and, for a BBC Sounds
// episode, the episode itself for its podcast and network. Tests put their own in.
var maEpisodeAsk = func(title string) maBBCEpisode {
	m := config.Get().MusicAssistant
	own, err := media.LibraryPlayerIDs()
	if err != nil || !m.Set() {
		return maBBCEpisode{}
	}
	c := musicassistant.Client{URL: m.URL, Token: m.Token}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var cur *musicassistant.CurrentMedia
	for try := 0; try < maLookupTries; try++ {
		if try > 0 {
			maLookupWait()
		}
		p, err := c.Player(ctx, own...)
		if err != nil {
			slog.Info("music assistant: asking what plays here", "err", err)
			return maBBCEpisode{}
		}
		if p.Current != nil && maSameEpisode(p.Current.Title, title) {
			cur = p.Current
			break
		}
	}
	if cur == nil || cur.MediaType != "podcast_episode" || maServiceOf(cur.URI) != maServiceBBCSounds {
		return maBBCEpisode{}
	}
	item, err := c.ItemByURI(ctx, cur.URI)
	if err != nil {
		slog.Info("music assistant: asking for the episode", "err", err)
		return maBBCEpisode{bbc: true}
	}
	ep := maBBCEpisode{bbc: true, network: item.Name}
	if item.Podcast != nil {
		ep.podcast = item.Podcast.Name
	}
	// The episode's network, from the BBC by its programme id, the last part of the URI.
	programme := cur.URI[strings.LastIndex(cur.URI, "/")+1:]
	if svc, st, ok, err := bbcEpisodeNetwork(ctx, programme); err != nil {
		slog.Info("radio: asking the BBC for an episode's network", "programme", programme, "err", err)
	} else if ok {
		ep.st = st
	} else {
		slog.Info("radio: the BBC episode's network has no page", "programme", programme, "network", svc)
	}
	return ep
}

// maBBCNetworks are the networks the BBC gave episodes, by programme id, as maEpisode keeps what Music
// Assistant said: the episodes of a day, asked about once each.
var maBBCNetworks struct {
	mu     sync.Mutex
	m      map[string]maBBCNetworkAnswer
	asking map[string]bool
	// lookups are the asks under way, for a test to wait on.
	lookups sync.WaitGroup
}

// maBBCNetworkAnswer is what the BBC said of an episode: its network, zero for none it has a page for;
// or, with failed set, when asking it last failed, which is asked again after bbcRetry.
type maBBCNetworkAnswer struct {
	st     radiometa.Station
	failed time.Time
}

// maBBCNetworksKept is how many episodes' networks are remembered.
const maBBCNetworksKept = 64

// maBBCNetworkOf is the network of the BBC episode with programme id programme, an episode of podcast
// where that is known: what the BBC said of it, or until it has, the network the podcast's episodes
// were last the BBC's for (bbcPodcastNetwork), which is drawn at once. The BBC is asked about an episode
// in the background, once; its answer has the page and the poller look again. Zero for an episode of
// no network, or of a podcast not heard before while the BBC is asked.
func maBBCNetworkOf(programme, podcast string) radiometa.Station {
	maBBCNetworks.mu.Lock()
	a, seen := maBBCNetworks.m[programme]
	known := seen && a.failed.IsZero()
	due := !seen || (!known && time.Since(a.failed) >= bbcRetry)
	if due && !maBBCNetworks.asking[programme] {
		if maBBCNetworks.asking == nil {
			maBBCNetworks.asking = map[string]bool{}
		}
		maBBCNetworks.asking[programme] = true
		maBBCNetworks.lookups.Go(func() { maBBCNetworkLookup(programme, podcast) })
	}
	maBBCNetworks.mu.Unlock()
	if known {
		return a.st
	}
	if svc := bbcPodcastNetwork(podcast); svc != "" {
		if st, ok := radiometa.BBCKnown(svc); ok {
			return st
		}
	}
	return radiometa.Station{}
}

// maBBCNetworkLookup asks the BBC for the network of programme, an episode of podcast, and keeps it.
func maBBCNetworkLookup(programme, podcast string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	svc, st, ok, err := bbcEpisodeNetwork(ctx, programme)
	maBBCNetworks.mu.Lock()
	delete(maBBCNetworks.asking, programme)
	if err != nil {
		if maBBCNetworks.m == nil {
			maBBCNetworks.m = map[string]maBBCNetworkAnswer{}
		}
		maBBCNetworks.m[programme] = maBBCNetworkAnswer{failed: time.Now()}
		maBBCNetworks.mu.Unlock()
		slog.Info("radio: asking the BBC for an episode's network", "programme", programme, "err", err)
		return
	}
	if !ok {
		st = radiometa.Station{}
	}
	if maBBCNetworks.m == nil || len(maBBCNetworks.m) >= maBBCNetworksKept {
		maBBCNetworks.m = map[string]maBBCNetworkAnswer{}
	}
	maBBCNetworks.m[programme] = maBBCNetworkAnswer{st: st}
	maBBCNetworks.mu.Unlock()
	if !ok && svc != "" {
		slog.Info("radio: the BBC episode's network has no page", "programme", programme, "network", svc)
	}
	keepBBCPodcast(podcast, st.ID)
	slog.Info("radio: a BBC Sounds episode's network", "programme", programme, "podcast", podcast, "network", st.ID)
	maBBCWanted()
	maSourceFound()
}

// bbcEpisodeNetwork is radiometa.BBCEpisodeNetwork; tests put their own in.
var bbcEpisodeNetwork = radiometa.BBCEpisodeNetwork

// maSameEpisode is whether the title Music Assistant's player names is the track Sendspin titled title:
// the same, or, for an episode whose title over Sendspin is its podcast alone (maBBCListing), the
// podcast and the episode's listing.
func maSameEpisode(named, title string) bool {
	if sameTitle(named, title) {
		return true
	}
	t := strings.TrimSpace(title)
	return t != "" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(named)), strings.ToLower(t+maBBCSep))
}
