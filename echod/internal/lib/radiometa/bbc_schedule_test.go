package radiometa

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// rmsPoll is the shape of the BBC's broadcasts poll, cut to what is read, for 6 Music on an afternoon.
const rmsPoll = `{"data":[
 {"start":"2026-11-30T13:00:00Z","end":"2026-11-30T16:00:00Z",
  "network":{"short_title":"Radio 6 Music","logo_url":"https://sounds.files.bbci.co.uk/3.12.0/networks/bbc_6music/{type}_{size}.{format}"},
  "titles":{"primary":"Craig Charles","secondary":"An uplifting mix of music and chat"},
  "synopses":{"short":"Westside Cowboy join Craig."},
  "image_url":"https://ichef.bbci.co.uk/images/ic/{recipe}/p0m53lm4.jpg"},
 {"start":"2026-11-30T16:00:00Z","end":"2026-11-30T19:00:00Z",
  "network":{"short_title":"Radio 6 Music","logo_url":"https://sounds.files.bbci.co.uk/3.12.0/networks/bbc_6music/{type}_{size}.{format}"},
  "titles":{"primary":"Steve Lamacq","secondary":"Series 4","tertiary":"Episode Two"},
  "synopses":{"short":""},
  "image_url":"https://ichef.bbci.co.uk/images/ic/{recipe}/p0bqcdzf.jpg"}
]}`

type answer func(*http.Request) string

func (a answer) RoundTrip(r *http.Request) (*http.Response, error) {
	body := a(r)
	code := http.StatusOK
	if body == "" {
		code = http.StatusNotFound
	}
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Body: io.NopCloser(strings.NewReader(body)),
		Header: http.Header{}, Request: r}, nil
}

// serve answers this package's requests from a until the test ends.
func serve(t *testing.T, a answer) {
	t.Helper()
	was := client
	client = &http.Client{Transport: a}
	t.Cleanup(func() { client = was })
}

func TestBBCScheduleReadsWhatIsOnAndNext(t *testing.T) {
	var asked string
	serve(t, func(r *http.Request) string { asked = r.URL.String(); return rmsPoll })
	now := time.Date(2026, 11, 30, 14, 30, 0, 0, time.UTC)
	s, err := BBCSchedule(context.Background(), "bbc_6music", now)
	if err != nil {
		t.Fatal(err)
	}
	if asked != "https://rms.api.bbc.co.uk/v2/broadcasts/poll/bbc_6music" {
		t.Errorf("asked %s", asked)
	}
	if s.Network != "Radio 6 Music" {
		t.Errorf("network %q", s.Network)
	}
	if want := "https://sounds.files.bbci.co.uk/3.12.0/networks/bbc_6music/colour_450x450.png"; s.Roundel != want {
		t.Errorf("roundel %q, want %q", s.Roundel, want)
	}
	if s.On.Title != "Craig Charles" || s.On.Subtitle != "An uplifting mix of music and chat" ||
		s.On.Image != "https://ichef.bbci.co.uk/images/ic/1280x720/p0m53lm4.jpg" || s.On.End.Hour() != 16 {
		t.Errorf("on %+v", s.On)
	}
	// The BBC's grey stand-in is no picture.
	if s.Next.Title != "Steve Lamacq" || s.Next.Subtitle != "Series 4 · Episode Two" || s.Next.Image != "" {
		t.Errorf("next %+v", s.Next)
	}
}

