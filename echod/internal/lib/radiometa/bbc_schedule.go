package radiometa

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// What a BBC network is showing, for the page drawn in the network's own colors: the programme on now
// and the one after it, with their pictures, and the network's name and roundel. The BBC's own players
// read this from the same RMS service the song comes from (bbcNow); like the rest of this package it is
// not a documented API, and every failure is "no information".

// Programme is one entry of a network's schedule.
type Programme struct {
	Title    string // the programme: "Craig Charles"
	Subtitle string // this episode, where the BBC gives one: "Series 4 · Girlfriend with Benefits"
	Synopsis string // a sentence about this episode
	Start    time.Time
	End      time.Time
	Image    string // URL of the programme's picture, 16:9; may be empty
}

// Schedule is a BBC network's name, its roundel, and what it has on.
type Schedule struct {
	Network string    // the network's own short name: "Radio 6 Music"
	Roundel string    // URL of the network's roundel: its color, its number, nothing else
	On      Programme // zero when nothing on the schedule covers now
	Next    Programme // zero when the schedule says nothing after On
}

const (
	// bbcProgrammeSize is the recipe programme pictures are filled with: 16:9 as the BBC makes them,
	// and wide enough for half a Show 8.
	bbcProgrammeSize = "1280x720"
	// bbcRoundel is the network logo the page draws and takes the network's color from: the roundel
	// alone, in the network's color, transparent around it. The full lockup ("blocks-colour") is the
	// BBC blocks and the roundel on a white square, which would be a white square on the page.
	// "colour" is the BBC's spelling, in its file names: there is no color_450x450.png.
	bbcRoundelFile = "colour_450x450.png"
)

// serviceID is the shape of a BBC service id, "bbc_radio_fourfm"; anything else is not asked about.
var serviceID = regexp.MustCompile(`^[a-z0-9_]{3,64}$`)

// BBCSchedule asks the BBC what service is showing at now.
func BBCSchedule(ctx context.Context, service string, now time.Time) (Schedule, error) {
	var out struct {
		Data []struct {
			Start   string `json:"start"`
			End     string `json:"end"`
			Network struct {
				ShortTitle string `json:"short_title"`
				LogoURL    string `json:"logo_url"`
			} `json:"network"`
			Titles struct {
				Primary   string `json:"primary"`
				Secondary string `json:"secondary"`
				Tertiary  string `json:"tertiary"`
			} `json:"titles"`
			Synopses struct {
				Short string `json:"short"`
			} `json:"synopses"`
			ImageURL string `json:"image_url"`
		} `json:"data"`
	}
	if !serviceID.MatchString(service) {
		return Schedule{}, errNothing
	}
	if err := get(ctx, "https://rms.api.bbc.co.uk/v2/broadcasts/poll/"+url.PathEscape(service), &out); err != nil {
		return Schedule{}, err
	}
	var s Schedule
	on := -1
	progs := make([]Programme, len(out.Data))
	for i, d := range out.Data {
		start, err1 := time.Parse(time.RFC3339, d.Start)
		end, err2 := time.Parse(time.RFC3339, d.End)
		if err1 != nil || err2 != nil {
			continue
		}
		progs[i] = Programme{
			Title:    strings.TrimSpace(d.Titles.Primary),
			Subtitle: joinTitles(d.Titles.Secondary, d.Titles.Tertiary),
			Synopsis: strings.TrimSpace(d.Synopses.Short),
			Start:    start,
			End:      end,
			Image:    bbcPicture(d.ImageURL, bbcProgrammeSize),
		}
		if s.Network == "" {
			s.Network = strings.TrimSpace(d.Network.ShortTitle)
			s.Roundel = bbcLogo(d.Network.LogoURL, bbcRoundelFile)
		}
		if on < 0 && !now.Before(start) && now.Before(end) {
			on = i
		}
	}
	if on >= 0 {
		s.On = progs[on]
		// The poll lists in order of start; the next is the first to start once this one ends.
		for _, p := range progs[on+1:] {
			if !p.Start.IsZero() && !p.Start.Before(s.On.End) {
				s.Next = p
				break
			}
		}
	}
	return s, nil
}

