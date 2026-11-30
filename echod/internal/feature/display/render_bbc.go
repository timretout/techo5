//go:build !dot && !spot

package display

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/lib/picscale"
)

// A BBC network playing here has a page of its own, drawn the way the BBC draws its networks: in the
// network's color, with its roundel, the programme on air and its picture, how far through it is, the
// song where the network says one is playing, and what comes next. The color is the roundel's
// (home.BBCLook): 6 Music's green, Radio 4's blue, Radio 1's black. The controls at the foot are the
// classic page's, in the same places, so a finger finds them where it always has.

// bbcPalette is the page's colors, all from the network's one.
type bbcPalette struct {
	ground color.RGBA // the page: the network's color taken nearly to black
	glow   color.RGBA // the light across the top left
	hi     color.RGBA // the network's color made to read on the ground: the bar, the kicker, the play button
	onHi   color.RGBA // what reads on hi
	text   color.RGBA
	dim    color.RGBA
	track  color.RGBA // the bar's empty part
}

var (
	bbcWhite = color.RGBA{255, 255, 255, 255}
	bbcBlack = color.RGBA{8, 8, 10, 255}
)

// bbcPaletteOf makes the page's colors from the network's. A network drawn in black or grey (Radio 1)
// is drawn in white on near black, as the BBC draws it.
func bbcPaletteOf(accent color.RGBA) bbcPalette {
	if accent.A == 0 {
		accent = color.RGBA{0xff, 0x4c, 0x00, 255} // BBC Sounds' own orange, for a network with no roundel
	}
	var p bbcPalette
	p.ground = lerp(accent, bbcBlack, 0.86)
	p.glow = lerp(accent, bbcBlack, 0.55)
	p.text = bbcWhite
	p.hi = accent
	if saturation(accent) < 0.18 {
		p.hi = color.RGBA{242, 242, 242, 255}
	}
	// Lightened until it reads on the ground at 4.5:1, as text in it must.
	for t := 0.0; colorContrast(p.hi, p.ground) < 4.5 && t < 1; t += 0.05 {
		p.hi = lerp(accent, bbcWhite, t)
	}
	p.onHi = bbcBlack
	if colorContrast(bbcWhite, p.hi) > colorContrast(bbcBlack, p.hi) {
		p.onHi = bbcWhite
	}
	p.dim = lerp(bbcWhite, p.ground, 0.32)
	p.track = lerp(p.ground, bbcWhite, 0.18)
	return p
}

// saturation is how far a color is from grey, 0 to 1.
func saturation(c color.RGBA) float64 {
	hi := max(c.R, c.G, c.B)
	lo := min(c.R, c.G, c.B)
	if hi == 0 {
		return 0
	}
	return float64(hi-lo) / float64(hi)
}

// bbcPaint keeps what the page draws from pictures, made once for as long as they stay: the ground with
// the programme's picture laid into it, and the roundel and cover at the sizes the page draws them.
type bbcPaint struct {
	key    bbcGroundKey
	ground *image.RGBA
	logo   scaledSquare
	cover  scaledSquare
}

type bbcGroundKey struct {
	w, h   int
	accent color.RGBA
	art    *image.RGBA
	mark   *image.RGBA
}

// scaledSquare is one picture made into a side by side square, kept while the picture and side stay.
type scaledSquare struct {
	src  *image.RGBA
	side int
	out  *image.RGBA
}

func (q *scaledSquare) of(src *image.RGBA, side int) *image.RGBA {
	if src == nil || side <= 0 {
		return nil
	}
	if q.src == src && q.side == side {
		return q.out
	}
	out := image.NewRGBA(image.Rect(0, 0, side, side))
	picscale.CatmullRom.Scale(out, out.Rect, src, cover(src.Rect, out.Rect), draw.Src)
	q.src, q.side, q.out = src, side, out
	return out
}

// bbcNowPlaying draws the page.
func (r *renderer) bbcNowPlaying(s scene) {
	rd := s.radio
	b := rd.BBC
	pal := bbcPaletteOf(b.Accent)
	r.bbcGround(b, pal)

	// The program's own drawing (the clock, the buttons) in the network's colors, for this page only.
	inBBCColors(pal, func() {
		r.bbcHeader(b, pal)
		r.cornerClockDated(s)

		_, play, _ := r.transportButtons()
		r.bbcMiddle(s, b, pal, r.s(118), play.Min.Y-r.s(18))
		r.transportRow(s)
	})
}

