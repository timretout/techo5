package home

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
	"github.com/HuskerMinion/techo5/echod/internal/lib/radiometa"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

// A BBC station played here from Home Assistant's BBC Sounds integration (bbc-sounds-hacs) comes, like
// every stream Home Assistant plays here, through its ffmpeg proxy, which keeps neither the station's
// address nor its name: the page said "Radio" with nothing on it. What does name it is the action that
// played it: media_player.play_media with media-source://bbc_sounds/live/<service>, the BBC's own id
// for the network. Home Assistant tells an administrator's connection about every action called, so the
// device listens for that one, aimed at its own media player, and names the stream that follows as the
// BBC network it is (radiometa.BBCService), which brings the page drawn in the network's colors.
//
// Only an administrator's token hears actions called. With any other the device says so once in its
// log, and media_station (station_name.go) still names a BBC network by hand.

// bbcSoundsPrefix is how a BBC Sounds live station is addressed in Home Assistant.
const bbcSoundsPrefix = "media-source://bbc_sounds/live/"

// bbcSoundsNamed is how long after the play a stream already started is taken for it: Home Assistant
// asks the BBC for the stream and starts its proxy before the device can have asked the BBC its name.
const bbcSoundsNamed = 20 * time.Second

// bbcSoundsService is the BBC service a call_service event plays on entity, or "" when it is no BBC
// Sounds play of this device's.
func bbcSoundsService(data map[string]any, entity string) string {
	if entity == "" {
		return ""
	}
	if d, _ := data["domain"].(string); d != "media_player" {
		return ""
	}
	if s, _ := data["service"].(string); s != "play_media" {
		return ""
	}
	sd, _ := data["service_data"].(map[string]any)
	if sd == nil || !targets(sd["entity_id"], entity) {
		return ""
	}
	id := firstString(sd["media_content_id"], sd["media_id"])
	if m, _ := sd["media"].(map[string]any); id == "" && m != nil {
		id = firstString(m["media_content_id"], m["media_id"])
	}
	service, ok := strings.CutPrefix(strings.TrimSpace(id), bbcSoundsPrefix)
	if !ok {
		return ""
	}
	return strings.TrimSpace(service)
}

// targets is whether an entity_id given to an action (one id, a list, or a comma-separated string)
// names entity.
func targets(v any, entity string) bool {
	var ids []string
	switch t := v.(type) {
	case string:
		ids = strings.Split(t, ",")
	case []any:
		for _, x := range t {
			if s, ok := x.(string); ok {
				ids = append(ids, s)
			}
		}
	}
	for _, id := range ids {
		if strings.EqualFold(strings.TrimSpace(id), entity) {
			return true
		}
	}
	return false
}

func firstString(vs ...any) string {
	for _, v := range vs {
		if s, _ := v.(string); s != "" {
			return s
		}
	}
	return ""
}

// bbcSoundsLoop listens for BBC Sounds plays for as long as the device runs, connecting again after a
// connection ends: soon after one that worked, an hour later after one refused.
func (f *Feature) bbcSoundsLoop(ctx context.Context) {
	wait := time.Minute
	for {
		if hass.Get().Ready() {
			wait = f.hearBBCSounds(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// hearBBCSounds listens on one connection until it ends, and says how long to wait before the next.
func (f *Feature) hearBBCSounds(ctx context.Context) time.Duration {
	live, err := hass.Get().OpenLive(ctx)
	if err != nil {
		return time.Minute
	}
	defer live.Close()
	sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	err = live.SubscribeEvents(sctx, "call_service", func(data map[string]any) {
		// On the connection's reader: the entity is looked up and the BBC asked elsewhere.
		domain, _ := data["domain"].(string)
		service, _ := data["service"].(string)
		if domain != "media_player" || service != "play_media" {
			return
		}
		safe.Go("bbc sounds play", func() {
			if s := bbcSoundsService(data, speakerEntity()); s != "" {
				f.bbcSoundsPlayed(s)
			}
		})
	})
	cancel()
	if err != nil {
		slog.Info("radio: can't hear Home Assistant's BBC Sounds plays (it tells only an administrator's token), "+
			"so a BBC station it plays here is shown as Radio", "err", err)
		return time.Hour
	}
	slog.Debug("radio: listening for BBC Sounds plays")
	<-live.Done()
	return 10 * time.Second
}

// bbcSoundsPlayed names the stream Home Assistant is starting here as the BBC network service is.
func (f *Feature) bbcSoundsPlayed(service string) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	st := radiometa.BBCService(ctx, service, time.Now())
	slog.Info("radio: Home Assistant is playing a BBC Sounds station here", "service", service, "station", st.Name)
	f.nameStation(st.Name)
	// The stream may have started while the BBC was asked: that one is it.
	f.mu.Lock()
	named := f.listed == st.Name && f.url != "" && f.urlFromHA && f.urlName == "" &&
		time.Since(f.urlAt) < bbcSoundsNamed
	if named {
		f.urlName, f.listed = st.Name, ""
	}
	f.mu.Unlock()
	if named {
		f.Changed.Emit(struct{}{})
		f.pokeMeta()
	}
}