// joinTitles is an episode's titles under its programme's: "Series 4 · Girlfriend with Benefits", or
// whichever of the two there is.
func joinTitles(secondary, tertiary string) string {
	secondary, tertiary = strings.TrimSpace(secondary), strings.TrimSpace(tertiary)
	switch {
	case tertiary == "" || strings.EqualFold(secondary, tertiary):
		return secondary
	case secondary == "":
		return tertiary
	}
	return secondary + " · " + tertiary
}

// bbcPicture fills an ichef picture address's {recipe} with size, and drops the BBC's flat grey
// stand-in, which says nothing a missing picture does not.
func bbcPicture(u, size string) string {
	if u == "" || strings.Contains(u, bbcNoArt) {
		return ""
	}
	return strings.ReplaceAll(u, "{recipe}", size)
}

// bbcLogo fills a network logo template ("…/networks/bbc_6music/{type}_{size}.{format}") to name one
// file, such as "colour_450x450.png". A template that is not one gives no address.
func bbcLogo(template, file string) string {
	const tail = "{type}_{size}.{format}"
	if !strings.HasSuffix(template, tail) || !strings.HasPrefix(template, "https://") {
		return ""
	}
	return strings.TrimSuffix(template, tail) + file
}

// BBCService is the station a BBC Sounds service id names, as Home Assistant's BBC Sounds integration
// plays it (media-source://bbc_sounds/live/<service>). Its name is the network's, from the BBC: "BBC
// Radio Scotland" for bbc_radio_scotland_fm. Without the BBC to ask, a network this package knows by name
// is named as the list would name it, and any other is "BBC Sounds", which is still the right page.
// The station is remembered under its name, so Resolve answers it without asking again.
func BBCService(ctx context.Context, service string, now time.Time) Station {
	st := Station{Service: "BBC", ID: service}
	if n, name, ok := bbcNetworkByService(service); ok {
		st.Name, st.Logo, st.Music = name, n.logo, n.music
	}
	if sch, err := BBCSchedule(ctx, service, now); err == nil && sch.Network != "" {
		st.Name = sch.Network
		if !strings.HasPrefix(strings.ToUpper(st.Name), "BBC") {
			st.Name = "BBC " + st.Name
		}
		if sch.Roundel != "" {
			st.Logo = sch.Roundel
		}
	}
	if st.Name == "" {
		st.Name = "BBC Sounds"
	}
	mu.Lock()
	resolved[st.Name] = st
	mu.Unlock()
	return st
}

// BBCKnown is the station a BBC service id names from what this package knows, without asking the BBC:
// for a network it knows, its name, logo and whether it plays music; for any other id of a service's
// shape, the station with the id alone, which the BBC's schedule names. ok is false for an id of no
// service's shape. Radio 4 is bbc_radio_fourfm here, as its schedule is, whichever of its ids is given.
func BBCKnown(service string) (st Station, ok bool) {
	if service == "bbc_radio_four" {
		service = "bbc_radio_fourfm"
	}
	if !serviceID.MatchString(service) {
		return Station{}, false
	}
	st = Station{Service: "BBC", ID: service}
	if n, name, known := bbcNetworkByService(service); known {
		st.Name, st.Logo, st.Music = name, n.logo, n.music
	}
	return st, true
}

// BBCNetworkNamed is the BBC network a name says, as a station with no stream to it: "BBC Radio 4" is
// bbc_radio_fourfm, named as the BBC names it. The name must say BBC, as a list's must (bbcNetworkName),
// unless bare is set: Music Assistant's BBC Sounds names an on-demand episode's network without it
// ("Radio 3"), and the caller has other reasons to believe it is the BBC's.
func BBCNetworkNamed(name string, bare bool) (Station, bool) {
	n, ok := bbcNetworkFor(name)
	if !ok && bare {
		n, ok = bbcNetworkFor("BBC " + name)
	}
	if !ok {
		return Station{}, false
	}
	st := Station{Service: "BBC", ID: n.service, Logo: n.logo, Music: n.music, Name: bbcServiceNames[n.service]}
	if st.Name == "" {
		st.Name = strings.TrimSpace(name)
	}
	return st, true
}

// bbcNetworkByService is the network this package knows with that service id, and the name a list
// would give it ("BBC Radio 6 Music").
func bbcNetworkByService(service string) (bbcNetwork, string, bool) {
	name, ok := bbcServiceNames[service]
	if !ok {
		return bbcNetwork{}, "", false
	}
	n, ok := bbcNetworkFor(name)
	return n, name, ok
}

