package media

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// fakeDecoder stands in for the image's decoder until the test ends: it gives pcm for whatever it is
// asked for, and keeps what it was asked for.
func fakeDecoder(t *testing.T, pcm []byte) *[]string {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	SetDecoder(func(_ context.Context, url string) (io.ReadCloser, error) {
		mu.Lock()
		asked = append(asked, url)
		mu.Unlock()
		return io.NopCloser(bytes.NewReader(pcm)), nil
	}, func() bool { return true })
	t.Cleanup(func() { SetDecoder(nil, nil) })
	return &asked
}

// A stream the device does not read itself (AAC here) is decoded by the image's decoder, from its address.
func TestTheDecoderPlaysWhatTheDeviceDoesNotRead(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	asked := fakeDecoder(t, make([]byte, speaker.Rate*frame))
	s := NewStream(speaker.NewDriver(speaker.New()), speaker.New(), func() {}, func(string) {})
	t.Cleanup(s.Stop)
	url := aacStation(t)
	if err := s.PlayChecked(url, 5*time.Second); err != nil {
		t.Fatalf("an AAC station with a decoder: %v", err)
	}
	if len(*asked) != 1 || (*asked)[0] != url {
		t.Errorf("the decoder was asked for %v, want %s", *asked, url)
	}
}

// What the device reads itself is not handed to the decoder.
func TestTheDeviceStillReadsWhatItCan(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	asked := fakeDecoder(t, nil)
	s := NewStream(speaker.NewDriver(speaker.New()), speaker.New(), func() {}, func(string) {})
	t.Cleanup(s.Stop)
	url := station(t, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(wavHeader(speaker.Channels, speaker.Rate))
		w.Write(make([]byte, speaker.Rate*frame))
	})
	if err := s.PlayChecked(url, 5*time.Second); err != nil {
		t.Fatalf("a WAV stream: %v", err)
	}
	if len(*asked) != 0 {
		t.Errorf("the decoder was asked for %v", *asked)
	}
}

// A decoder that gives nothing could not read the stream: it is unplayable, as it was before, so a
// music library may still take it.
func TestADecoderThatGivesNothingLeavesItUnplayable(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	fakeDecoder(t, nil)
	s := NewStream(speaker.NewDriver(speaker.New()), speaker.New(), func() {}, func(string) {})
	t.Cleanup(s.Stop)
	if err := s.PlayChecked(aacStation(t), 5*time.Second); !IsUnplayable(err) {
		t.Errorf("an AAC station the decoder read nothing of: %v", err)
	}
}

// Home Assistant is asked to convert music only where there is nothing here to decode it with;
// announcements are converted either way.
func TestMusicIsConvertedOnlyWithoutADecoder(t *testing.T) {
	SetDecoder(nil, nil)
	if got := FormatsFor(false); len(got) != len(Formats) {
		t.Errorf("without a decoder: %+v", got)
	}
	fakeDecoder(t, nil)
	for _, elsewhere := range []bool{false, true} {
		got := FormatsFor(elsewhere)
		if len(got) != 1 || !got[0].Announcement {
			t.Errorf("with a decoder (elsewhere %v): %+v", elsewhere, got)
		}
	}
	SetDecoder(func(context.Context, string) (io.ReadCloser, error) { return nil, nil }, func() bool { return false })
	if got := FormatsFor(false); len(got) != len(Formats) {
		t.Errorf("with a decoder that cannot run here: %+v", got)
	}
}
