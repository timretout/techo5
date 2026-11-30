package home

import (
	"image"
	"image/color"
	"strings"
	"sync"

	"github.com/HuskerMinion/techo5/echod/internal/lib/radiometa"
)

// Spotify and ARD Sounds, played here by Music Assistant, have pages of their own as a BBC network does
// (look.go). Which service a track is comes from Home Assistant (maService, ma_source.go); the page has
// nothing else to ask for. A Spotify song is headed by its title and who it is by, over the color its
// cover is mostly, with the cover on the right. An ARD Sounds episode is its podcast and the episode, as
// a BBC Sounds episode is; its radio is the station and what it says it plays.

// withMALook puts the page of the service a Music Assistant track comes from on r, where the service
// has one. service is the track's service as far as it is known yet; title, artist, album and live are
// the track as Sendspin gives them.
func withMALook(r Radio, service, title, artist, album string, live bool, o maOrigin) Radio {
	switch service {
	case maServiceSpotify:
		return withSpotifyLook(r, title, artist, album)
	case maServiceARDSounds:
		return withARDLook(r, title, artist, album, live)
	case "", maServiceBBCSounds:
		// The BBC is known by the track itself, before Home Assistant has said, or without it.
		return withMABBC(r, title, album, live, o)
	}
	return r
}

// withSpotifyLook is withMALook for a Spotify song.
func withSpotifyLook(r Radio, title, artist, album string) Radio {
	if strings.TrimSpace(title) == "" {
		return r
	}
	by := strings.TrimSpace(artist)
	if by == "" {
		by = strings.TrimSpace(album)
	}
	art := remoteCover()
	r.Look = maLooks.of(lookKey{brand: BrandSpotify, title: title, sub: by, art: art, thumb: r.Thumb}, func() *Look {
		return &Look{Brand: BrandSpotify, Name: "Spotify", Accent: coverColor(r.Thumb),
			On: radiometa.Programme{Title: strings.TrimSpace(title), Subtitle: by}, Art: art, OnDemand: true}
	})
	// The page is headed by the song: no card for it as well.
	r.NotSong = true
	return r
}

// withARDLook is withMALook for ARD Sounds: an episode of a podcast, or a station live.
func withARDLook(r Radio, title, artist, album string, live bool) Radio {
	title, artist, album = strings.TrimSpace(title), strings.TrimSpace(artist), strings.TrimSpace(album)
	if title == "" && album == "" {
		return r
	}
	var on radiometa.Programme
	song := false
	if live {
		// The station heads the page; what it says it plays is a song where it names who by, and the
		// line under the station otherwise.
		on.Title = album
		if on.Title == "" || sameTitle(album, title) {
			on.Title = title
		} else if artist != "" {
			song = true
		} else {
			on.Subtitle = title
		}
	} else {
		on.Title, on.Subtitle = maEpisodeLines(album, title)
	}
	art := remoteCover()
	r.Look = maLooks.of(lookKey{brand: BrandARDSounds, title: on.Title, sub: on.Subtitle, live: live, art: art}, func() *Look {
		return &Look{Brand: BrandARDSounds, Name: "ARD Sounds", On: on, Art: art, OnDemand: !live}
	})
	r.NotSong = !song
	return r
}

// lookKey is what a service's look is made from, so the same track has the same Look, and the page
// keeps what it made from it rather than making it again each frame.
type lookKey struct {
	brand      Brand
	title, sub string
	live       bool
	art, thumb *image.RGBA
}

// maLooks is the look made last.
var maLooks lookCache

type lookCache struct {
	mu   sync.Mutex
	key  lookKey
	look *Look
}

// of is the look for key, made with build when it is not the one made last.
func (c *lookCache) of(key lookKey, build func() *Look) *Look {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.look == nil || c.key != key {
		c.key, c.look = key, build()
	}
	return c.look
}

// coverColor is the color a cover is mostly, as Spotify lights a song's page with it: the most of its
// pixels, counted in coarse steps, with a colored step counting for more than a grey one, and the
// near-black and near-white (a border, a background, lettering) not at all. Zero for no cover, or one
// all black and white.
func coverColor(img *image.RGBA) color.RGBA {
	if img == nil {
		return color.RGBA{}
	}
	type bin struct {
		weight     float64
		r, g, b, n int
	}
	var bins [4096]bin
	p := img.Pix
	for i := 0; i+3 < len(p); i += 4 {
		r, g, b := p[i], p[i+1], p[i+2]
		hi, lo := max(r, g, b), min(r, g, b)
		if hi < 28 || lo > 230 {
			continue
		}
		sat := float64(hi-lo) / float64(hi)
		k := int(r>>4)<<8 | int(g>>4)<<4 | int(b>>4)
		bins[k].weight += 1 + 3*sat
		bins[k].r += int(r)
		bins[k].g += int(g)
		bins[k].b += int(b)
		bins[k].n++
	}
	best := -1
	for k := range bins {
		if bins[k].n > 0 && (best < 0 || bins[k].weight > bins[best].weight) {
			best = k
		}
	}
	if best < 0 {
		return color.RGBA{}
	}
	b := bins[best]
	return color.RGBA{uint8(b.r / b.n), uint8(b.g / b.n), uint8(b.b / b.n), 255}
}