// bbcServiceNames are the networks bbcNetworks knows, by service id, as the BBC names them.
var bbcServiceNames = map[string]string{
	"bbc_radio_one":                    "BBC Radio 1",
	"bbc_1xtra":                        "BBC Radio 1Xtra",
	"bbc_radio_two":                    "BBC Radio 2",
	"bbc_radio_three":                  "BBC Radio 3",
	"bbc_radio_fourfm":                 "BBC Radio 4",
	"bbc_radio_four_extra":             "BBC Radio 4 Extra",
	"bbc_radio_five_live":              "BBC Radio 5 Live",
	"bbc_radio_five_live_sports_extra": "BBC Radio 5 Sports Extra",
	"bbc_6music":                       "BBC Radio 6 Music",
	"bbc_asian_network":                "BBC Asian Network",
	"bbc_world_service":                "BBC World Service",
}

// bbcHosts are where the BBC's live streams are served from: its own hosts, and the CDN the playlists
// point at ("as-hls-uk-live.akamaized.net").
var bbcHosts = []string{".bbci.co.uk", ".bbc.co.uk", ".akamaized.net"}

// bbcStreamPart is a part of a stream's path that names its service: "bbc_6music", or the playlist or
// manifest named after it ("bbc_6music.m3u8", "bbc_6music.isml").
var bbcStreamPart = regexp.MustCompile(`^(bbc_[a-z0-9_]{2,60})(\.(m3u8|mpd|isml))?$`)

// BBCServiceInURL is the BBC service a live stream's address names, or "" for any other address. The
// BBC's playlists are named after the service they carry
// (https://a.files.bbci.co.uk/ms6/live/…/hls/uk/pc_hd_abr_v2/aks/bbc_6music.m3u8), as are their parts
// (…akamaized.net/pool_…/live/uk/bbc_6music/bbc_6music.isml/…), which is what Home Assistant's BBC Sounds
// integration hands a player once its proxy is out of the way.
func BBCServiceInURL(addr string) string {
	u, err := url.Parse(addr)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	ours := false
	for _, h := range bbcHosts {
		if strings.HasSuffix(host, h) {
			ours = true
		}
	}
	// The CDN carries anybody's streams: there, only a path of the BBC's live shape.
	if !ours || (strings.HasSuffix(host, ".akamaized.net") && !strings.Contains(u.Path, "/live/")) {
		return ""
	}
	for _, part := range strings.Split(u.Path, "/") {
		if m := bbcStreamPart.FindStringSubmatch(part); m != nil {
			return m[1]
		}
	}
	return ""
}

// pid is a BBC programme id, as an episode's: "m002tdbt".
var pid = regexp.MustCompile(`^[a-z0-9]{8,15}$`)

// BBCEpisodeNetwork is the network a BBC programme (an episode on demand, by its pid) is the BBC's for:
// its service id, "bbc_radio_three", and the station this package knows for it, if it knows it. A
// podcast's episode names its network nowhere else: Music Assistant's BBC Sounds gives it no publisher,
// and its title is the podcast's. Only the BBC is asked; ok is false for a programme of no network
// (bbc_webonly's clips, News's podcasts) or one the BBC does not know.
func BBCEpisodeNetwork(ctx context.Context, programme string) (service string, st Station, ok bool, err error) {
	if !pid.MatchString(programme) {
		return "", Station{}, false, fmt.Errorf("not a BBC programme id: %q", programme)
	}
	var out struct {
		Network *struct {
			ID         string `json:"id"`
			ShortTitle string `json:"short_title"`
		} `json:"network"`
	}
	if err := get(ctx, "https://rms.api.bbc.co.uk/v2/programmes/"+url.PathEscape(programme)+"/playable", &out); err != nil {
		return "", Station{}, false, err
	}
	if out.Network == nil || !serviceID.MatchString(out.Network.ID) {
		return "", Station{}, false, nil
	}
	service = out.Network.ID
	if n, name, known := bbcNetworkByService(service); known {
		return service, Station{Service: "BBC", ID: service, Logo: n.logo, Music: n.music, Name: name}, true, nil
	}
	return service, Station{}, false, nil
}
