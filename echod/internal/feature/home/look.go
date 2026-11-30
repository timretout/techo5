package home

import (
	"image"
	"image/color"

	"github.com/HuskerMinion/techo5/echod/internal/lib/radiometa"
)

// A service Music Assistant plays here can have a now-playing page drawn the way the service draws its
// own: a BBC network in its color with its roundel and schedule (ma_bbc.go), Spotify with the song's
// cover and the color taken from it, ARD Sounds in its navy with its blue and pink (ma_look.go). The
// page is the same page for all of them, laid out the same way with the classic page's buttons in their
// places; what differs is in a Look: whose it is, the color, the mark, what is on and its picture.

// Brand is whose page a Look is drawn as: it picks the page's colors, its mark and how its picture
// stands (feature/display, render_look.go).
type Brand int

const (
	// BrandBBC is a BBC network: its color is its roundel's, and its programme's picture fades in from
	// the right.
	BrandBBC Brand = iota
	// BrandSpotify is a song from Spotify: the page is lit with the color of its cover, which stands on
	// the right as a picture, with Spotify's green for what is pressed and how far through.
	BrandSpotify
	// BrandARDSounds is ARD Sounds' radio or an episode of one of its podcasts: its navy, its blue and
	// pink, and the picture on the right.
	BrandARDSounds
)

// Look is what a service's page is drawn from. It is made anew when anything in it changes, and never
// changed after, so the screen can hold it while the next is made.
type Look struct {
	Brand Brand
	// Name is what the page is headed with: the network's name as the BBC gives it ("Radio 6 Music"),
	// or the service's.
	Name string
	// Accent is the page's color: a BBC network's, from its roundel, or a Spotify song's, from its
	// cover; zero when there is none.
	Accent color.RGBA
	// Mark is a BBC network's roundel, transparent around it, at most bbcRoundelSide square; nil for a
	// service whose mark the page draws itself.
	Mark *image.RGBA
	On   radiometa.Programme // the programme, episode or song on now; zero between listings
	Next radiometa.Programme // the one after it; zero when not known
	// Art is the picture of what is on: a BBC programme's, 16:9, at most bbcArtWide across, or Music
	// Assistant's, square; nil when it has none.
	Art *image.RGBA
	// OnDemand is an episode or a song rather than a station live: On has no times, there is no Next,
	// and how far through it is is the track's own position.
	OnDemand bool
}
