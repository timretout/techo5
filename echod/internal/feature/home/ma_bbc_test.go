package home

import (
	"image/color"
	"sync"
	"testing"
	"time"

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
func fakeMABBC(t *testing.T, service string) (*Look, *int) {
	t.Helper()
	freshBBCKept(t)
	asked := 0
	was := maBBCWanted
	maBBCWanted = func() { asked++ }
	maBBC.mu.Lock()
	saved := maBBC.m
	look := &Look{Name: "Radio 4", Accent: color.RGBA{0, 0x80, 0xc0, 255},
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
	if r.Look != look {
		t.Fatalf("BBC = %+v, want the network's page", r.Look)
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
	if r.Look == nil || r.NotSong {
		t.Errorf("BBC %v NotSong %v: a song on a BBC network is shown as one", r.Look != nil, r.NotSong)
	}
}

func TestMusicAssistantsBBCEpisodeOnDemand(t *testing.T) {
	look, _ := fakeMABBC(t, "bbc_radio_three")
	s := playingSnapshot{carried: true, extTitle: "Choral Evensong • A Service for Advent", extAlbum: "Radio 3"}
	r := carriedFrom(Radio{}, s)
	b := r.Look
	if b == nil || !b.OnDemand {
		t.Fatalf("BBC = %+v, want an episode's page", b)
	}
	if b.On.Title != "Choral Evensong" || b.On.Subtitle != "A Service for Advent" || !b.On.Start.IsZero() {
		t.Errorf("On = %+v, want the programme and the episode, with no times", b.On)
	}
	if b.Next.Title != "" {
		t.Errorf("Next = %q: the schedule's next is not what follows an episode", b.Next.Title)
	}
	if b.Name != look.Name || b.Accent != look.Accent {
		t.Errorf("network %q %v, want the network's %q %v", b.Name, b.Accent, look.Name, look.Accent)
	}
	if look.OnDemand || look.On.Title != "The Kitchen Cabinet" {
		t.Error("the network's own page was changed")
	}
	if !r.NotSong {
		t.Error("an episode is no song")
	}
	if again := carriedFrom(Radio{}, s).Look; again != b {
		t.Error("the same episode made a new page")
	}
}

func TestMusicAssistantsBBCPageWaitsForThePoller(t *testing.T) {
	_, asked := fakeMABBC(t, "bbc_radio_two")
	r := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "16:30 - 17:00 • The Kitchen Cabinet",
		extAlbum: "BBC Radio 4", extLive: true})
	if r.Look != nil {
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
	if r.Look != look {
		t.Error("a paused BBC network lost its page")
	}
}

// fakeMAEpisode answers for Music Assistant with answer, counting the titles asked about, and says when
// an answer has come.
func fakeMAEpisode(t *testing.T, answer maBBCEpisode) (<-chan struct{}, func() []string) {
	t.Helper()
	wasCan, wasAsk, wasFound := maEpisodeCanAsk, maEpisodeAsk, maSourceFound
	var mu sync.Mutex
	var asked []string
	found := make(chan struct{}, 16)
	maEpisodeCanAsk = func() bool { return true }
	maEpisodeAsk = func(title string) maBBCEpisode {
		mu.Lock()
		asked = append(asked, title)
		mu.Unlock()
		return answer
	}
	maSourceFound = func() { found <- struct{}{} }
	reset := func() {
		maEpisode.mu.Lock()
		maEpisode.title, maEpisode.known, maEpisode.ep, maEpisode.asking = "", false, maBBCEpisode{}, false
		maEpisode.mu.Unlock()
	}
	reset()
	t.Cleanup(func() {
		maEpisodeCanAsk, maEpisodeAsk, maSourceFound = wasCan, wasAsk, wasFound
		reset()
	})
	return found, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), asked...)
	}
}

const newscast = "What's In Labour's New Plans For Schools? (29/11/26)"

func TestMusicAssistantsBBCSoundsPodcastOfNoNetwork(t *testing.T) {
	fakeMABBC(t, "bbc_radio_fourfm")
	found, _ := fakeMAEpisode(t, maBBCEpisode{bbc: true, network: "News", podcast: "Newscast"})
	s := playingSnapshot{carried: true, extTitle: newscast, extAlbum: newscast}
	if r := carriedFrom(Radio{}, s); r.Look != nil {
		t.Fatal("the BBC's page before Music Assistant has said")
	}
	select {
	case <-found:
	case <-time.After(5 * time.Second):
		t.Fatal("Music Assistant's answer never came")
	}
	r := carriedFrom(Radio{}, s)
	b := r.Look
	if b == nil || !b.OnDemand || b.Name != "BBC Sounds" || b.Accent != (color.RGBA{}) || b.Mark != nil {
		t.Fatalf("BBC = %+v, want BBC Sounds' own page, in its orange", b)
	}
	if b.On.Title != "Newscast" || b.On.Subtitle != newscast {
		t.Errorf("On = %q / %q, want the podcast and the episode", b.On.Title, b.On.Subtitle)
	}
	if !r.NotSong || r.Title != newscast {
		t.Errorf("Title %q NotSong %v: kept for the position, and no song", r.Title, r.NotSong)
	}
	if maBBCSounds.OnDemand || maBBCSounds.On.Title != "" {
		t.Error("BBC Sounds' own page was changed")
	}
}

