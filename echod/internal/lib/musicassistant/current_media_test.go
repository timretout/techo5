package musicassistant

import (
	"encoding/json"
	"testing"
)

func TestPlayerAndEpisodeSayWhatPlays(t *testing.T) {
	var p PlayerState
	if err := json.Unmarshal([]byte(`{"player_id":"up1","available":true,"playback_state":"playing",
		"current_media":{"uri":"bbc_sounds://podcast_episode/w3ct8m04","media_type":"podcast_episode",
		"title":"Americast • Rubio v Vance","album":"Americast • Rubio v Vance"}}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.Current == nil || p.Current.URI != "bbc_sounds://podcast_episode/w3ct8m04" ||
		p.Current.MediaType != "podcast_episode" || p.Current.Title != "Americast • Rubio v Vance" {
		t.Errorf("Current = %+v", p.Current)
	}
	var idle PlayerState
	_ = json.Unmarshal([]byte(`{"player_id":"up1","current_media":null}`), &idle)
	if idle.Current != nil {
		t.Error("a player playing nothing has something current")
	}

	var it Item
	if err := json.Unmarshal([]byte(`{"uri":"bbc_sounds://podcast_episode/w3ct8m04","name":"News",
		"media_type":"podcast_episode","podcast":{"name":"Americast","uri":"bbc_sounds://podcast/p07h19zz"}}`), &it); err != nil {
		t.Fatal(err)
	}
	if it.Name != "News" || it.Podcast == nil || it.Podcast.Name != "Americast" {
		t.Errorf("episode = %+v, podcast %+v", it, it.Podcast)
	}
}
