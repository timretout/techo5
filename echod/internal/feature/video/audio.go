//go:build !dot

package video

import (
	"context"
	"errors"
	"io"
	"strconv"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/lib/useragent"
)

// The radio's and the music's decoder: what the speaker's own decoders do not read (AAC, an HLS
// playlist such as a BBC network's, Ogg Opus, MP4 audio), decoded by the image's ffmpeg exactly as a
// video's sound is, as its own user, fenced off the device, bounded and below the daemon (proc.go,
// fence.go, guard.go). It is offered to the media player at start (media.SetDecoder), which then has
// Home Assistant send what it plays as it is rather than through its own ffmpeg.
//
// It runs whatever the Video and live camera switches say: those are about pictures, and this is the
// radio playing.

func init() {
	media.SetDecoder(OpenAudio, audioReady)
}

// audioReady is whether the decoder can run here: the image carries it and has a user to run it as.
func audioReady() bool {
	if !Installed() {
		return false
	}
	_, err := decoderCred()
	return err == nil
}

// audioArgs decodes the sound at url, at its own pace, into the speaker's samples on fd 3. A live HLS
// playlist starts where ffmpeg starts one, a few parts from its end. Named as the device's other fetches
// are, since a station's server can answer a client it does not know with something else (#730).
func audioArgs(url string, insecure bool, proxy string) []string {
	a := []string{"-hide_banner", "-nostdin", "-loglevel", "error"}
	a = append(a, netArgs(url, caFileIf(), insecure, proxy)...)
	a = append(a, "-user_agent", useragent.String(), "-i", url,
		"-map", "0:a:0", "-vn", "-sn", "-dn",
		"-af", "aresample="+strconv.Itoa(soundRate)+":async=1",
		"-ac", strconv.Itoa(soundChannels), "-ar", strconv.Itoa(soundRate),
		"-f", "s16le", "pipe:3")
	return a
}

// OpenAudio starts decoding the sound at url for the speaker; ctx ending, or Close, ends it.
func OpenAudio(ctx context.Context, url string) (io.ReadCloser, error) {
	if !Installed() {
		return nil, errors.New("video: this image has no decoder")
	}
	release := holdAudioGuard()
	proxy, err := netGuardAnyway(ctx)
	if err != nil {
		release()
		return nil, err
	}
	d, err := start(ctx, audioArgs(url, config.Get().Diag.InsecureTLS, proxy), true, false)
	if err != nil {
		release()
		return nil, err
	}
	releaseWhenDone(d, release)
	return audioStream{d, release}, nil
}

// audioStream is a stream's sound as it is decoded.
type audioStream struct {
	d       *decoder
	release func()
}

func (a audioStream) Read(p []byte) (int, error) { return a.d.video.Read(p) }

func (a audioStream) Close() error {
	a.d.stop()
	a.release()
	return nil
}
