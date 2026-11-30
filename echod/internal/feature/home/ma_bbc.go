package home

import (
	"context"
	"image"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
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
// Live, the page is the network's own: its schedule, the programme on now and what is next, asked of
// the BBC as for its own stream. On demand the schedule is not what plays: the page is the episode, its
// picture Music Assistant's, and how far through it is, from Music Assistant's position.

// maBBCSlot is the start of a live BBC Sounds title: the programme's slot, "16:30 - 17:00 • ".
var maBBCSlot = regexp.MustCompile(`^\d{1,2}:\d{2}\s*[-–]\s*\d{1,2}:\d{2}\s*•\s*`)

// maBBCSep is what BBC Sounds puts between a programme and its episode in a title.
const maBBCSep = " • "

// maBBCTrack is a Music Assistant track that is a BBC network's: which network, and whether it is an
// episode on demand rather than the network live.
type maBBCTrack struct {
	st       radiometa.Station
	onDemand bool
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

// maBBCPlaying is the BBC network of the Music Assistant track on the page in s, carried or held.
func maBBCPlaying(s playingSnapshot) (maBBCTrack, bool) {
	switch whosePlaying(s, false) {
	case playingCarried:
		return maBBCOf(s.extTitle, s.extAlbum, s.extLive)
	case playingHeld:
		return maBBCOf(s.heldTitle, s.heldAlbum, s.heldLive)
	}
	return maBBCTrack{}, false
}

// maBBC is the network's page as the poller last made it (meta's, refreshBBC), and the episode's made
// from it, kept while the episode and its picture stay the same so the page is not a new one each frame.
var maBBC struct {
	mu sync.Mutex
	m  meta

	episode    *BBCLook
	episodeOf  *BBCLook // the network's page it was made from
	episodeFor string   // its title
	episodeArt *image.RGBA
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
	if !ok {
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
	refreshBBC(ctx, &next, time.Now())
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
	if maBBC.m.st.ID == t.st.ID {
		base = maBBC.m.bbc.look
	}
	if base == nil {
		maBBCWanted()
		return nil
	}
	if !t.onDemand {
		return base
	}
	if maBBC.episode != nil && maBBC.episodeOf == base && maBBC.episodeFor == title && maBBC.episodeArt == art {
		return maBBC.episode
	}
	l := *base
	programme, episode, _ := strings.Cut(strings.TrimSpace(title), maBBCSep)
	l.On = radiometa.Programme{Title: strings.TrimSpace(programme), Subtitle: strings.TrimSpace(episode)}
	l.Next = radiometa.Programme{}
	l.OnArt = art
	l.OnDemand = true
	maBBC.episode, maBBC.episodeOf, maBBC.episodeFor, maBBC.episodeArt = &l, base, title, art
	return &l
}

// withMABBC puts the BBC's page on r, a Music Assistant track titled title from album, where it is a BBC
// network's.
func withMABBC(r Radio, title, album string, live bool) Radio {
	t, ok := maBBCOf(title, album, live)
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
