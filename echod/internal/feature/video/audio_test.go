//go:build !dot

package video

import (
	"slices"
	"strings"
	"testing"
)

// The radio's decoder reads the address itself, named as the device, its sound alone, as the speaker's
// samples on fd 3, and goes through the proxy when it is given one.
func TestAudioArgs(t *testing.T) {
	const url = "https://a.files.bbci.co.uk/ms6/live/x/audio/simulcast/hls/uk/pc_hd_abr_v2/aks/bbc_6music.m3u8"
	a := audioArgs(url, false, "http://video:pw@127.0.0.1:1")
	joined := strings.Join(a, " ")
	for _, want := range []string{"-i " + url, "-map 0:a:0", "-vn", "-ar 48000", "-ac 2", "-f s16le pipe:3",
		"-http_proxy http://video:pw@127.0.0.1:1", "-tls_verify 1", "-protocol_whitelist http,https,tcp,tls,hls,crypto,httpproxy"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no %q in %s", want, joined)
		}
	}
	if i := slices.Index(a, "-user_agent"); i < 0 || !strings.Contains(a[i+1], "TECHO5") {
		t.Errorf("not named as the device: %v", a)
	}
	if slices.Index(a, "-user_agent") > slices.Index(a, "-i") {
		t.Error("the user agent comes after the input it is for")
	}
}
