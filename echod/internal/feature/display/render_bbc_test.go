//go:build !dot && !spot

package display

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/lib/radiometa"
)

// previewRoundel is a made-up roundel: a disc in the network's color, a bar of lettering across it, and
// clear around it, as the BBC's are.
func previewRoundel(c, ink color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 300, 300))
	r := newRenderer(img)
	r.aaDisc(150, 150, 150, c)
	r.roundRect(image.Rect(118, 70, 182, 230), 20, ink)
	return img
}

// previewProgramme is a made-up programme picture, 16:9: a figure lit from the side.
func previewProgramme() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 640, 360))
	draw.Draw(img, img.Rect, image.NewUniform(color.RGBA{58, 52, 70, 255}), image.Point{}, draw.Src)
	r := newRenderer(img)
	r.disc(420, 140, 70, color.RGBA{214, 170, 140, 255})
	r.disc(420, 420, 170, color.RGBA{38, 70, 110, 255})
	r.disc(160, 90, 40, color.RGBA{240, 200, 120, 255})
	return img
}

// bbcScenes are the BBC network page's previews: a music network with a song, a speech network with
// the programme after, and a black-roundel network with no programme picture between songs.
func bbcScenes(at time.Time, sky home.Weather) map[string]scene {
	show := func(title, sub string, startH, endH int, img *image.RGBA) radiometa.Programme {
		day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
		return radiometa.Programme{Title: title, Subtitle: sub, Start: day.Add(time.Duration(startH) * time.Hour),
			End: day.Add(time.Duration(endH) * time.Hour)}
	}
	green := color.RGBA{0, 0xf3, 0x20, 255}
	blue := color.RGBA{0, 0x4b, 0xe1, 255}
	black := color.RGBA{0, 0, 0, 255}
	white := color.RGBA{255, 255, 255, 255}
	sixMusic := &home.BBCLook{Network: "Radio 6 Music", Accent: green, Roundel: previewRoundel(green, black),
		On:    show("Craig Charles", "An uplifting mix of music and chat with Westside Cowboy", 13, 16, nil),
		Next:  show("Steve Lamacq", "", 16, 19, nil),
		OnArt: previewProgramme()}
	radio4 := &home.BBCLook{Network: "Radio 4", Accent: blue, Roundel: previewRoundel(blue, white),
		On:    show("The World at One", "Lunchtime news and analysis, with Sarah Montague", 13, 15, nil),
		Next:  show("The Archers", "", 15, 16, nil),
		OnArt: previewProgramme()}
	radio1 := &home.BBCLook{Network: "Radio 1", Accent: black, Roundel: previewRoundel(black, white),
		On:   show("Greg James", "", 13, 16, nil),
		Next: show("Dean McCullough", "", 16, 19, nil)}
	return map[string]scene{
		"nowplaying-bbc-song": {now: at, phase: "idle", nowPlaying: true, playing: true, weather: sky,
			radio: home.Radio{Playing: true, Now: "BBC Radio 6 Music", Title: "Seventeen Going Under", Artist: "Sam Fender",
				Thumb: previewMusicCover(), Music: true, BBC: sixMusic}},
		"nowplaying-bbc-talk": {now: at, phase: "idle", nowPlaying: true, playing: true, weather: sky,
			radio: home.Radio{Playing: true, Now: "BBC Radio 4", BBC: radio4}},
		// The volume bar over the page, in the network's colors rather than the theme's.
		"nowplaying-bbc-volume": {now: at, phase: "idle", nowPlaying: true, playing: true, weather: sky,
			showVolume: true, volume: 7,
			radio: home.Radio{Playing: true, Now: "BBC Radio 4", BBC: radio4}},
		"nowplaying-bbc-paused-noart": {now: at, phase: "idle", nowPlaying: true, paused: true, weather: sky,
			radio: home.Radio{Paused: true, Now: "BBC Radio 1", BBC: radio1}},
	}
}

// The network's color is the page's whatever it is, and what is written in it reads on the ground.
func TestBBCPaletteReads(t *testing.T) {
	for name, c := range map[string]color.RGBA{
		"6 Music": {0, 0xf3, 0x20, 255}, "Radio 4": {0, 0x4b, 0xe1, 255}, "Radio 1": {0, 0, 0, 255},
		"World Service": {0xb8, 0, 0, 255}, "Radio 2": {0xef, 0x70, 0x15, 255}, "none": {},
	} {
		p := bbcPaletteOf(c)
		if got := colorContrast(p.hi, p.ground); got < 4.5 {
			t.Errorf("%s: its color reads at %.1f:1 on the page", name, got)
		}
		if got := colorContrast(p.text, p.ground); got < 7 {
			t.Errorf("%s: the words read at %.1f:1", name, got)
		}
		if got := colorContrast(p.onHi, p.hi); got < 4.5 {
			t.Errorf("%s: the play button's mark reads at %.1f:1", name, got)
		}
	}
}

func TestBBCProgress(t *testing.T) {
	start := time.Date(2026, 11, 30, 13, 0, 0, 0, time.UTC)
	end := start.Add(3 * time.Hour)
	for _, c := range []struct {
		at   time.Time
		want float64
	}{{start.Add(-time.Minute), 0}, {start.Add(90 * time.Minute), 0.5}, {end.Add(time.Hour), 1}} {
		if got := bbcProgress(start, end, c.at); got != c.want {
			t.Errorf("at %v: %v, want %v", c.at, got, c.want)
		}
	}
	if got := bbcProgress(end, start, end); got != 0 {
		t.Errorf("a programme that ends before it starts: %v", got)
	}
}

// The volume bar over a BBC network's page is in the network's colors: its level in the page's own
// color, on the page's ground. Over anything else it keeps the theme's.
func TestTheVolumeBarTakesTheNetworksColors(t *testing.T) {
	previewFont(t)
	blue := color.RGBA{0, 0x4b, 0xe1, 255}
	look := &home.BBCLook{Network: "Radio 4", Accent: blue}
	pal := bbcPaletteOf(blue)
	draw := func(s scene) (fill, ground color.RGBA) {
		img := image.NewRGBA(image.Rect(0, 0, 960, 480))
		r := newRenderer(img)
		r.draw(s)
		top := r.h - r.s(volumeBarH)
		return img.RGBAAt(r.margin+r.s(4), top+r.s(56)+r.s(7)), img.RGBAAt(r.w/2, top+r.s(8))
	}
	at := time.Date(2026, 11, 30, 14, 30, 0, 0, time.Local)
	page := scene{now: at, phase: "idle", nowPlaying: true, playing: true, showVolume: true, volume: 7,
		radio: home.Radio{Playing: true, BBC: look}}
	if fill, ground := draw(page); fill != pal.hi || ground != pal.ground {
		t.Errorf("over the BBC page: fill %v ground %v, want %v on %v", fill, ground, pal.hi, pal.ground)
	}
	if fill, _ := draw(page); fill == amber {
		t.Error("the theme's own color over the BBC page")
	}
	// The palette is back after the frame.
	if amber == pal.hi || walnut == pal.ground || starOutline == pal.dim {
		t.Error("the network's colors outlived the frame")
	}
	page.phase = "replying"
	if fill, _ := draw(page); fill != amber {
		t.Errorf("over a reply: fill %v, want the theme's %v", fill, amber)
	}
}