// inBBCColors draws fn with the program's palette made the network's: what it draws with the theme's
// colors (the clock, the buttons, the star, the footer's "playing", the volume bar) comes out in the
// page's. Like onPhoto, the palette is
// package variables, so this is for the display's goroutine only, and the deferred restore puts it back
// however fn ends.
func inBBCColors(pal bbcPalette, fn func()) {
	g, a, t, d, rl, star := walnut, amber, cream, dim, ember, starOutline
	walnut, amber, cream, dim, ember, starOutline = pal.ground, pal.hi, pal.text, pal.dim, pal.track, pal.dim
	defer func() { walnut, amber, cream, dim, ember, starOutline = g, a, t, d, rl, star }()
	fn()
}

// bbcPage is the BBC network whose page the frame draws, or nil when it draws something else: a voice
// turn, the sunrise light, the screensaver, another page. What is drawn on the page after it (the
// footer's "playing") is in the network's colors as the page is.
func bbcPage(s scene) *home.BBCLook {
	switch s.phase {
	case "listening", "thinking", "replying", "lingering":
		return nil
	}
	if !s.nowPlaying || s.sunrise > 0 || s.slideshowScreensaver != nil {
		return nil
	}
	return s.radio.BBC
}

// bbcUnder is bbcPage for what lies over everything (the volume bar): nil too when the drawer or the
// apps are over the page, which are drawn in the theme's colors and would not match the network's.
func bbcUnder(s scene) *home.BBCLook {
	if s.showDrawer || s.appsPop {
		return nil
	}
	return bbcPage(s)
}

// bbcGround lays the ground: the network's color nearly black, lit from the top left, and on the right
// the programme's picture fading into it. Without a picture, the roundel large and faint stands there.
func (r *renderer) bbcGround(b *home.BBCLook, pal bbcPalette) {
	key := bbcGroundKey{w: r.w, h: r.h, accent: b.Accent, art: b.OnArt}
	if b.OnArt == nil {
		key.mark = b.Roundel
	}
	if r.bbc.ground == nil || r.bbc.key != key {
		r.bbc.key, r.bbc.ground = key, bbcGroundImage(r.w, r.h, pal, b.OnArt, key.mark)
	}
	draw.Draw(r.dst, r.dst.Rect, r.bbc.ground, image.Point{}, draw.Src)
}

func ease(t float64) float64 {
	t = clamp01(t)
	return t * t * (3 - 2*t)
}

// bbcGroundImage is bbcGround's picture, made whenever what it is made of changes.
func bbcGroundImage(w, h int, pal bbcPalette, art, mark *image.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fw, fh := float64(w), float64(h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := float64(x)/fw-0.12, (float64(y)/fh-0.0)*fh/fw
			glow := ease(1 - math.Sqrt(dx*dx+dy*dy)/0.75)
			c := lerp(pal.ground, pal.glow, 0.6*glow)
			img.SetRGBA(x, y, c)
		}
	}
	switch {
	case art != nil:
		x0 := w * 40 / 100
		hero := image.NewRGBA(image.Rect(0, 0, w-x0, h))
		picscale.CatmullRom.Scale(hero, hero.Rect, art, cover(art.Rect, hero.Rect), draw.Src)
		fade := 0.30 * fw
		for y := 0; y < h; y++ {
			fy := float64(y) / fh
			// Darker along the top and under the buttons at the foot, and most in the top right corner,
			// where the clock is: a programme's picture is often brightest there, with the BBC's blocks.
			row := 1 - 0.30*ease((0.30-fy)/0.30) - 0.62*ease((fy-0.55)/0.45)
			for x := x0; x < w; x++ {
				a := ease(float64(x-x0) / fade)
				if a <= 0 {
					continue
				}
				cx, cy := float64(w-x)/fw, float64(y)/fw
				v := max(0, row-0.85*ease(1-math.Sqrt(cx*cx*0.6+cy*cy*1.6)/0.36))
				i := hero.PixOffset(x-x0, y)
				p := color.RGBA{hero.Pix[i], hero.Pix[i+1], hero.Pix[i+2], 255}
				under := img.RGBAAt(x, y)
				// The picture toned to the network a little, so it sits in the page and not on it.
				p = lerp(p, pal.ground, 0.12)
				img.SetRGBA(x, y, lerp(under, lerp(under, p, v), a))
			}
		}
	case mark != nil:
		// The roundel, large and faint, half off the right edge: the network's mark as the page's picture.
		side := h * 125 / 100
		big := image.NewRGBA(image.Rect(0, 0, side, side))
		picscale.CatmullRom.Scale(big, big.Rect, mark, mark.Rect, draw.Src)
		ox, oy := w-side*58/100, (h-side)/2+h/10
		for y := 0; y < side; y++ {
			for x := 0; x < side; x++ {
				px, py := ox+x, oy+y
				if px < 0 || py < 0 || px >= w || py >= h {
					continue
				}
				i := big.PixOffset(x, y)
				al := float64(big.Pix[i+3]) / 255
				if al == 0 {
					continue
				}
				// Premultiplied: back to the color, then a seventh of it over the ground.
				c := color.RGBA{unpre(big.Pix[i], al), unpre(big.Pix[i+1], al), unpre(big.Pix[i+2], al), 255}
				img.SetRGBA(px, py, lerp(img.RGBAAt(px, py), c, 0.14*al))
			}
		}
	}
	return img
}

