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

// A service Music Assistant plays here can have a page of its own (home.Look), drawn the way the
// service draws its own: a BBC network in its color, with its roundel, the programme on air and its
// picture, how far through it is, the song where the network says one is playing, and what comes next;
// a Spotify song lit with the color of its cover, the cover standing on the right; ARD Sounds in its navy
// with its blue and pink. The layout is the same for all of them, and the controls at the foot are the
// classic page's, in the same places, so a finger finds them where it always has. What a brand changes
// is its palette (lookPaletteOf), its mark (lookMark) and how its picture stands (lookGroundImage).

// lookPalette is the page's colors.
type lookPalette struct {
	ground color.RGBA // the page: the service's color taken nearly to black
	glow   color.RGBA // the light across the top left
	hi     color.RGBA // the service's color made to read on the ground: the bar, the play button
	onHi   color.RGBA // what reads on hi
	kick   color.RGBA // the line over the headline, and Next: hi, or for Spotify its grey
	bar2   color.RGBA // the bar's far end: hi, or ARD Sounds' pink for its blue to pink
	live   color.RGBA // the Live pill, and what reads on it
	onLive color.RGBA
	text   color.RGBA
	dim    color.RGBA
	track  color.RGBA // the bar's empty part
}

var (
	bbcWhite = color.RGBA{255, 255, 255, 255}
	bbcBlack = color.RGBA{8, 8, 10, 255}

	// Spotify's green, and the grey it writes its second lines in.
	spotifyGreen = color.RGBA{0x1e, 0xd7, 0x60, 255}
	spotifyGrey  = color.RGBA{0xb3, 0xb3, 0xb3, 255}
	spotifyBlack = color.RGBA{0x12, 0x12, 0x12, 255}
	// ARD Sounds' navy, the blue and pink of its mark, the blue it writes in on the navy, and its Live.
	ardNavy     = color.RGBA{0x00, 0x1e, 0x50, 255}
	ardBlue     = color.RGBA{0x08, 0x7b, 0xf4, 255}
	ardPurple   = color.RGBA{0x9b, 0x46, 0xbc, 255}
	ardPink     = color.RGBA{0xfd, 0x3e, 0x8b, 255}
	ardLightBlu = color.RGBA{0x8e, 0xbb, 0xff, 255}
	ardLive     = color.RGBA{0xd4, 0x15, 0x23, 255}
)

// lookPaletteOf is the page's colors for l.
func lookPaletteOf(l *home.Look) lookPalette {
	switch l.Brand {
	case home.BrandSpotify:
		// Spotify's own: white and grey on its near black, the cover's color across the top, its green.
		accent := l.Accent
		if accent.A == 0 {
			accent = color.RGBA{0x53, 0x53, 0x53, 255}
		}
		p := lookPalette{ground: spotifyBlack, hi: spotifyGreen, onHi: color.RGBA{0, 0, 0, 255},
			kick: spotifyGrey, bar2: spotifyGreen, text: bbcWhite, dim: spotifyGrey,
			track: color.RGBA{0x4d, 0x4d, 0x4d, 255}}
		// The cover's color, deep enough that white reads on it as well as on the black.
		p.glow = accent
		for t := 0.3; colorContrast(bbcWhite, p.glow) < 7 && t < 1; t += 0.05 {
			p.glow = lerp(accent, spotifyBlack, t)
		}
		p.live, p.onLive = p.hi, p.onHi
		return p
	case home.BrandARDSounds:
		ground := lerp(ardNavy, bbcBlack, 0.35)
		return lookPalette{ground: ground, glow: ardNavy, hi: ardLightBlu, onHi: ardNavy, kick: ardLightBlu,
			bar2: ardPink, live: ardLive, onLive: bbcWhite, text: bbcWhite, dim: lerp(bbcWhite, ground, 0.3),
			track: lerp(ground, bbcWhite, 0.18)}
	}
	return bbcPaletteOf(l.Accent)
}

