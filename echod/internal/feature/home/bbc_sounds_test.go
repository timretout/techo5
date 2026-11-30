package home

import (
	"image"
	"image/color"
	"testing"
)

func TestBBCSoundsServiceIsTheOneThisDevicePlays(t *testing.T) {
	const me = "media_player.kitchen"
	play := func(sd map[string]any) map[string]any {
		return map[string]any{"domain": "media_player", "service": "play_media", "service_data": sd}
	}
	for name, c := range map[string]struct {
		data map[string]any
		want string
	}{
		"one entity": {play(map[string]any{"entity_id": me, "media_content_id": "media-source://bbc_sounds/live/bbc_6music"}), "bbc_6music"},
		"in a list": {play(map[string]any{"entity_id": []any{"media_player.office", "media_player.Kitchen"},
			"media_content_id": "media-source://bbc_sounds/live/bbc_radio_fourfm"}), "bbc_radio_fourfm"},
		"comma separated": {play(map[string]any{"entity_id": "media_player.office, media_player.kitchen",
			"media_content_id": "media-source://bbc_sounds/live/bbc_world_service"}), "bbc_world_service"},
		"media_id": {play(map[string]any{"entity_id": me, "media_id": "media-source://bbc_sounds/live/bbc_1xtra"}), "bbc_1xtra"},
		"the media field": {play(map[string]any{"entity_id": me, "media": map[string]any{
			"media_content_id": "media-source://bbc_sounds/live/bbc_radio_two"}}), "bbc_radio_two"},
		"another speaker": {play(map[string]any{"entity_id": "media_player.office", "media_content_id": "media-source://bbc_sounds/live/bbc_6music"}), ""},
		"another source":  {play(map[string]any{"entity_id": me, "media_content_id": "media-source://radio_browser/abc"}), ""},
		"a programme":     {play(map[string]any{"entity_id": me, "media_content_id": "media-source://bbc_sounds/m0034pcd"}), ""},
		"another action":  {map[string]any{"domain": "media_player", "service": "volume_set", "service_data": map[string]any{"entity_id": me}}, ""},
		"no service data": {map[string]any{"domain": "media_player", "service": "play_media"}, ""},
		"another domain":  {map[string]any{"domain": "script", "service": "play_media", "service_data": map[string]any{"entity_id": me}}, ""},
	} {
		if got := bbcSoundsService(c.data, me); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if got := bbcSoundsService(play(map[string]any{"entity_id": "", "media_content_id": "media-source://bbc_sounds/live/bbc_6music"}), ""); got != "" {
		t.Errorf("a device that does not know its own player took %q", got)
	}
}

// The roundel's color is its ground, not its lettering or the transparent corners.
func TestRoundelColorIsTheGround(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 60, 60))
	green, black := color.RGBA{0, 0xf3, 0x20, 255}, color.RGBA{0, 0, 0, 255}
	for y := 0; y < 60; y++ {
		for x := 0; x < 60; x++ {
			dx, dy := x-30, y-30
			switch {
			case dx*dx+dy*dy > 900: // transparent around the circle
			case dx > -8 && dx < 8:
				img.SetRGBA(x, y, black) // the number
			default:
				img.SetRGBA(x, y, green)
			}
		}
	}
	if got := roundelColor(img); got != green {
		t.Errorf("%v, want %v", got, green)
	}
	if got := roundelColor(image.NewRGBA(image.Rect(0, 0, 4, 4))); got != (color.RGBA{}) {
		t.Errorf("a clear picture has %v", got)
	}
}