func unpre(v uint8, a float64) uint8 { return uint8(min(255, float64(v)/a+0.5)) }

// bbcHeader is the network's roundel and name, top left, with Live beside them.
func (r *renderer) bbcHeader(b *home.BBCLook, pal bbcPalette) {
	side := r.s(60)
	x, top := r.margin, r.s(26)
	if logo := r.bbc.logo.of(b.Roundel, side); logo != nil {
		draw.Draw(r.dst, image.Rect(x, top, x+side, top+side), logo, image.Point{}, draw.Over)
		x += side + r.s(16)
	}
	mid := top + side/2
	name := r.clipTo(r.small, b.Network, r.w/2-x)
	r.text(r.small, name, x, mid+r.s(12), pal.text)
	x += r.width(r.small, name) + r.s(16)
	if b.OnDemand {
		// An episode on demand is not on air.
		return
	}
	live := strings.ToUpper(tr("drawer_live"))
	pw, ph := r.width(r.micro, live)+r.s(36), r.s(28)
	pill := image.Rect(x, mid-ph/2, x+pw, mid+ph/2)
	if pill.Max.X < r.w/2+r.s(80) {
		r.roundRect(pill, ph/2, pal.hi)
		r.disc(pill.Min.X+r.s(14), mid, r.s(4), pal.onHi)
		r.text(r.micro, live, pill.Min.X+r.s(24), mid+r.s(6), pal.onHi)
	}
}

// bbcPiece is one thing in the middle of the page, laid out top to bottom.
type bbcPiece struct {
	h    int  // its height, gap after it included
	drop bool // left out first when the page has no room
	draw func(top int)
}

