package home

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestARDSoundsIsKnownByItsProvider(t *testing.T) {
	for _, id := range []string{"ard_audiothek://podcast_episode/urn:ard:episode:1", "ard_audiothek--x1y2://radio/urn:ard:x"} {
		if got := maServiceOf(id); got != maServiceARDSounds {
			t.Errorf("maServiceOf(%q) = %q, want %q", id, got, maServiceARDSounds)
		}
	}
}

func TestSpotifySongHasSpotifysPage(t *testing.T) {
	r := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "Seventeen Going Under",
		extArtist: "Sam Fender", extAlbum: "Seventeen Going Under", maService: maServiceSpotify})
	l := r.Look
	if l == nil || l.Brand != BrandSpotify {
		t.Fatalf("a Spotify song's page: %+v", l)
	}
	if l.On.Title != "Seventeen Going Under" || l.On.Subtitle != "Sam Fender" || !l.OnDemand {
		t.Errorf("headed %q over %q, on demand %v", l.On.Title, l.On.Subtitle, l.OnDemand)
	}
	if !r.NotSong {
		t.Error("the song heads the page and has a card of its own too")
	}
	// The same song is the same page, so the screen keeps what it made of it.
	again := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "Seventeen Going Under",
		extArtist: "Sam Fender", extAlbum: "Seventeen Going Under", maService: maServiceSpotify})
	if again.Look != l {
		t.Error("the same song made a new page")
	}
}

func TestARDSoundsEpisodeAndStation(t *testing.T) {
	ep := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "Was die Koalition beim Rentenpaket trennt",
		extAlbum: "Der Tag", maService: maServiceARDSounds})
	if l := ep.Look; l == nil || l.Brand != BrandARDSounds || !l.OnDemand ||
		l.On.Title != "Der Tag" || l.On.Subtitle != "Was die Koalition beim Rentenpaket trennt" {
		t.Errorf("an episode's page: %+v", ep.Look)
	}
	live := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "Westblick", extAlbum: "WDR 5",
		extLive: true, maService: maServiceARDSounds})
	if l := live.Look; l == nil || l.OnDemand || l.On.Title != "WDR 5" || l.On.Subtitle != "Westblick" || !live.NotSong {
		t.Errorf("a station's page: %+v, not a song %v", live.Look, live.NotSong)
	}
	song := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "Song", extArtist: "Band", extAlbum: "1LIVE",
		extLive: true, maService: maServiceARDSounds})
	if l := song.Look; l == nil || l.On.Title != "1LIVE" || song.NotSong {
		t.Errorf("a station playing a song: %+v, not a song %v", song.Look, song.NotSong)
	}
}

func TestOtherServicesAndOwnStationsHaveNoPage(t *testing.T) {
	if r := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "Song", extArtist: "Band",
		extAlbum: "Album", maService: "Tidal"}); r.Look != nil {
		t.Errorf("a Tidal song: %+v", r.Look)
	}
	// A track that would be the BBC's by its album is not, when Home Assistant says it is Spotify's.
	if r := carriedFrom(Radio{}, playingSnapshot{carried: true, extTitle: "In Our Time • Ada Lovelace",
		extAlbum: "BBC Radio 4", maService: maServiceSpotify}); r.Look == nil || r.Look.Brand != BrandSpotify {
		t.Errorf("Spotify's track: %+v", r.Look)
	}
	// This device's own stream has no service's page, whatever was on the page before.
	if r := carriedFrom(Radio{Look: &Look{Name: "Radio 4"}}, playingSnapshot{ownPlaying: true}); r.Look != nil {
		t.Error("this device's own station kept a service's page")
	}
}

func TestCoverColor(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	draw.Draw(img, img.Rect, image.NewUniform(color.RGBA{250, 250, 250, 255}), image.Point{}, draw.Src)
	// Mostly white with lettering in black, and a band of red: the red is its color.
	draw.Draw(img, image.Rect(0, 0, 40, 10), image.NewUniform(color.RGBA{0, 0, 0, 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 30, 40, 40), image.NewUniform(color.RGBA{200, 30, 40, 255}), image.Point{}, draw.Src)
	if got := coverColor(img); got != (color.RGBA{200, 30, 40, 255}) {
		t.Errorf("coverColor = %v, want the red", got)
	}
	if got := coverColor(nil); got.A != 0 {
		t.Errorf("no cover: %v", got)
	}
}
