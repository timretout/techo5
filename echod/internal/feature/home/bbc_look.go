package home

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"log/slog"
	"net/http"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/picscale"
	"github.com/HuskerMinion/techo5/echod/internal/lib/radiometa"
)

// A BBC network's page is drawn in the network's own color, with its roundel, the programme on now and
// its picture, and what comes after it. The color is the roundel's: the BBC draws each network's
// roundel in that network's color (6 Music's green, Radio 4's blue, Radio 1's black), and nothing else
// the BBC sends names it.

// BBCLook is what a BBC network's page is drawn from. It is made anew when anything in it changes, and
// never changed after, so the screen can hold it while the next is made.
type BBCLook struct {
	Network string     // the network's name as the BBC gives it: "Radio 6 Music"
	Accent  color.RGBA // the network's color, from its roundel; zero when there is no roundel
	// Roundel is the network's roundel, transparent around it, at most bbcRoundelSide square.
	Roundel *image.RGBA
	On      radiometa.Programme // the programme on now; zero between listings
	Next    radiometa.Programme // the one after it; zero when not known
	// OnArt is the programme's picture, 16:9, at most bbcArtWide across; nil when it has none.
	OnArt *image.RGBA
	// OnDemand is an episode from BBC Sounds rather than the network live (ma_bbc.go): On is the
	// programme and the episode, with no times, and there is no Next.
	OnDemand bool
}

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
	look       *BBCLook
	asked      time.Time // when the schedule was last asked for
	roundelURL string    // the roundel shown, set once it has arrived
	artURL     string    // the programme's picture shown, the same way
	missing    bool      // a picture did not arrive, and is asked for again after bbcRetry
}

// refreshBBC brings next's BBC page up to date for its station, asking the BBC only when the station
// is new, the programme has ended, or bbcScheduleEvery has passed.
func refreshBBC(ctx context.Context, next *meta, now time.Time) {
	if next.st.Service != "BBC" || next.st.ID == "" {
		next.bbc = bbcState{}
		return
	}
	b := next.bbc
	var was BBCLook
	if b.look != nil {
		was = *b.look
	}
	over := !was.On.End.IsZero() && !now.Before(was.On.End)
	every := bbcScheduleEvery
	if b.missing {
		every = bbcRetry
	}
	if b.look != nil && !over && now.Sub(b.asked) < every {
		return
	}
	sch, err := radiometa.BBCSchedule(ctx, next.st.ID, now)
	b.asked = now
	if err != nil {
		slog.Info("radio: the BBC's schedule", "service", next.st.ID, "err", err)
		if b.look == nil {
			// The page still: the network's color comes with its logo, from what Resolve knew.
			sch = radiometa.Schedule{Roundel: next.st.Logo}
		} else {
			next.bbc = b
			return
		}
	}
	look := was
	b.missing = false
	look.Network, look.On, look.Next = sch.Network, sch.On, sch.Next
	if look.Network == "" {
		look.Network = next.st.Name
	}
	if sch.Roundel != b.roundelURL {
		look.Roundel, look.Accent = nil, color.RGBA{}
		if img, err := fetchPicture(ctx, sch.Roundel, bbcRoundelSide, bbcRoundelSide); err == nil && img != nil {
			look.Roundel, look.Accent = img, roundelColor(img)
			b.roundelURL = sch.Roundel
		} else if err != nil {
			slog.Info("radio: the BBC network's roundel", "url", sch.Roundel, "err", err)
			b.missing = true
		}
	}
	if sch.On.Image != b.artURL {
		look.OnArt = nil
		if img, err := fetchPicture(ctx, sch.On.Image, bbcArtWide, bbcArtWide); err == nil {
			look.OnArt = img
			b.artURL = sch.On.Image
		} else {
			slog.Info("radio: the BBC programme's picture", "url", sch.On.Image, "err", err)
			b.missing = true
		}
	}
	if b.look == nil || look != was {
		b.look = &look
	}
	next.bbc = b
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