// bbcPaletteOf makes a BBC network's page's colors from the network's. A network drawn in black or grey
// (Radio 1) is drawn in white on near black, as the BBC draws it.
func bbcPaletteOf(accent color.RGBA) lookPalette {
	if accent.A == 0 {
		accent = color.RGBA{0xff, 0x4c, 0x00, 255} // BBC Sounds' own orange, for a network with no roundel
	}
	var p lookPalette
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
	p.kick, p.bar2, p.live, p.onLive = p.hi, p.hi, p.hi, p.onHi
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

// lookPaint keeps what the page draws from pictures, made once for as long as they stay: the ground
// with the picture laid into it, and the roundel and cover at the sizes the page draws them.
type lookPaint struct {
	key    lookGroundKey
	ground *image.RGBA
	logo   scaledSquare
	cover  scaledSquare
}

type lookGroundKey struct {
	w, h   int
	brand  home.Brand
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

// lookNowPlaying draws the page.
func (r *renderer) lookNowPlaying(s scene) {
	l := s.radio.Look
	pal := lookPaletteOf(l)
	r.lookGround(l, pal)
	if lookCovered(l) && l.Art == nil {
		// No picture: a note on the card where it would stand.
		r.iconIn(r.lookCard(), "music-note", 88, pal.dim)
	}

	// The program's own drawing (the clock, the buttons) in the page's colors, for this page only.
	inLookColors(pal, func() {
		r.lookHeader(l, pal)
		r.cornerClockDated(s)

		_, play, _ := r.transportButtons()
		r.lookMiddle(s, l, pal, r.s(118), play.Min.Y-r.s(18))
		r.transportRow(s)
	})
}

// inLookColors draws fn with the program's palette made the page's: what it draws with the theme's
// colors (the clock, the buttons, the star, the footer's "playing", the volume bar) comes out in the
// page's. Like onPhoto, the palette is package variables, so this is for the display's goroutine only,
// and the deferred restore puts it back however fn ends.
func inLookColors(pal lookPalette, fn func()) {
	g, a, t, d, rl, star := walnut, amber, cream, dim, ember, starOutline
	walnut, amber, cream, dim, ember, starOutline = pal.ground, pal.hi, pal.text, pal.dim, pal.track, pal.dim
	defer func() { walnut, amber, cream, dim, ember, starOutline = g, a, t, d, rl, star }()
	fn()
}

// lookPage is the service's page the frame draws, or nil when it draws something else: a voice turn,
// the sunrise light, the screensaver, another page. What is drawn on the page after it (the footer's
// "playing") is in the page's colors as the page is.
func lookPage(s scene) *home.Look {
	switch s.phase {
	case "listening", "thinking", "replying", "lingering":
		return nil
	}
	if !s.nowPlaying || s.sunrise > 0 || s.slideshowScreensaver != nil {
		return nil
	}
	return s.radio.Look
}

// lookUnder is lookPage for what lies over everything (the volume bar): nil too when the drawer or the
// apps are over the page, which are drawn in the theme's colors and would not match the page's.
func lookUnder(s scene) *home.Look {
	if s.showDrawer || s.appsPop {
		return nil
	}
	return lookPage(s)
}

// lookCovered is whether l's picture stands on the right as a picture of its own, as a cover does,
// rather than fading into the ground behind the words, as a BBC programme's does.
func lookCovered(l *home.Look) bool { return l.Brand != home.BrandBBC }

// lookCard is where a covered page's picture stands: square, on the right, between the clock and the
// buttons.
func (r *renderer) lookCard() image.Rectangle {
	_, play, _ := r.transportButtons()
	top, bottom := r.s(112), play.Min.Y-r.s(22)
	side := min(bottom-top, r.w*36/100)
	x1 := r.w - r.margin
	y := top + (bottom-top-side)/2
	return image.Rect(x1-side, y, x1, y+side)
}

// lookGround lays the ground (lookGroundImage), made again only when what it is made of changes.
func (r *renderer) lookGround(l *home.Look, pal lookPalette) {
	key := lookGroundKey{w: r.w, h: r.h, brand: l.Brand, accent: l.Accent, art: l.Art}
	if l.Art == nil && !lookCovered(l) {
		key.mark = l.Mark
	}
	if r.page.ground == nil || r.page.key != key {
		var card image.Rectangle
		if lookCovered(l) {
			card = r.lookCard()
		}
		r.page.key, r.page.ground = key, lookGroundImage(r.w, r.h, l.Brand, pal, l.Art, key.mark, card, r.s(18))
	}
	draw.Draw(r.dst, r.dst.Rect, r.page.ground, image.Point{}, draw.Src)
}

func ease(t float64) float64 {
	t = clamp01(t)
	return t * t * (3 - 2*t)
}

// lookGroundImage is lookGround's picture. A BBC network's is its color nearly black, lit from the top
// left, and on the right the programme's picture fading into it; without a picture, the roundel large
// and faint stands there. Spotify's is the cover's color at the top going down into its black, and ARD
// Sounds' its navy lit blue from the lower left and pink from the right; on both the picture stands on
// the right in card, its corners rounded to round.
func lookGroundImage(w, h int, brand home.Brand, pal lookPalette, art, mark *image.RGBA, card image.Rectangle, round int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fw, fh := float64(w), float64(h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var c color.RGBA
			switch brand {
			case home.BrandSpotify:
				c = lerp(pal.glow, pal.ground, ease(float64(y)/fh/0.85))
			case home.BrandARDSounds:
				bx, by := float64(x)/fw, (float64(y)/fh-1)*fh/fw
				blue := ease(1 - math.Sqrt(bx*bx+by*by)/0.7)
				px, py := float64(x)/fw-0.95, (float64(y)/fh-0.15)*fh/fw
				pink := ease(1 - math.Sqrt(px*px+py*py)/0.55)
				c = lerp(pal.ground, pal.glow, 0.9)
				c = lerp(c, ardBlue, 0.30*blue)
				c = lerp(c, ardPink, 0.16*pink)
			default:
				dx, dy := float64(x)/fw-0.12, (float64(y)/fh-0.0)*fh/fw
				glow := ease(1 - math.Sqrt(dx*dx+dy*dy)/0.75)
				c = lerp(pal.ground, pal.glow, 0.6*glow)
			}
			img.SetRGBA(x, y, c)
		}
	}
	switch {
	case !card.Empty():
		cardOnGround(img, card, round, art, pal)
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

// cardOnGround stands art in card on img: a soft shadow under it, and its corners rounded. Without a
// picture the card is the bar's grey, for the page to draw a note on.
func cardOnGround(img *image.RGBA, card image.Rectangle, round int, art *image.RGBA, pal lookPalette) {
	var pic *image.RGBA
	if art != nil {
		pic = image.NewRGBA(image.Rect(0, 0, card.Dx(), card.Dy()))
		picscale.CatmullRom.Scale(pic, pic.Rect, art, cover(art.Rect, pic.Rect), draw.Src)
	}
	x0, y0, x1, y1 := rectF(card)
	rad := float64(round)
	shadow := float64(card.Dx()) / 14
	drop := shadow / 2
	area := card.Inset(-int(shadow) - 2).Add(image.Pt(0, int(drop))).Union(card).Intersect(img.Rect)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			under := img.RGBAAt(x, y)
			// The shadow: darker the nearer the card, a little below it as from a light above, and
			// soft at its edge as at its middle.
			if d := rrDist(px, py-drop, x0, y0, x1, y1, rad); d < shadow {
				under = lerp(under, color.RGBA{0, 0, 0, 255}, 0.5*ease((shadow-d)/(2*shadow)))
			}
			a := clamp01(0.5 - rrDist(px, py, x0, y0, x1, y1, rad))
			if a > 0 {
				c := pal.track
				if pic != nil {
					c = pic.RGBAAt(x-card.Min.X, y-card.Min.Y)
					c.A = 255
				}
				under = lerp(under, c, a)
			}
			img.SetRGBA(x, y, under)
		}
	}
}

func unpre(v uint8, a float64) uint8 { return uint8(min(255, float64(v)/a+0.5)) }

// lookHeader is the service's mark and name, top left, with Live beside them.
func (r *renderer) lookHeader(l *home.Look, pal lookPalette) {
	side := r.s(60)
	x, top := r.margin, r.s(26)
	if r.lookMark(l, image.Rect(x, top, x+side, top+side)) {
		x += side + r.s(16)
	}
	mid := top + side/2
	name := r.clipTo(r.small, l.Name, r.w/2-x)
	r.text(r.small, name, x, mid+r.s(12), pal.text)
	x += r.width(r.small, name) + r.s(16)
	if l.OnDemand {
		// An episode on demand, or a song, is not on air.
		return
	}
	live := strings.ToUpper(tr("drawer_live"))
	pw, ph := r.width(r.micro, live)+r.s(36), r.s(28)
	pill := image.Rect(x, mid-ph/2, x+pw, mid+ph/2)
	if pill.Max.X < r.w/2+r.s(80) {
		r.roundRect(pill, ph/2, pal.live)
		r.disc(pill.Min.X+r.s(14), mid, r.s(4), pal.onLive)
		r.text(r.micro, live, pill.Min.X+r.s(24), mid+r.s(6), pal.onLive)
	}
}

// lookMark draws l's mark in box: a BBC network's roundel, Spotify's three waves on its green disc, ARD
// Sounds' blue, purple and pink with an S over them. false when there is none to draw.
func (r *renderer) lookMark(l *home.Look, box image.Rectangle) bool {
	switch l.Brand {
	case home.BrandSpotify:
		r.spotifyMark(box)
		return true
	case home.BrandARDSounds:
		r.ardMark(box)
		return true
	}
	logo := r.page.logo.of(l.Mark, box.Dx())
	if logo == nil {
		return false
	}
	draw.Draw(r.dst, box, logo, image.Point{}, draw.Over)
	return true
}

// spotifyMark is Spotify's: a green disc with three waves across it in black, each shorter and thinner
// than the one over it.
func (r *renderer) spotifyMark(box image.Rectangle) {
	rad := float64(box.Dx()) / 2
	cx, cy := float64(box.Min.X)+rad, float64(box.Min.Y)+rad
	r.aaDisc(cx, cy, rad, spotifyGreen)
	// Each wave is part of a ring around a point below the disc, in units of the disc's radius: the
	// ring's radius, its stroke, and how far either side of the middle it reaches.
	waves := [...]struct{ ring, stroke, reach, rise float64 }{
		{1.95, 0.19, 0.60, -0.36}, {1.60, 0.155, 0.50, -0.02}, {1.27, 0.125, 0.40, 0.29},
	}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			px, py := (float64(x)+0.5-cx)/rad, (float64(y)+0.5-cy)/rad
			cover := 0.0
			for _, wv := range waves {
				oy := wv.rise + wv.ring // the ring's middle, below the disc
				// The ends are where the ring is reach either side of the middle.
				ex := wv.reach
				ey := oy - math.Sqrt(wv.ring*wv.ring-ex*ex)
				var d float64
				if math.Abs(px) <= ex*(oy-py)/(oy-ey) && py < oy {
					d = math.Abs(math.Hypot(px, py-oy)-wv.ring) - wv.stroke/2
				} else {
					d = math.Hypot(math.Abs(px)-ex, py-ey) - wv.stroke/2
				}
				cover = max(cover, clamp01(0.5-d*rad))
			}
			if cover > 0 {
				r.blendAt(x, y, color.RGBA{0, 0, 0, 255}, cover)
			}
		}
	}
}

