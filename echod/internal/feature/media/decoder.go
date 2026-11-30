package media

import (
	"context"
	"errors"
	"io"
	"sync"

	esphome "github.com/ygelfand/go-esphome-device"
)

// What the device's own decoders do not read (WAV, MP3 and FLAC are read here) the image's ffmpeg can:
// AAC, an HLS playlist, Ogg Opus, MP4 audio. feature/video runs it, fenced off the device as it runs it
// for a video, and offers it here (SetDecoder); a build or an image without it (the Dot) has none, and
// such a stream is unplayable as it always was.
//
// Where there is one, Home Assistant is no longer asked to convert what it plays here (FormatsFor): its
// ESPHome integration then sends the address itself, rather than its ffmpeg proxy's, so the device sees
// which station it is (a BBC network's stream names it) and fetches the station from where it is.

// decoderFunc decodes the stream at url into the speaker's samples (48 kHz, stereo, 16-bit, no header),
// fetching it itself: an HLS playlist is many fetches, not one body.
type decoderFunc func(ctx context.Context, url string) (io.ReadCloser, error)

var decoder struct {
	sync.Mutex
	open  decoderFunc
	ready func() bool
}

// SetDecoder offers a decoder for what the device does not read itself; ready says whether it can run
// on this image now.
func SetDecoder(open func(ctx context.Context, url string) (io.ReadCloser, error), ready func() bool) {
	decoder.Lock()
	defer decoder.Unlock()
	decoder.open, decoder.ready = open, ready
}

// externalDecoder is the decoder, nil where there is none.
func externalDecoder() decoderFunc {
	decoder.Lock()
	defer decoder.Unlock()
	if decoder.open == nil || decoder.ready == nil || !decoder.ready() {
		return nil
	}
	return decoder.open
}

// decodesAnything is whether Home Assistant may send what it plays as it is.
func decodesAnything() bool { return externalDecoder() != nil }

// announcementsOnly is formats without the one for music: Home Assistant's ESPHome integration converts
// only to a format of its purpose, so music arrives as Home Assistant has it and announcements as before.
func announcementsOnly(formats []esphome.MediaFormat) []esphome.MediaFormat {
	var out []esphome.MediaFormat
	for _, f := range formats {
		if f.Announcement {
			out = append(out, f)
		}
	}
	return out
}

// decoded is a stream read by the external decoder. A decoder that ends having given nothing could not
// read it: that is the stream being unplayable (format), as it was before there was one, so a music
// library may still take it.
type decoded struct {
	io.ReadCloser
	format string
	got    bool
}

func (d *decoded) Read(p []byte) (int, error) {
	n, err := d.ReadCloser.Read(p)
	if n > 0 {
		d.got = true
	}
	if errors.Is(err, io.EOF) && !d.got {
		return n, unplayable{d.format}
	}
	return n, err
}