func TestMusicAssistantsBBCSoundsEpisodeOfANetwork(t *testing.T) {
	look, _ := fakeMABBC(t, "bbc_radio_four_extra")
	found, _ := fakeMAEpisode(t, maBBCEpisode{bbc: true, network: "Radio 4 Extra", podcast: "Dead Ringers"})
	s := playingSnapshot{carried: true, extTitle: "Dead Ringers • Series 25: Episode 3", extAlbum: "Dead Ringers • Series 25: Episode 3"}
	carriedFrom(Radio{}, s)
	select {
	case <-found:
	case <-time.After(5 * time.Second):
		t.Fatal("Music Assistant's answer never came")
	}
	b := carriedFrom(Radio{}, s).Look
	if b == nil || b.Accent != look.Accent || !b.OnDemand {
		t.Fatalf("BBC = %+v, want the network's page for an episode", b)
	}
	if b.On.Title != "Dead Ringers" || b.On.Subtitle != "Series 25: Episode 3" {
		t.Errorf("On = %q / %q, want the podcast and the episode without it", b.On.Title, b.On.Subtitle)
	}
}

func TestMusicAssistantIsAskedOnceAndNotAboutALiveStream(t *testing.T) {
	fakeMABBC(t, "bbc_radio_fourfm")
	found, asked := fakeMAEpisode(t, maBBCEpisode{})
	if r := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "Some Stream", extAlbum: "Some Stream", extLive: true}); r.Look != nil {
		t.Error("a live stream got the BBC's page")
	}
	if a := asked(); len(a) != 0 {
		t.Errorf("asked about a live stream: %q", a)
	}
	// A song, or another podcast's episode: asked about, as the artist may be the last track's, and
	// not the BBC's.
	s := playingSnapshot{carried: true, extTitle: "Heroes", extArtist: "David Bowie", extAlbum: "Heroes"}
	carriedFrom(Radio{}, s)
	time.Sleep(20 * time.Millisecond)
	if r := carriedFrom(Radio{}, s); r.Look != nil {
		t.Error("what is not the BBC's got its page")
	}
	select {
	case <-found:
		t.Error("an answer that is not the BBC's had the page look again")
	default:
	}
	carriedFrom(Radio{}, s)
	if a := asked(); len(a) != 1 {
		t.Errorf("asked %d times about one title, want once", len(a))
	}
}

func TestABBCEpisodeWithTheLastTracksArtistIsStillTheBBCs(t *testing.T) {
	fakeMABBC(t, "bbc_radio_fourfm")
	found, _ := fakeMAEpisode(t, maBBCEpisode{bbc: true, network: "News", podcast: "Newscast"})
	s := playingSnapshot{carried: true, extTitle: newscast, extArtist: "Welt.Macht.China", extAlbum: "News"}
	carriedFrom(Radio{}, s)
	select {
	case <-found:
	case <-time.After(5 * time.Second):
		t.Fatal("Music Assistant's answer never came")
	}
	if b := carriedFrom(Radio{}, s).Look; b == nil || b.On.Title != "Newscast" {
		t.Errorf("BBC = %+v, want Newscast's page", b)
	}
}

func TestMAEpisodeLines(t *testing.T) {
	for _, c := range []struct{ podcast, title, wantP, wantE string }{
		{"Americast", "Americast • Rubio v Vance (27/11/26)", "Americast", "Rubio v Vance (27/11/26)"},
		{"Newscast", newscast, "Newscast", newscast},
		{"Newscast", "Newscast", "Newscast", ""},
		{"", "Choral Evensong • A Service for Advent", "Choral Evensong", "A Service for Advent"},
	} {
		p, e := maEpisodeLines(c.podcast, c.title)
		if p != c.wantP || e != c.wantE {
			t.Errorf("maEpisodeLines(%q, %q) = %q, %q; want %q, %q", c.podcast, c.title, p, e, c.wantP, c.wantE)
		}
	}
}

// Key Changes as Music Assistant's BBC Sounds sent it to an Echo Show 5 over Sendspin: the podcast for
// the title, its listing for the album.
const (
	keyChanges        = "Key Changes: Radio 3's Essential History of Classical Music"
	keyChangesListing = keyChanges + " • Introducing Key Changes: Radio 3's Essential History of Classical Music: " +
		"Journey through 1000 years of classical music with Gillian Moore and eminent historians · 1 Apr 2026"
	keyChangesEpisode = "Introducing Key Changes: Radio 3's Essential History of Classical Music: " +
		"Journey through 1000 years of classical music with Gillian Moore and eminent historians"
)