func TestBBCScheduleBetweenListings(t *testing.T) {
	serve(t, func(*http.Request) string { return rmsPoll })
	s, err := BBCSchedule(context.Background(), "bbc_6music", time.Date(2026, 11, 30, 22, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if s.Network == "" || s.On.Title != "" || s.Next.Title != "" {
		t.Errorf("a time the poll does not cover: %+v", s)
	}
}

func TestBBCScheduleAsksOnlyForAServiceID(t *testing.T) {
	serve(t, func(r *http.Request) string { t.Errorf("asked %s", r.URL); return "" })
	if _, err := BBCSchedule(context.Background(), "../networks", time.Now()); err == nil {
		t.Error("a path was asked for as a service")
	}
}

func TestBBCServiceIsNamedByTheBBC(t *testing.T) {
	serve(t, func(*http.Request) string {
		return strings.ReplaceAll(strings.ReplaceAll(rmsPoll, "Radio 6 Music", "Radio Scotland"), "bbc_6music", "bbc_radio_scotland")
	})
	st := BBCService(context.Background(), "bbc_radio_scotland_fm", time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC))
	if st.Name != "BBC Radio Scotland" || st.ID != "bbc_radio_scotland_fm" || st.Service != "BBC" ||
		!strings.HasSuffix(st.Logo, "/bbc_radio_scotland/colour_450x450.png") {
		t.Errorf("%+v", st)
	}
	got, err := Resolve(context.Background(), "BBC Radio Scotland")
	if err != nil || got != st {
		t.Errorf("not remembered: %+v %v", got, err)
	}
}

func TestBBCServiceWithoutTheBBC(t *testing.T) {
	serve(t, func(*http.Request) string { return "" })
	if st := BBCService(context.Background(), "bbc_radio_fourfm", time.Now()); st.Name != "BBC Radio 4" || st.ID != "bbc_radio_fourfm" {
		t.Errorf("a known network: %+v", st)
	}
	if st := BBCService(context.Background(), "bbc_radio_cumbria", time.Now()); st.Name != "BBC Sounds" || st.ID != "bbc_radio_cumbria" {
		t.Errorf("an unknown one: %+v", st)
	}
}

// Every network named by service id is one bbcNetworks knows, under that same service.
func TestBBCServiceNamesAgree(t *testing.T) {
	for service, name := range bbcServiceNames {
		n, ok := bbcNetworkFor(name)
		if !ok || n.service != service {
			t.Errorf("%s is %q, which is %+v %v", service, name, n, ok)
		}
	}
}

func TestBBCServiceInURL(t *testing.T) {
	for addr, want := range map[string]string{
		"https://a.files.bbci.co.uk/ms6/live/3441A116-B12E-4D2F-ACA8-C1984642FA4B/audio/simulcast/hls/uk/pc_hd_abr_v2/aks/bbc_6music.m3u8":                "bbc_6music",
		"http://a.files.bbci.co.uk/ms6/live/3441A116/audio/simulcast/hls/nonuk/pc_hd_abr_v2/cf/bbc_world_service.m3u8":                                    "bbc_world_service",
		"https://as-hls-uk-live.akamaized.net/pool_81827798/live/uk/bbc_radio_fourfm/bbc_radio_fourfm.isml/bbc_radio_fourfm-audio%3d320000.norewind.m3u8": "bbc_radio_fourfm",
		"https://a.files.bbci.co.uk/ms6/live/x/audio/simulcast/dash/uk/pc_hd_abr_v2/aks/bbc_radio_scotland_fm.mpd":                                        "bbc_radio_scotland_fm",
		// Not the BBC's, or not a stream of one of its services.
		"https://stream.example.com/live/bbc_6music.m3u8":                           "",
		"https://someone.akamaized.net/hls/bbc_6music.m3u8":                         "",
		"https://ichef.bbci.co.uk/images/ic/1280x720/p0m53lm4.jpg":                  "",
		"http://homeassistant.local:8123/api/esphome/ffmpeg_proxy/abc/def.flac":     "",
		"ftp://a.files.bbci.co.uk/bbc_6music.m3u8":                                  "",
		"https://a.files.bbci.co.uk.evil.example/ms6/live/x/hls/uk/bbc_6music.m3u8": "",
	} {
		if got := BBCServiceInURL(addr); got != want {
			t.Errorf("%s: %q, want %q", addr, got, want)
		}
	}
}

// The BBC names its logo files in British spelling, which a sweep to "color" breaks without a sound:
// every network's page then draws in the stand-in orange with no roundel.
func TestTheRoundelIsTheBBCsOwnFileName(t *testing.T) {
	if bbcRoundelFile != "colour_450x450.png" {
		t.Errorf("the roundel is asked for as %q; the BBC serves colour_450x450.png", bbcRoundelFile)
	}
}

func TestBBCNetworkNamed(t *testing.T) {
	for _, c := range []struct {
		name   string
		bare   bool
		wantID string
		want   string
	}{
		{"BBC Radio 4", false, "bbc_radio_fourfm", "BBC Radio 4"},
		{"BBC Radio 6 Music", false, "bbc_6music", "BBC Radio 6 Music"},
		{"Radio 3", false, "", ""},
		{"Radio 3", true, "bbc_radio_three", "BBC Radio 3"},
		{"Radio 4 Extra", true, "bbc_radio_four_extra", "BBC Radio 4 Extra"},
		{"Greatest Hits", true, "", ""},
	} {
		st, ok := BBCNetworkNamed(c.name, c.bare)
		if ok != (c.wantID != "") || st.ID != c.wantID || st.Name != c.want || (ok && st.Service != "BBC") {
			t.Errorf("BBCNetworkNamed(%q, %v) = %+v, %v; want %q named %q", c.name, c.bare, st, ok, c.wantID, c.want)
		}
	}
}

// A podcast's episode says its network only to the BBC: Key Changes is Radio 3's.
func TestBBCEpisodeNetwork(t *testing.T) {
	var asked string
	serve(t, func(r *http.Request) string {
		asked = r.URL.String()
		return `{"type":"playable_item","urn":"urn:bbc:radio:episode:m002tdbt",` +
			`"network":{"id":"bbc_radio_three","key":"radio3","short_title":"Radio 3"},` +
			`"titles":{"primary":"Key Changes: Radio 3's Essential History of Classical Music","secondary":"1026: As simple as do-re-mi"}}`
	})
	svc, st, ok, err := BBCEpisodeNetwork(context.Background(), "m002tdbt")
	if err != nil || !ok || svc != "bbc_radio_three" || st.ID != "bbc_radio_three" || st.Name != "BBC Radio 3" {
		t.Errorf("= %q %+v %v %v", svc, st, ok, err)
	}
	if asked != "https://rms.api.bbc.co.uk/v2/programmes/m002tdbt/playable" {
		t.Errorf("asked %s", asked)
	}
	serve(t, func(*http.Request) string { return `{"type":"playable_item","network":null}` })
	if _, _, ok, err := BBCEpisodeNetwork(context.Background(), "p0abcdef"); ok || err != nil {
		t.Errorf("a programme of no network: %v %v", ok, err)
	}
	if _, _, _, err := BBCEpisodeNetwork(context.Background(), "../services"); err == nil {
		t.Error("asked the BBC about something that is no programme id")
	}
}