// ardMark is ARD Sounds': blue, purple and pink rounds overlapping, light at their middle, and a white S
// over them.
func (r *renderer) ardMark(box image.Rectangle) {
	rad := float64(box.Dx()) / 2
	cx, cy := float64(box.Min.X)+rad, float64(box.Min.Y)+rad
	r.aaDisc(cx-rad*0.22, cy, rad*0.78, ardBlue)
	r.aaDisc(cx+rad*0.22, cy, rad*0.78, ardPink)
	r.aaDisc(cx, cy, rad*0.70, lerp(ardPurple, bbcWhite, 0.25))
	s := "S"
	r.text(r.small, s, int(cx)-r.width(r.small, s)/2, int(cy)+r.s(11), bbcWhite)
}

// lookPiece is one thing in the middle of the page, laid out top to bottom.
type lookPiece struct {
	h    int  // its height, gap after it included
	drop bool // left out first when the page has no room
	draw func(top int)
}

// lookMiddle is the left column between the header and the buttons: the programme, episode or song,
// how far through it is, the song a network plays, and what is next. It is centred in the room there,
// and what will not fit is left out, least needed first.
func (r *renderer) lookMiddle(s scene, b *home.Look, pal lookPalette, top, bottom int) {
	rd := s.radio
	colW := r.w*54/100 - r.margin
	if lookCovered(b) {
		// Up to the picture on the right.
		colW = r.lookCard().Min.X - r.s(40) - r.margin
	}
	x := r.margin
	on := b.On
	starting := radioStarting(rd)

	kicker := ""
	// How far through: the programme's slot live, the episode's own position on demand.
	frac, hasBar := 0.0, false
	if !on.Start.IsZero() && on.End.After(on.Start) {
		frac, hasBar = slotProgress(on.Start, on.End, s.now), true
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
		headline = b.Name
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
	pieces := []lookPiece{{h: r.s(26) + r.s(14), draw: func(t int) {
		r.text(r.tiny, r.clipTo(r.tiny, kicker, colW), x, t+r.s(21), pal.kick)
	}}}
	titleLine := r.s(52)
	titles := func(n int) lookPiece {
		return lookPiece{h: n*titleLine + r.s(4), draw: func(t int) {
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
	subs := func(n int) lookPiece {
		return lookPiece{h: n*subLine + r.s(16), drop: true, draw: func(t int) {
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
		pieces = append(pieces, lookPiece{h: r.s(6) + r.s(24), draw: func(t int) {
			f := frac
			bar := image.Rect(x, t, x+colW, t+r.s(6))
			r.roundRect(bar, bar.Dy()/2, pal.track)
			if w := int(f * float64(colW)); w >= bar.Dy() {
				r.lookBar(image.Rect(x, t, x+w, bar.Max.Y), colW, pal)
			}
		}})
	}
	if song {
		pieces = append(pieces, lookPiece{h: r.s(100) + r.s(18), draw: func(t int) {
			r.songCard(rd, pal, image.Rect(x, t, x+colW, t+r.s(100)))
		}})
	}
	if nx := b.Next; nx.Title != "" && !nx.Start.IsZero() {
		pieces = append(pieces, lookPiece{h: r.s(26), drop: song, draw: func(t int) {
			label := tr("next")
			r.text(r.tiny, label, x, t+r.s(21), pal.kick)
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

// songCard is the song a station plays: its cover, Now playing over its title, and who it is by.
func (r *renderer) songCard(rd home.Radio, pal lookPalette, card image.Rectangle) {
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
		draw.Draw(r.dst, image.Rect(pic.X, pic.Y, pic.X+side, pic.Y+side), r.page.cover.of(art, side), image.Point{}, draw.Src)
		tx += side + r.s(18)
	default:
		r.roundRect(image.Rect(pic.X, pic.Y, pic.X+side, pic.Y+side), r.s(10), washOf(pal.hi, 60))
		r.iconIn(image.Rect(pic.X, pic.Y, pic.X+side, pic.Y+side), "music-note", 36, pal.hi)
		tx += side + r.s(18)
	}
	w := card.Max.X - pad - tx
	r.text(r.micro, r.clipTo(r.micro, strings.ToUpper(tr("now_playing")), w), tx, card.Min.Y+r.s(32), pal.kick)
	r.text(r.small, r.clipTo(r.small, rd.Title, w), tx, card.Min.Y+r.s(64), pal.text)
	r.text(r.tiny, r.clipTo(r.tiny, rd.Artist, w), tx, card.Min.Y+r.s(90), pal.dim)
}

// slotProgress is how far through the programme from start to end now is, 0 to 1.
func slotProgress(start, end, now time.Time) float64 {
	if !end.After(start) {
		return 0
	}
	return clamp01(float64(now.Sub(start)) / float64(end.Sub(start)))
}

// lookBar is the bar's filled part, in done, of a bar full long: hi, or hi going into bar2 along the
// whole bar, so the far color shows only as far as it has got.
func (r *renderer) lookBar(done image.Rectangle, full int, pal lookPalette) {
	if pal.bar2 == pal.hi {
		r.roundRect(done, done.Dy()/2, pal.hi)
		return
	}
	// Drawn in slices, each its own color, under one rounded outline laid as a mask.
	mask := image.NewRGBA(image.Rect(0, 0, done.Dx(), done.Dy()))
	m := newRenderer(mask)
	m.roundRect(mask.Rect, done.Dy()/2, color.RGBA{255, 255, 255, 255})
	for x := 0; x < done.Dx(); x++ {
		c := lerp(pal.hi, pal.bar2, float64(x)/float64(max(1, full)))
		for y := 0; y < done.Dy(); y++ {
			if a := mask.Pix[mask.PixOffset(x, y)+3]; a > 0 {
				r.blendAt(done.Min.X+x, done.Min.Y+y, c, float64(a)/255)
			}
		}
	}
}
