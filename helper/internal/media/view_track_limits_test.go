package media

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

func TestViewSessionAdmitsAtMostOneVideoAndOneAudioTrack(t *testing.T) {
	s := newTestViewSession("multi")
	if !s.admitTrack(webrtc.MimeTypeH264) {
		t.Fatal("premiere piste video refusee")
	}
	if s.admitTrack(webrtc.MimeTypeH264) || s.admitTrack(webrtc.MimeTypeVP8) {
		t.Fatal("piste video surnumeraire acceptee")
	}
	if !s.admitTrack(webrtc.MimeTypeOpus) {
		t.Fatal("premiere piste audio refusee")
	}
	if s.admitTrack(webrtc.MimeTypeOpus) {
		t.Fatal("piste audio surnumeraire acceptee")
	}
	if s.admitTrack("video/inconnu") {
		t.Fatal("type de piste inconnu accepte")
	}
}

func waitDecodeAndEOF() (*rtp.Packet, interceptor.Attributes, error) {
	time.Sleep(120 * time.Millisecond)
	return nil, nil, io.EOF
}

func TestHandleViewTrackStartsAtMostOneVideoDecoder(t *testing.T) {
	exe := testHelperExe(t)
	eventFile := filepath.Join(t.TempDir(), "decoders.txt")
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-decode")
	t.Setenv("RELAI_TEST_EVENT_FILE", eventFile)
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	s := newTestViewSession("multi")
	h264 := &fakeRTPTrack{
		codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264}},
		steps: []func() (*rtp.Packet, interceptor.Attributes, error){waitDecodeAndEOF},
	}
	vp8 := &fakeRTPTrack{
		codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8}},
		steps: []func() (*rtp.Packet, interceptor.Attributes, error){waitDecodeAndEOF},
	}
	m.handleViewTrack(s, h264)
	m.handleViewTrack(s, vp8)
	data, err := os.ReadFile(eventFile) //nolint:gosec // fichier d evenement temporaire du harnais de test
	if err != nil {
		t.Fatalf("events decodeurs: %v", err)
	}
	if got := strings.Count(string(data), "decode "); got != 1 {
		t.Fatalf("decodeurs video demarres = %d, attendu 1 (%q)", got, string(data))
	}
}
