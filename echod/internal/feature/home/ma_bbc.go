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

// A BBC network that Music Assistant plays here, from its BBC Sounds provider, has the BBC's page too:
// the network's color and roundel, as when this device plays the network itself (bbc_look.go).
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
// the BBC as for its own stream. On demand the schedule is not what plays: the page is the episode, its
// picture Music Assistant's, and how far through it is, from Music Assistant's position. An episode of
// no network is drawn as BBC Sounds, in its orange.

// maBBCSlot is the start of a live BBC Sounds title: the programme's slot, "16:30 - 17:00 • ".
var maBBCSlot = regexp.MustCompile(`^\d{1,2}:\d{2}\s*[-–]\s*\d{1,2}:\d{2}\s*•\s*`)

// maBBCSep is what BBC Sounds puts between a programme and its episode in a title.
const maBBCSep = " • "

// maBBCTrack is a Music Assistant track that is a BBC network's: which network, and whether it is an
// episode on demand rather than the network live.
type maBBCTrack struct {
	st       radiometa.Station // zero for an episode of no network the BBC has a page for
	onDemand bool
	podcast  string // the podcast an episode is of, where Music Assistant said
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

// maBBCTrackOf is maBBCOf, and for a track it cannot place that may be a podcast's episode, what Music
// Assistant said of it (maBBCEpisodeFor), once it has. The artist is not asked about: it may be stale.
func maBBCTrackOf(title, album string, live bool) (maBBCTrack, bool) {
	if t, ok := maBBCOf(title, album, live); ok {
		return t, true
	}
	if live || strings.TrimSpace(title) == "" {
		return maBBCTrack{}, false
	}
	ep, ok := maBBCEpisodeFor(title)
	if !ok {
		return maBBCTrack{}, false
	}
	st, _ := radiometa.BBCNetworkNamed(ep.network, true)
	return maBBCTrack{st: st, onDemand: true, podcast: ep.podcast}, true
}

// maBBCPlaying is the BBC network of the Music Assistant track on the page in s, carried or held.
func maBBCPlaying(s playingSnapshot) (maBBCTrack, bool) {
	switch whosePlaying(s, false) {
	case playingCarried:
		return maBBCTrackOf(s.extTitle, s.extAlbum, s.extLive)
	case playingHeld:
		return maBBCTrackOf(s.heldTitle, s.heldAlbum, s.heldLive)
	}
	return maBBCTrack{}, false
}

// maBBC is the network's page as the poller last made it (meta's, refreshBBC), and the episode's made
// from it, kept while the episode and its picture stay the same so the page is not a new one each frame.
var maBBC struct {
	mu sync.Mutex
	m  meta

	episode        *BBCLook
	episodeOf      *BBCLook // the network's page it was made from
	episodeFor     string   // its title
	episodePodcast string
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
func maBBCLook(t maBBCTrack, title string, art *image.RGBA) *BBCLook {
	maBBC.mu.Lock()
	defer maBBC.mu.Unlock()
	var base *BBCLook
	switch {
	case t.st.ID == "":
		// An episode of no network: BBC Sounds' own, in its orange (a look with no accent).
		base = &maBBCSounds
	case maBBC.m.st.ID == t.st.ID:
		base = maBBC.m.bbc.look
	}
	if base == nil {
		maBBCWanted()
		return nil
	}
	if !t.onDemand {
		return base
	}
	if maBBC.episode != nil && maBBC.episodeOf == base && maBBC.episodeFor == title &&
		maBBC.episodePodcast == t.podcast && maBBC.episodeArt == art {
		return maBBC.episode
	}
	l := *base
	programme, episode := maEpisodeLines(t.podcast, title)
	l.On = radiometa.Programme{Title: programme, Subtitle: episode}
	l.Next = radiometa.Programme{}
	l.OnArt = art
	l.OnDemand = true
	maBBC.episode, maBBC.episodeOf, maBBC.episodeFor, maBBC.episodePodcast, maBBC.episodeArt = &l, base, title, t.podcast, art
	return &l
}

// maBBCSounds is the page an episode of no network is drawn on: BBC Sounds', with no roundel.
var maBBCSounds = BBCLook{Network: "BBC Sounds"}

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
func withMABBC(r Radio, title, album string, live bool) Radio {
	t, ok := maBBCTrackOf(title, album, live)
	if !ok {
		return r
	}
	look := maBBCLook(t, title, r.Art)
	if look == nil {
		return r
	}
	r.BBC, r.Music = look, t.st.Music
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
			slog.Info("music assistant: a BBC Sounds episode", "podcast", ep.podcast, "network", ep.network)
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
		if p.Current != nil && sameTitle(p.Current.Title, title) {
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
	return ep
}
