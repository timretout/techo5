package home

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/picscale"
	"github.com/HuskerMinion/techo5/echod/internal/lib/radiometa"
)

// A BBC network's page is drawn in the network's own color, with its roundel, the programme on now and
// its picture, and what comes after it. The color is the roundel's: the BBC draws each network's
// roundel in that network's color (6 Music's green, Radio 4's blue, Radio 1's black), and nothing else
// the BBC sends names it.

const (
	// bbcScheduleEvery is how often the schedule is asked for again while a network plays, besides at the
	// end of each programme: a schedule changes, for the news or the football.
	bbcScheduleEvery = 10 * time.Minute
	bbcRoundelSide   = 300
	// bbcRetry is how soon a picture that did not arrive is asked for again, rather than at the next
	// look at the schedule: a moment's failure would otherwise leave the page without it for minutes.
	bbcRetry   = time.Minute
	bbcArtWide = 1280
)

// bbcState is the poller's half of a BBC network's page: the look, and what it was made from.
type bbcState struct {
	look       *Look
	asked      time.Time // when the schedule was last asked for
	roundelURL string    // the roundel shown, set once it has arrived
	artURL     string    // the programme's picture shown, the same way
	missing    bool      // a picture did not arrive, and is asked for again after bbcRetry
	// artDue is the programme's picture not fetched yet: a new page goes up without it, and a page
	// that does not show it (an episode on demand) does not fetch it.
	artDue bool
	// kept is a page drawn from what was kept of the network (bbcKeptPage) before its schedule has
	// come: the next refresh asks for the schedule as for a new page, and keeps this page if the BBC
	// does not answer.
	kept bool
}

// bbcKeptPage is the page of st drawn from what was kept of it (bbc_kept.go), before its schedule has
// come; ok is false when nothing is kept of it.
func bbcKeptPage(st radiometa.Station) (bbcState, bool) {
	k := bbcKept(st.ID)
	if k == nil {
		return bbcState{}, false
	}
	look := &Look{Name: k.Name, Mark: k.roundel.img, Accent: k.roundel.accent}
	if look.Name == "" {
		look.Name = st.Name
	}
	return bbcState{look: look, roundelURL: k.Roundel, kept: true}, true
}

// bbcSchedule is radiometa.BBCSchedule; tests put their own in.
var bbcSchedule = radiometa.BBCSchedule

// refreshBBC brings next's BBC page up to date for its station, asking the BBC only when the station
// is new, the programme has ended, or bbcScheduleEvery has passed. wantArt is the page drawing the
// programme's picture.
//
// A new page is made from the schedule and the roundel alone, which give it its color, so it is drawn
// without waiting for the programme's picture too; artDue is then true, and the caller, having put the
// page up, asks again at once for the picture.
func refreshBBC(ctx context.Context, next *meta, now time.Time, wantArt bool) (artDue bool) {
	if next.st.Service != "BBC" || next.st.ID == "" {
		next.bbc = bbcState{}
		return false
	}
	b := next.bbc
	var was Look
	if b.look != nil {
		was = *b.look
	}
	look := was
	first := b.look == nil || b.kept
	over := !was.On.End.IsZero() && !now.Before(was.On.End)
	every := bbcScheduleEvery
	if b.missing {
		every = bbcRetry
	}
	// A page drawn from what was kept is new until its schedule comes, but asked for at the pace of a
	// failed one once the BBC has not answered.
	if (first && b.asked.IsZero()) || b.look == nil || over || now.Sub(b.asked) >= every {
		sch, err := bbcSchedule(ctx, next.st.ID, now)
		b.asked = now
		if err != nil {
			slog.Info("radio: the BBC's schedule", "service", next.st.ID, "err", err)
			if b.look != nil {
				// The page stands as it is; one drawn from what was kept asks again soon.
				b.missing = b.missing || b.kept
				next.bbc = b
				return false
			}
			// The page still: the network's color comes with its logo, from what Resolve knew.
			sch = radiometa.Schedule{Roundel: next.st.Logo}
		}
		b.missing = false
		look.Name, look.On, look.Next = sch.Network, sch.On, sch.Next
		if look.Name == "" {
			look.Name = next.st.Name
		}
		if sch.Roundel != b.roundelURL {
			look.Mark, look.Accent = nil, color.RGBA{}
			if r, err := bbcRoundelAt(ctx, sch.Roundel); err == nil && r.img != nil {
				look.Mark, look.Accent = r.img, r.accent
				b.roundelURL = sch.Roundel
				keepBBCNetwork(next.st.ID, look.Name, sch.Roundel, r)
			} else if err != nil {
				slog.Info("radio: the BBC network's roundel", "url", sch.Roundel, "err", err)
				b.missing = true
			}
		}
		if look.On.Image != b.artURL {
			look.Art, b.artURL, b.artDue = nil, "", true
		}
	}
	if b.artDue && wantArt && !first {
		b.artDue = false
		if img, err := fetchPicture(ctx, look.On.Image, bbcArtWide, bbcArtWide); err == nil {
			look.Art, b.artURL = img, look.On.Image
		} else {
			slog.Info("radio: the BBC programme's picture", "url", look.On.Image, "err", err)
			b.missing = true
		}
	}
	if first || look != was {
		b.look = &look
	}
	b.kept = false
	next.bbc = b
	return b.artDue && wantArt
}

