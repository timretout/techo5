package home

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/HuskerMinion/techo5/echod/internal/layout"
)

// What the device keeps of the BBC between plays and restarts, so a network's page is drawn with the
// track rather than once the BBC has been asked: each network's roundel and name as its schedule last
// gave them, and the network each podcast's episodes were last the BBC's for. The BBC is still asked,
// and what it says replaces what was kept.

// bbcKeptDir is where it is kept; tests put a directory of their own in.
var bbcKeptDir = filepath.Join(layout.StateDir, "bbc")

// bbcKeptNetwork is a network's page as far as it can be drawn without its schedule.
type bbcKeptNetwork struct {
	Name    string `json:"name"`    // the network's short name, as its schedule gives it
	Roundel string `json:"roundel"` // the roundel's address, as its schedule gives it
}

// bbcKeptNetworks are the networks read from or written to disk this run, by service id; a nil entry
// is one that is not kept.
var bbcKeptNetworks struct {
	mu sync.Mutex
	m  map[string]*bbcKeptLook
}

// bbcKeptLook is a kept network's page, and its roundel.
type bbcKeptLook struct {
	bbcKeptNetwork
	roundel bbcRoundel
}

// bbcKept is the network's page as kept for service, nil when none is.
func bbcKept(service string) *bbcKeptLook {
	if service == "" {
		return nil
	}
	bbcKeptNetworks.mu.Lock()
	defer bbcKeptNetworks.mu.Unlock()
	if k, ok := bbcKeptNetworks.m[service]; ok {
		return k
	}
	k := readKeptNetwork(service)
	if bbcKeptNetworks.m == nil {
		bbcKeptNetworks.m = map[string]*bbcKeptLook{}
	}
	bbcKeptNetworks.m[service] = k
	if k != nil {
		// The roundel is the one its address would fetch: a schedule naming it needs no fetch.
		keepRoundel(k.Roundel, k.roundel)
	}
	return k
}

func readKeptNetwork(service string) *bbcKeptLook {
	b, err := os.ReadFile(filepath.Join(bbcKeptDir, service+".json"))
	if err != nil {
		return nil
	}
	var k bbcKeptLook
	if json.Unmarshal(b, &k.bbcKeptNetwork) != nil || k.Roundel == "" {
		return nil
	}
	f, err := os.Open(filepath.Join(bbcKeptDir, service+".png"))
	if err != nil {
		return nil
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Rect, img, img.Bounds().Min, draw.Src)
	k.roundel = bbcRoundel{img: rgba, accent: roundelColor(rgba)}
	return &k
}

// keepBBCNetwork keeps service's page as its schedule has just given it, where it differs from what is
// kept.
func keepBBCNetwork(service, name, roundelURL string, r bbcRoundel) {
	if service == "" || roundelURL == "" || r.img == nil {
		return
	}
	if k := bbcKept(service); k != nil && k.Name == name && k.Roundel == roundelURL {
		return
	}
	k := &bbcKeptLook{bbcKeptNetwork: bbcKeptNetwork{Name: name, Roundel: roundelURL}, roundel: r}
	bbcKeptNetworks.mu.Lock()
	bbcKeptNetworks.m[service] = k
	bbcKeptNetworks.mu.Unlock()
	var pic bytes.Buffer
	meta, err := json.Marshal(k.bbcKeptNetwork)
	if err == nil {
		err = png.Encode(&pic, r.img)
	}
	if err == nil {
		err = os.MkdirAll(bbcKeptDir, 0o755)
	}
	base := filepath.Join(bbcKeptDir, service)
	// The picture first: a page is read only with its name beside it.
	if err == nil {
		err = writeFileAtomic(base+".png", pic.Bytes())
	}
	if err == nil {
		err = writeFileAtomic(base+".json", meta)
	}
	if err != nil {
		slog.Info("radio: keeping a BBC network's roundel", "service", service, "err", err)
	}
}

// bbcPodcastsKept is how many podcasts' networks are kept: far more than a house listens to.
const bbcPodcastsKept = 256

// bbcPodcasts are the networks podcasts' episodes were last the BBC's for, by podcast name; read from
// disk the first time one is wanted.
var bbcPodcasts struct {
	mu     sync.Mutex
	read   bool
	m      map[string]string
	writer sync.Mutex
}

func bbcPodcastsPath() string { return filepath.Join(bbcKeptDir, "podcasts.json") }

// bbcPodcastNetwork is the service id the podcast's episodes were last the BBC's for; "" when it is not
// known, or they were of no network.
func bbcPodcastNetwork(podcast string) string {
	if podcast == "" {
		return ""
	}
	bbcPodcasts.mu.Lock()
	defer bbcPodcasts.mu.Unlock()
	readPodcastsLocked()
	return bbcPodcasts.m[podcast]
}

func readPodcastsLocked() {
	if bbcPodcasts.read {
		return
	}
	bbcPodcasts.read = true
	bbcPodcasts.m = map[string]string{}
	if b, err := os.ReadFile(bbcPodcastsPath()); err == nil {
		_ = json.Unmarshal(b, &bbcPodcasts.m)
	}
}

// keepBBCPodcast keeps the network the BBC gave an episode of podcast, service, or that it gave none
// ("").
func keepBBCPodcast(podcast, service string) {
	if podcast == "" {
		return
	}
	// One write at a time, each of the map as it is once its change is made.
	bbcPodcasts.writer.Lock()
	defer bbcPodcasts.writer.Unlock()
	bbcPodcasts.mu.Lock()
	readPodcastsLocked()
	if bbcPodcasts.m[podcast] == service {
		bbcPodcasts.mu.Unlock()
		return
	}
	if service == "" {
		delete(bbcPodcasts.m, podcast)
	} else {
		if len(bbcPodcasts.m) >= bbcPodcastsKept {
			bbcPodcasts.m = map[string]string{}
		}
		bbcPodcasts.m[podcast] = service
	}
	b, err := json.Marshal(bbcPodcasts.m)
	bbcPodcasts.mu.Unlock()
	if err != nil {
		return
	}
	err = os.MkdirAll(bbcKeptDir, 0o755)
	if err == nil {
		err = writeFileAtomic(bbcPodcastsPath(), b)
	}
	if err != nil {
		slog.Info("radio: keeping a BBC podcast's network", "podcast", podcast, "err", err)
	}
}

// writeFileAtomic writes b to name by way of a file beside it, so a file read is never half written.
func writeFileAtomic(name string, b []byte) error {
	tmp := name + ".new"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, name)
}
