package home

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/radiometa"
)

// freshBBCKept gives the test a directory of its own with nothing kept of the BBC in it, and forgets
// what was read of the last.
func freshBBCKept(t *testing.T) {
	t.Helper()
	was := bbcKeptDir
	forget := func() {
		bbcKeptNetworks.mu.Lock()
		bbcKeptNetworks.m = nil
		bbcKeptNetworks.mu.Unlock()
		bbcPodcasts.mu.Lock()
		bbcPodcasts.read, bbcPodcasts.m = false, nil
		bbcPodcasts.mu.Unlock()
		maBBCNetworks.mu.Lock()
		maBBCNetworks.m, maBBCNetworks.asking = nil, nil
		maBBCNetworks.mu.Unlock()
		bbcRoundels.mu.Lock()
		bbcRoundels.m = nil
		bbcRoundels.mu.Unlock()
	}
	bbcKeptDir = t.TempDir()
	forget()
	t.Cleanup(func() {
		bbcKeptDir = was
		forget()
	})
}

// forgetBBCRead forgets what was read of the kept BBC this run, as a restart does, leaving the disk.
func forgetBBCRead() {
	bbcKeptNetworks.mu.Lock()
	bbcKeptNetworks.m = nil
	bbcKeptNetworks.mu.Unlock()
	bbcPodcasts.mu.Lock()
	bbcPodcasts.read, bbcPodcasts.m = false, nil
	bbcPodcasts.mu.Unlock()
	bbcRoundels.mu.Lock()
	bbcRoundels.m = nil
	bbcRoundels.mu.Unlock()
}

// aRoundel is a roundel all in c.
func aRoundel(c color.RGBA) bbcRoundel {
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	draw.Draw(img, img.Rect, &image.Uniform{c}, image.Point{}, draw.Src)
	return bbcRoundel{img: img, accent: c}
}

var sixMusicGreen = color.RGBA{0, 0xa0, 0x60, 255}

// A network played before has its page with the track, from what was kept of it, though the device
// has restarted since and the poller has made no page for it; the poller is still asked.
func TestAKeptNetworksPageIsDrawnWithTheTrack(t *testing.T) {
	_, asked := fakeMABBC(t, "bbc_radio_two")
	keepBBCNetwork("bbc_6music", "Radio 6 Music", "https://example.invalid/6music.png", aRoundel(sixMusicGreen))
	forgetBBCRead()

	r := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "Heroes", extArtist: "David Bowie",
		extURI: "bbc_sounds://radio/bbc_6music", extKind: "radio"})
	b := r.Look
	if b == nil || b.Name != "Radio 6 Music" || b.Accent != sixMusicGreen || b.Mark == nil {
		t.Fatalf("Look = %+v, want 6 Music's kept page", b)
	}
	if !r.Music || r.NotSong {
		t.Errorf("Music %v NotSong %v: 6 Music plays songs", r.Music, r.NotSong)
	}
	if *asked == 0 {
		t.Error("the poller was not asked for the schedule")
	}
}

// With nothing kept of a network, its page waits for the poller, as it did.
func TestAnUnkeptNetworksPageWaitsForThePoller(t *testing.T) {
	_, asked := fakeMABBC(t, "bbc_radio_two")
	r := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "PM",
		extURI: "bbc_sounds://radio/bbc_radio_fourfm", extKind: "radio"})
	if r.Look != nil {
		t.Error("a page with nothing to draw it from")
	}
	if *asked == 0 {
		t.Error("the poller was not asked")
	}
}

// The poller fills a kept page with the schedule as a new page; a BBC that does not answer leaves it
// standing, asked again soon.
func TestRefreshBBCFillsAKeptPage(t *testing.T) {
	freshBBCKept(t)
	st := radiometa.Station{Service: "BBC", ID: "bbc_6music"}
	keepBBCNetwork(st.ID, "Radio 6 Music", "https://example.invalid/6music.png", aRoundel(sixMusicGreen))
	forgetBBCRead()
	ctx, now := context.Background(), time.Now()

	was := bbcSchedule
	t.Cleanup(func() { bbcSchedule = was })
	bbcSchedule = func(context.Context, string, time.Time) (radiometa.Schedule, error) {
		return radiometa.Schedule{}, errors.New("no BBC")
	}
	kept, ok := bbcKeptPage(st)
	if !ok {
		t.Fatal("nothing kept")
	}
	m := meta{st: st, bbc: kept}
	refreshBBC(ctx, &m, now, true)
	if m.bbc.look != kept.look || !m.bbc.missing {
		t.Errorf("after a failed schedule: look kept %v missing %v", m.bbc.look == kept.look, m.bbc.missing)
	}
	asks := 0
	bbcSchedule = func(_ context.Context, service string, now time.Time) (radiometa.Schedule, error) {
		asks++
		return radiometa.Schedule{Network: "Radio 6 Music", Roundel: "https://example.invalid/6music.png",
			On: radiometa.Programme{Title: "Lauren Laverne", End: now.Add(time.Hour)}}, nil
	}
	refreshBBC(ctx, &m, now.Add(time.Second), true)
	if asks != 0 {
		t.Error("asked again at once after failing")
	}
	refreshBBC(ctx, &m, now.Add(bbcRetry), true)
	b := m.bbc.look
	if b == nil || b.On.Title != "Lauren Laverne" || b.Accent != sixMusicGreen || m.bbc.kept {
		t.Fatalf("Look = %+v kept %v, want the schedule on the kept roundel", b, m.bbc.kept)
	}
}