// bbcRoundel is a network's roundel and the color taken from it.
type bbcRoundel struct {
	img    *image.RGBA
	accent color.RGBA
}

// bbcRoundelsKept is how many roundels are remembered: enough for the networks played in a day, each
// some 350 KB.
const bbcRoundelsKept = 8

// bbcRoundels are the roundels fetched, by address, so a network played again has its page in its
// color as soon as its schedule has come.
var bbcRoundels struct {
	mu sync.Mutex
	m  map[string]bbcRoundel
}

// bbcRoundelAt is the roundel at u, fetched the first time it is wanted; zero for no address.
func bbcRoundelAt(ctx context.Context, u string) (bbcRoundel, error) {
	bbcRoundels.mu.Lock()
	r, ok := bbcRoundels.m[u]
	bbcRoundels.mu.Unlock()
	if ok {
		return r, nil
	}
	img, err := fetchPicture(ctx, u, bbcRoundelSide, bbcRoundelSide)
	if err != nil || img == nil {
		return bbcRoundel{}, err
	}
	r = bbcRoundel{img: img, accent: roundelColor(img)}
	keepRoundel(u, r)
	return r, nil
}

// keepRoundel remembers r as the roundel at u.
func keepRoundel(u string, r bbcRoundel) {
	bbcRoundels.mu.Lock()
	defer bbcRoundels.mu.Unlock()
	if _, ok := bbcRoundels.m[u]; ok {
		return
	}
	if bbcRoundels.m == nil || len(bbcRoundels.m) >= bbcRoundelsKept {
		bbcRoundels.m = map[string]bbcRoundel{}
	}
	bbcRoundels.m[u] = r
}

// fetchPicture downloads a picture and scales it to fit within w by h, keeping its shape and, for a
// logo, its transparency. A picture smaller than that is kept at its own size.
func fetchPicture(ctx context.Context, u string, w, h int) (*image.RGBA, error) {
	if u == "" {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	res, err := artClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, &httpStatusError{u, res.Status}
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(http.MaxBytesReader(nil, res.Body, 8<<20)); err != nil {
		return nil, err
	}
	b := buf.Bytes()
	src, err := decodeWithin(b, artPixels(b), "a BBC picture from "+u, w, h)
	if err != nil {
		return nil, err
	}
	sb := src.Bounds()
	if sb.Dx() == 0 || sb.Dy() == 0 {
		return nil, nil
	}
	dw, dh := sb.Dx(), sb.Dy()
	if dw > w || dh > h {
		if dw*h > dh*w {
			dw, dh = w, max(1, sb.Dy()*w/sb.Dx())
		} else {
			dw, dh = max(1, sb.Dx()*h/sb.Dy()), h
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	if dw == sb.Dx() && dh == sb.Dy() {
		draw.Draw(dst, dst.Rect, src, sb.Min, draw.Src)
	} else {
		picscale.CatmullRom.Scale(dst, dst.Rect, src, sb, draw.Src)
	}
	return dst, nil
}

type httpStatusError struct{ url, status string }

func (e *httpStatusError) Error() string { return e.url + ": " + e.status }

// roundelColor is the color a roundel is mostly drawn in: the most common of its solid pixels. A
// roundel is the network's color with its number or name on it in white or black, so the color
// outnumbers the lettering several times over; the antialiased edge between them is spread across many
// colors and outnumbers neither.
func roundelColor(img *image.RGBA) color.RGBA {
	count := map[[3]uint8]int{}
	var best [3]uint8
	most := 0
	p := img.Pix
	for i := 0; i+3 < len(p); i += 4 {
		if p[i+3] < 250 {
			continue
		}
		k := [3]uint8{p[i], p[i+1], p[i+2]}
		count[k]++
		if count[k] > most {
			best, most = k, count[k]
		}
	}
	if most == 0 {
		return color.RGBA{}
	}
	return color.RGBA{best[0], best[1], best[2], 255}
}
