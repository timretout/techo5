package home

import (
	"image/color"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/lib/radiometa"
)

func TestMABBCOf(t *testing.T) {
	for _, c := range []struct {
		name         string
		title, album string
		live         bool
		wantID       string // empty for not the BBC's
		wantOnDemand bool
	}{
		{"live network", "16:30 - 17:00 • The Kitchen Cabinet", "BBC Radio 4", true, "bbc_radio_fourfm", false},
		{"live before its position has come", "16:30 - 17:00 • The Kitchen Cabinet", "BBC Radio 4", false, "bbc_radio_fourfm", false},
		{"live music network", "Song Title", "BBC Radio 6 Music", true, "bbc_6music", false},
		{"episode on demand", "Choral Evensong • A Service for Advent", "Radio 3", false, "bbc_radio_three", true},
		{"episode named with BBC", "In Our Time • Ada Lovelace", "BBC Radio 4", false, "bbc_radio_fourfm", true},
		{"an album called Radio 3", "Track One", "Radio 3", false, "", false},
		{"a live station that is not the BBC's", "Song", "Radio 4 Lisbon FM", true, "", false},
		{"live Radio 3 without BBC could be anybody's", "Song", "Radio 3", true, "", false},
		{"nothing", "", "BBC Radio 4", true, "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok := maBBCOf(c.title, c.album, c.live)
			if ok != (c.wantID != "") || got.st.ID != c.wantID || (ok && got.onDemand != c.wantOnDemand) {
				t.Errorf("maBBCOf(%q, %q, %v) = %q on demand %v, %v; want %q on demand %v",
					c.title, c.album, c.live, got.st.ID, got.onDemand, ok, c.wantID, c.wantOnDemand)
			}
		})
	}
}

// fakeMABBC gives the poller a made page for service, as refreshBBC would, and counts the asks for one.
func fakeMABBC(t *testing.T, service string) (*BBCLook, *int) {
	t.Helper()
	asked := 0
	was := maBBCWanted
	maBBCWanted = func() { asked++ }
	maBBC.mu.Lock()
	saved := maBBC.m
	look := &BBCLook{Network: "Radio 4", Accent: color.RGBA{0, 0x80, 0xc0, 255},
		On:   radiometa.Programme{Title: "The Kitchen Cabinet"},
		Next: radiometa.Programme{Title: "PM"}}
	maBBC.m = meta{st: radiometa.Station{Service: "BBC", ID: service}, bbc: bbcState{look: look}}
	maBBC.mu.Unlock()
	t.Cleanup(func() {
		maBBCWanted = was
		maBBC.mu.Lock()
		maBBC.m, maBBC.episode, maBBC.episodeOf = saved, nil, nil
		maBBC.mu.Unlock()
	})
	return look, &asked
}

func TestMusicAssistantsBBCNetworkHasItsPage(t *testing.T) {
	look, asked := fakeMABBC(t, "bbc_radio_fourfm")
	r := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "16:30 - 17:00 • The Kitchen Cabinet",
		extAlbum: "BBC Radio 4", extLive: true})
	if r.BBC != look {
		t.Fatalf("BBC = %+v, want the network's page", r.BBC)
	}
	if !r.NotSong || r.Title == "" {
		t.Errorf("Title %q NotSong %v: the title is kept (the position goes by it) but is no song", r.Title, r.NotSong)
	}
	if r.Music {
		t.Error("Radio 4 is speech, not music")
	}
	if *asked != 0 {
		t.Errorf("asked for a page %d times with one made", *asked)
	}
}

func TestMusicAssistantsBBCSongIsASong(t *testing.T) {
	fakeMABBC(t, "bbc_6music")
	r := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "Heroes", extArtist: "David Bowie",
		extAlbum: "BBC Radio 6 Music", extLive: true})
	if r.BBC == nil || r.NotSong {
		t.Errorf("BBC %v NotSong %v: a song on a BBC network is shown as one", r.BBC != nil, r.NotSong)
	}
}

func TestMusicAssistantsBBCEpisodeOnDemand(t *testing.T) {
	look, _ := fakeMABBC(t, "bbc_radio_three")
	s := playingSnapshot{carried: true, extTitle: "Choral Evensong • A Service for Advent", extAlbum: "Radio 3"}
	r := carriedFrom(Radio{}, s)
	b := r.BBC
	if b == nil || !b.OnDemand {
		t.Fatalf("BBC = %+v, want an episode's page", b)
	}
	if b.On.Title != "Choral Evensong" || b.On.Subtitle != "A Service for Advent" || !b.On.Start.IsZero() {
		t.Errorf("On = %+v, want the programme and the episode, with no times", b.On)
	}
	if b.Next.Title != "" {
		t.Errorf("Next = %q: the schedule's next is not what follows an episode", b.Next.Title)
	}
	if b.Network != look.Network || b.Accent != look.Accent {
		t.Errorf("network %q %v, want the network's %q %v", b.Network, b.Accent, look.Network, look.Accent)
	}
	if look.OnDemand || look.On.Title != "The Kitchen Cabinet" {
		t.Error("the network's own page was changed")
	}
	if !r.NotSong {
		t.Error("an episode is no song")
	}
	if again := carriedFrom(Radio{}, s).BBC; again != b {
		t.Error("the same episode made a new page")
	}
}

func TestMusicAssistantsBBCPageWaitsForThePoller(t *testing.T) {
	_, asked := fakeMABBC(t, "bbc_radio_two")
	r := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "16:30 - 17:00 • The Kitchen Cabinet",
		extAlbum: "BBC Radio 4", extLive: true})
	if r.BBC != nil {
		t.Error("another network's page was shown")
	}
	if *asked == 0 {
		t.Error("the poller was not asked for the network's page")
	}
}

func TestMusicAssistantsHeldBBCKeepsItsPage(t *testing.T) {
	look, _ := fakeMABBC(t, "bbc_radio_fourfm")
	r := carriedFrom(Radio{}, playingSnapshot{held: true, heldTitle: "16:30 - 17:00 • The Kitchen Cabinet",
		heldAlbum: "BBC Radio 4", heldLive: true, screenPaused: true})
	if r.BBC != look {
		t.Error("a paused BBC network lost its page")
	}
}