// fakeEpisodeNetworks answers for the BBC what network a programme is, and says when it has.
func fakeEpisodeNetworks(t *testing.T, networks map[string]string) <-chan struct{} {
	t.Helper()
	wasNet, wasFound, wasWanted := bbcEpisodeNetwork, maSourceFound, maBBCWanted
	found := make(chan struct{}, 16)
	bbcEpisodeNetwork = func(_ context.Context, programme string) (string, radiometa.Station, bool, error) {
		svc, ok := networks[programme]
		if !ok {
			return "", radiometa.Station{}, false, nil
		}
		st, _ := radiometa.BBCKnown(svc)
		return svc, st, true, nil
	}
	maSourceFound = func() { found <- struct{}{} }
	t.Cleanup(func() { bbcEpisodeNetwork, maSourceFound, maBBCWanted = wasNet, wasFound, wasWanted })
	t.Cleanup(maBBCNetworks.lookups.Wait) // first: no ask outlives the fakes
	return found
}

// A track whose uri says it is a station of the BBC's is that network, whatever its title says, and one
// whose uri is another service's is not the BBC's, however its title reads; Music Assistant is asked
// about neither.
func TestATrackIsPlacedByItsURI(t *testing.T) {
	fakeMABBC(t, "bbc_6music")
	_, asked := fakeMAEpisode(t, maBBCEpisode{})
	tr, ok := maBBCTrackOf("Heroes", "", false, maOrigin{"bbc_sounds://radio/bbc_6music", "radio"})
	if !ok || tr.st.ID != "bbc_6music" || tr.onDemand {
		t.Errorf("6 Music by its uri = %+v %v", tr, ok)
	}
	if tr, ok := maBBCTrackOf("16:30 - 17:00 • PM", "BBC Radio 4", true, maOrigin{"tunein://radio/s123", "radio"}); ok {
		t.Errorf("TuneIn's station = %+v, want none of the BBC's", tr)
	}
	if tr, ok := maBBCTrackOf("Heroes", "", false, maOrigin{"bbc_sounds--a1b2://radio/bbc_radio_four", "radio"}); !ok || tr.st.ID != "bbc_radio_fourfm" {
		t.Errorf("Radio 4 by its other id, from an instance = %+v %v", tr, ok)
	}
	if a := asked(); len(a) != 0 {
		t.Errorf("Music Assistant asked about %q", a)
	}
}

// An episode by its uri: BBC Sounds' page at once, the network's when the BBC has given it for the
// programme id, and for the next episode of the same podcast, the network's at once.
func TestAnEpisodeIsPlacedByItsURI(t *testing.T) {
	look, _ := fakeMABBC(t, "bbc_radio_three")
	_, askedMA := fakeMAEpisode(t, maBBCEpisode{})
	found := fakeEpisodeNetworks(t, map[string]string{"p0abc123": "bbc_radio_three", "p0def456": "bbc_radio_three"})
	s := playingSnapshot{carried: true, extTitle: keyChanges, extAlbum: keyChangesListing,
		extURI: "bbc_sounds://podcast_episode/p0abc123", extKind: maKindEpisode}

	b := carriedFrom(Radio{}, s).Look
	if b == nil || b.Name != "BBC Sounds" || !b.OnDemand || b.On.Title != keyChanges || b.On.Subtitle != keyChangesEpisode {
		t.Fatalf("Look = %+v, want BBC Sounds' page for the episode while the BBC is asked", b)
	}
	select {
	case <-found:
	case <-time.After(5 * time.Second):
		t.Fatal("the BBC's answer never came")
	}
	if b := carriedFrom(Radio{}, s).Look; b == nil || b.Accent != look.Accent || b.On.Title != keyChanges {
		t.Fatalf("Look = %+v, want Radio 3's page", b)
	}

	// After a restart, the podcast's next episode has Radio 3's page before the BBC has said.
	forgetBBCRead()
	s.extURI = "bbc_sounds://podcast_episode/p0def456"
	if b := carriedFrom(Radio{}, s).Look; b == nil || b.Accent != look.Accent {
		t.Errorf("Look = %+v, want Radio 3's page for the podcast's next episode at once", b)
	}
	if a := askedMA(); len(a) != 0 {
		t.Errorf("Music Assistant asked about %q", a)
	}
}

// A BBC that does not answer about an episode is not asked again for every frame drawn.
func TestAnEpisodesNetworkIsNotAskedForEveryFrame(t *testing.T) {
	freshBBCKept(t)
	was := bbcEpisodeNetwork
	t.Cleanup(func() { bbcEpisodeNetwork = was })
	asks := make(chan struct{}, 64)
	bbcEpisodeNetwork = func(context.Context, string) (string, radiometa.Station, bool, error) {
		asks <- struct{}{}
		return "", radiometa.Station{}, false, errors.New("no BBC")
	}
	wasWanted := maBBCWanted
	maBBCWanted = func() {}
	t.Cleanup(func() { maBBCWanted = wasWanted })
	t.Cleanup(maBBCNetworks.lookups.Wait)
	maBBCNetworkOf("p0abc123", "")
	<-asks
	// Its answer is in once it is no longer being asked.
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		maBBCNetworks.mu.Lock()
		busy := maBBCNetworks.asking["p0abc123"]
		maBBCNetworks.mu.Unlock()
		if !busy {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the ask never ended")
		}
	}
	for range 10 {
		maBBCNetworkOf("p0abc123", "")
	}
	time.Sleep(20 * time.Millisecond)
	if n := len(asks); n != 0 {
		t.Errorf("asked %d more times straight after failing", n)
	}
}