func TestMABBCListing(t *testing.T) {
	const doReMi = "1026: As simple as do-re-mi: The year is 1026. Monk Guido d'Arezzo causes a musical " +
		"revolution with a new invention"
	for _, c := range []struct{ title, album, episode string }{
		// The episode played: the podcast for the title, and the podcast and the listing for the album.
		{keyChanges, keyChangesListing, keyChangesEpisode},
		// The next in the queue: the other way about.
		{keyChanges + " • " + doReMi + " · 1 Apr 2026", doReMi + " · 1 Apr 2026", doReMi},
	} {
		if p, ep, ok := maBBCListing(c.title, c.album); !ok || p != keyChanges || ep != c.episode {
			t.Errorf("maBBCListing(%q, %q) = %q, %q, %v; want the podcast and the episode without its date",
				c.title, c.album, p, ep, ok)
		}
	}
	for _, c := range [][2]string{
		{"Purple Hat", "Purple Hat"},            // a song named after its album
		{"Song", "Another • Song · 1 Apr 2026"}, // an album that is not this title's listing
		{keyChanges, keyChanges + " • "},        // nothing after the podcast
		{" • Album", "Album"},                   // nothing before it
	} {
		if p, ep, ok := maBBCListing(c[0], c[1]); ok {
			t.Errorf("maBBCListing(%q, %q) = %q, %q, a BBC listing", c[0], c[1], p, ep)
		}
	}
}

// Where Music Assistant cannot be asked (the token may not use this player), a listed episode still
// has BBC Sounds' page, headed by the podcast over the episode; once Music Assistant names its network,
// the network's.
func TestABBCSoundsListedEpisodeHasThePage(t *testing.T) {
	look, _ := fakeMABBC(t, "bbc_radio_three")
	fakeMAEpisode(t, maBBCEpisode{})
	s := playingSnapshot{carried: true, extTitle: keyChanges, extAlbum: keyChangesListing}
	r := carriedFrom(Radio{}, s)
	b := r.Look
	if b == nil || !b.OnDemand || b.Name != "BBC Sounds" {
		t.Fatalf("Look = %+v, want BBC Sounds' page", b)
	}
	if b.On.Title != keyChanges || b.On.Subtitle != keyChangesEpisode || !r.NotSong {
		t.Errorf("On = %q / %q, NotSong %v", b.On.Title, b.On.Subtitle, r.NotSong)
	}
	// Music Assistant's empty answer comes with no word: wait for its lookup to end.
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		maEpisode.mu.Lock()
		done := maEpisode.known
		maEpisode.mu.Unlock()
		if done {
			break
		}
		if time.Now().After(end) {
			t.Fatal("Music Assistant's lookup never ended")
		}
	}

	found, _ := fakeMAEpisode(t, maBBCEpisode{bbc: true, network: "Radio 3", podcast: keyChanges})
	carriedFrom(Radio{}, s)
	select {
	case <-found:
	case <-time.After(5 * time.Second):
		t.Fatal("Music Assistant's answer never came")
	}
	b = carriedFrom(Radio{}, s).Look
	if b == nil || b.Accent != look.Accent || b.On.Subtitle != keyChangesEpisode {
		t.Errorf("Look = %+v, want Radio 3's page for the episode", b)
	}
}

// Music Assistant's BBC Sounds names a podcast episode's network nowhere now (its name is the listing),
// so the network is the BBC's word for it: Key Changes has Radio 3's page.
func TestABBCSoundsEpisodeHasTheNetworkTheBBCGives(t *testing.T) {
	look, _ := fakeMABBC(t, "bbc_radio_three")
	st, _ := radiometa.BBCNetworkNamed("Radio 3", true)
	found, _ := fakeMAEpisode(t, maBBCEpisode{bbc: true, network: keyChangesListing, podcast: keyChanges, st: st})
	s := playingSnapshot{carried: true, extTitle: keyChanges, extAlbum: keyChangesListing}
	carriedFrom(Radio{}, s)
	select {
	case <-found:
	case <-time.After(5 * time.Second):
		t.Fatal("Music Assistant's answer never came")
	}
	if b := carriedFrom(Radio{}, s).Look; b == nil || b.Accent != look.Accent || b.On.Title != keyChanges {
		t.Errorf("Look = %+v, want Radio 3's page for Key Changes", b)
	}
}

func TestMASameEpisode(t *testing.T) {
	for _, c := range []struct {
		named, title string
		want         bool
	}{
		{keyChanges, keyChanges, true},
		{keyChangesListing, keyChanges, true}, // the podcast alone over Sendspin, its listing at Music Assistant
		{"Key Changes: Radio 3's Essential History of Classical Music, part two", keyChanges, false},
		{keyChangesListing, "", false},
	} {
		if got := maSameEpisode(c.named, c.title); got != c.want {
			t.Errorf("maSameEpisode(%q, %q) = %v", c.named, c.title, got)
		}
	}
}