// bbcMiddle is the left column between the header and the buttons: when the programme is on, the
// programme, how far through it is, the song, and what is next. It is centred in the room there, and
// what will not fit is left out, least needed first.
func (r *renderer) bbcMiddle(s scene, b *home.BBCLook, pal bbcPalette, top, bottom int) {
	rd := s.radio
	colW := r.w*54/100 - r.margin
	x := r.margin
	on := b.On
	starting := radioStarting(rd)

	kicker := ""
	// How far through: the programme's slot live, the episode's own position on demand.
	frac, hasBar := 0.0, false
	if !on.Start.IsZero() && on.End.After(on.Start) {
		frac, hasBar = bbcProgress(on.Start, on.End, s.now), true
	}
	if !on.Start.IsZero() {
		kicker = shortClock(on.Start) + " – " + shortClock(on.End)
	}
	if b.OnDemand {
		if p := s.musicPosition; p.Dur > 0 {
			at := p.Now(s.now)
			kicker = musicTime(at) + " / " + musicTime(p.Dur)
			frac, hasBar = clamp01(float64(at)/float64(p.Dur)), true
		}
	}
	switch {
	case starting != "":
		kicker = tr("ui_starting")
	case s.paused && kicker != "":
		kicker = tr("drawer_paused") + "  ·  " + kicker
	case s.paused:
		kicker = tr("drawer_paused")
	case kicker == "":
		kicker = tr("now_playing")
	}
	headline := on.Title
	if headline == "" {
		headline = b.Network
	}
	if headline == "" {
		headline = rd.Now
	}
	sub := on.Subtitle
	if sub == "" || strings.EqualFold(sub, headline) {
		sub = on.Synopsis
	}
	song := rd.Title != "" && !rd.NotSong && starting == ""

	lines := r.wrap(r.title, headline, colW)
	if len(lines) > 2 {
		lines = lines[:2]
		lines[1] = r.clipTo(r.title, lines[1]+" …", colW)
	}
	pieces := []bbcPiece{{h: r.s(26) + r.s(14), draw: func(t int) {
		r.text(r.tiny, r.clipTo(r.tiny, kicker, colW), x, t+r.s(21), pal.hi)
	}}}
	titleLine := r.s(52)
	titles := func(n int) bbcPiece {
		return bbcPiece{h: n*titleLine + r.s(4), draw: func(t int) {
			for i, l := range lines[:n] {
				r.text(r.title, r.clipTo(r.title, l, colW), x, t+r.s(40)+i*titleLine, pal.text)
			}
		}}
	}
	pieces = append(pieces, titles(len(lines)))
	// The line under the headline: a live programme's subtitle, short, on one line; an episode on
	// demand's title, which is what the page is about and often a sentence, on two.
	subLines := []string{}
	if sub != "" {
		subLines = []string{sub}
		if b.OnDemand {
			if w := r.wrap(r.tiny, sub, colW); len(w) > 1 {
				subLines = w[:2]
				if len(w) > 2 {
					subLines[1] = subLines[1] + " " + strings.Join(w[2:], " ")
				}
			}
		}
	}
	subAt := -1
	subLine := r.s(26)
	subs := func(n int) bbcPiece {
		return bbcPiece{h: n*subLine + r.s(16), drop: true, draw: func(t int) {
			for i, l := range subLines[:n] {
				if n == 1 {
					l = sub
				}
				r.text(r.tiny, r.clipTo(r.tiny, l, colW), x, t+r.s(21)+i*subLine, pal.dim)
			}
		}}
	}
	if len(subLines) > 0 {
		subAt = len(pieces)
		pieces = append(pieces, subs(len(subLines)))
	}
	if hasBar {
		pieces = append(pieces, bbcPiece{h: r.s(6) + r.s(24), draw: func(t int) {
			f := frac
			bar := image.Rect(x, t, x+colW, t+r.s(6))
			r.roundRect(bar, bar.Dy()/2, pal.track)
			if w := int(f * float64(colW)); w >= bar.Dy() {
				r.roundRect(image.Rect(x, t, x+w, bar.Max.Y), bar.Dy()/2, pal.hi)
			}
		}})
	}
	if song {
		pieces = append(pieces, bbcPiece{h: r.s(100) + r.s(18), draw: func(t int) {
			r.bbcSongCard(rd, b, pal, image.Rect(x, t, x+colW, t+r.s(100)))
		}})
	}
	if nx := b.Next; nx.Title != "" && !nx.Start.IsZero() {
		pieces = append(pieces, bbcPiece{h: r.s(26), drop: song, draw: func(t int) {
			label := tr("next")
			r.text(r.tiny, label, x, t+r.s(21), pal.hi)
			lx := x + r.width(r.tiny, label) + r.s(14)
			rest := shortClock(nx.Start) + "  ·  " + nx.Title
			r.text(r.tiny, r.clipTo(r.tiny, rest, x+colW-lx), lx, t+r.s(21), pal.dim)
		}})
	}

	// What does not fit goes: an episode's second line, the optional pieces from the last, then a
	// headline's second line.
	room := bottom - top
	height := func() int {
		n := 0
		for _, p := range pieces {
			n += p.h
		}
		return n
	}
	if height() > room && len(subLines) == 2 {
		// The episode on one line before anything goes.
		pieces[subAt] = subs(1)
	}
	for i := len(pieces) - 1; i >= 0 && height() > room; i-- {
		if pieces[i].drop {
			pieces = append(pieces[:i], pieces[i+1:]...)
		}
	}
	if height() > room && len(lines) == 2 {
		lines[0] = r.clipTo(r.title, headline, colW)
		pieces[1] = titles(1)
	}
	y := top + max(0, (room-height())/2)
	for _, p := range pieces {
		p.draw(y)
		y += p.h
	}
}

// bbcSongCard is the song playing: its cover, Now playing over its title, and who it is by.
func (r *renderer) bbcSongCard(rd home.Radio, b *home.BBCLook, pal bbcPalette, card image.Rectangle) {
	r.roundRect(card, r.s(18), washOf(bbcWhite, 26))
	pad := r.s(14)
	side := card.Dy() - 2*pad
	pic := card.Min.Add(image.Pt(pad, pad))
	art := rd.Thumb
	if rd.Logo {
		art = nil
	}
	tx := pic.X
	switch {
	case art != nil:
		draw.Draw(r.dst, image.Rect(pic.X, pic.Y, pic.X+side, pic.Y+side), r.bbc.cover.of(art, side), image.Point{}, draw.Src)
		tx += side + r.s(18)
	default:
		r.roundRect(image.Rect(pic.X, pic.Y, pic.X+side, pic.Y+side), r.s(10), washOf(pal.hi, 60))
		r.iconIn(image.Rect(pic.X, pic.Y, pic.X+side, pic.Y+side), "music-note", 36, pal.hi)
		tx += side + r.s(18)
	}
	w := card.Max.X - pad - tx
	r.text(r.micro, r.clipTo(r.micro, strings.ToUpper(tr("now_playing")), w), tx, card.Min.Y+r.s(32), pal.hi)
	r.text(r.small, r.clipTo(r.small, rd.Title, w), tx, card.Min.Y+r.s(64), pal.text)
	r.text(r.tiny, r.clipTo(r.tiny, rd.Artist, w), tx, card.Min.Y+r.s(90), pal.dim)
}

// bbcProgress is how far through the programme from start to end now is, 0 to 1.
func bbcProgress(start, end, now time.Time) float64 {
	if !end.After(start) {
		return 0
	}
	return clamp01(float64(now.Sub(start)) / float64(end.Sub(start)))
}
