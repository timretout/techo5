package home

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/radiometa"
)

// fakeBBC serves pictures and gives the schedule of any network a roundel and a programme's picture of
// its own, at the server; asked counts the pictures asked for, by path.
func fakeBBC(t *testing.T) (asked func(path string) int) {
	t.Helper()
	pic := testJPEG(t, 300, 300)
	var mu sync.Mutex
	n := map[string]int{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n[r.URL.Path]++
		mu.Unlock()
		_, _ = w.Write(pic)
	}))
	wasClient, wasSchedule := artClient, bbcSchedule
	artClient = srv.Client()
	bbcSchedule = func(_ context.Context, service string, now time.Time) (radiometa.Schedule, error) {
		return radiometa.Schedule{
			Network: service,
			Roundel: srv.URL + "/roundel/" + service,
			On:      radiometa.Programme{Title: "On", End: now.Add(time.Hour), Image: srv.URL + "/art/" + service},
		}, nil
	}
	bbcRoundels.mu.Lock()
	bbcRoundels.m = nil
	bbcRoundels.mu.Unlock()
	t.Cleanup(func() {
		artClient, bbcSchedule = wasClient, wasSchedule
		srv.Close()
	})
	return func(path string) int {
		mu.Lock()
		defer mu.Unlock()
		return n[path]
	}
}

// A new page goes up with the network's roundel and color before the programme's picture is fetched,
// which the next refresh brings.
func TestRefreshBBCPageBeforeItsPicture(t *testing.T) {
	asked := fakeBBC(t)
	ctx, now := context.Background(), time.Now()
	m := meta{st: radiometa.Station{Service: "BBC", ID: "bbc_6music"}}

	if !refreshBBC(ctx, &m, now, true) {
		t.Fatal("a new page: the picture is not said to be due")
	}
	first := m.bbc.look
	if first == nil || first.Roundel == nil || first.OnArt != nil {
		t.Fatalf("the first page: %+v, want a roundel and no picture yet", first)
	}
	if asked("/art/bbc_6music") != 0 {
		t.Error("the programme's picture was fetched before the page went up")
	}

	if refreshBBC(ctx, &m, now, true) {
		t.Error("the picture is still due once fetched")
	}
	if m.bbc.look == first || m.bbc.look.OnArt == nil {
		t.Fatal("the next refresh did not bring the picture")
	}
	if refreshBBC(ctx, &m, now, true); asked("/art/bbc_6music") != 1 {
		t.Errorf("the picture was fetched %d times", asked("/art/bbc_6music"))
	}
}

// A page that does not draw the programme's picture (an episode on demand) does not fetch it, until a
// page that does wants it.
func TestRefreshBBCNoPictureNotWanted(t *testing.T) {
	asked := fakeBBC(t)
	ctx, now := context.Background(), time.Now()
	m := meta{st: radiometa.Station{Service: "BBC", ID: "bbc_radio_three"}}
	for range 3 {
		if refreshBBC(ctx, &m, now, false) {
			t.Fatal("a picture not wanted is said to be due")
		}
	}
	if asked("/art/bbc_radio_three") != 0 {
		t.Fatal("the picture was fetched for a page that does not draw it")
	}
	refreshBBC(ctx, &m, now, true)
	if m.bbc.look.OnArt == nil || asked("/art/bbc_radio_three") != 1 {
		t.Fatal("the picture was not fetched once wanted")
	}
}

// A network played again has its roundel without fetching it again.
func TestRefreshBBCRoundelRemembered(t *testing.T) {
	asked := fakeBBC(t)
	ctx, now := context.Background(), time.Now()
	for _, id := range []string{"bbc_radio_fourfm", "bbc_6music", "bbc_radio_fourfm"} {
		m := meta{st: radiometa.Station{Service: "BBC", ID: id}}
		refreshBBC(ctx, &m, now, true)
		if m.bbc.look.Roundel == nil {
			t.Fatalf("%s: no roundel", id)
		}
	}
	if n := asked("/roundel/bbc_radio_fourfm"); n != 1 {
		t.Errorf("Radio 4's roundel was fetched %d times", n)
	}
}
