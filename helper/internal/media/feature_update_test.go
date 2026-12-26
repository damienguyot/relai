package media

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"relai/helper/internal/protocol"
)

func TestUpdatePublishClampsFPSForH264(t *testing.T) {
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	ctx, cancel := context.WithCancel(context.Background())
	p := &pubSession{ctx: ctx, cancel: cancel, logger: discardLogger(), peers: map[string]*pubPeer{}, pending: map[string]*pubPeer{}}
	m.mu.Lock()
	m.pubActive = true
	m.pub = p
	m.pubOpts = PublishOptions{
		Name: "H264", Source: CaptureSource{Kind: "test"}, Bitrate: 800000,
		FPS: MaxFPSH264, Resolution: "360p", VideoCodec: "h264", Accessibility: 1,
	}
	m.mu.Unlock()
	if err := m.UpdatePublish(PublishUpdate{Name: "H264", Accessibility: 1, FPS: 120}); err != nil {
		t.Fatalf("UpdatePublish H264 120: %v", err)
	}
	if got := m.Snapshot().PublishFPS; got != MaxFPSH264 {
		t.Fatalf("UpdatePublish H264 120 -> %d FPS, attendu %d", got, MaxFPSH264)
	}
}

func TestUpdatePublishRequiresActiveStream(t *testing.T) {
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	if err := m.UpdatePublish(PublishUpdate{Name: "x"}); err == nil {
		t.Fatal("UpdatePublish sans partage doit echouer")
	}
}

func TestUpdatePublishAppliesMetadataAndRestartsVideo(t *testing.T) {
	ff := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ivf")
	m := New(Options{
		Logger:    discardLogger(),
		NoNetwork: true,
		Host: &testHost{publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "mon stream"}}, nil
		}},
	})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, ff)
	m.StartPublish(PublishOptions{
		Name: "mon stream", Source: CaptureSource{Kind: "test"}, Bitrate: 800000,
		FPS: 30, Resolution: "360p", VideoCodec: "vp8", Accessibility: 1, ViewerLimit: 2,
	})
	deadline := time.Now().Add(8 * time.Second)
	for {
		if s := m.Snapshot(); s.PublishActive {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("publication non activee: %+v", m.Snapshot())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := m.UpdatePublish(PublishUpdate{
		Name: "autre nom", Accessibility: 2, ViewerLimit: 5,
		Bitrate: 1200000, FPS: 15, Resolution: "480p",
	}); err != nil {
		t.Fatalf("UpdatePublish: %v", err)
	}
	s := m.Snapshot()
	if !s.PublishActive || s.PublishName != "autre nom" || s.PublishAccessibility != 2 ||
		s.PublishViewerLimit != 5 || s.PublishBitrate != 1200000 || s.PublishFPS != 15 ||
		s.PublishResolution != "480p" {
		t.Fatalf("snapshot apres mise a jour = %+v", s)
	}
	// Des valeurs invalides/absentes ramenent nom/acces/limite a leur domaine
	// valide ; debit, FPS et resolution absents conservent les valeurs courantes.
	if err := m.UpdatePublish(PublishUpdate{Name: "  ", Accessibility: 0, ViewerLimit: 0, Bitrate: 0, FPS: 121, Resolution: ""}); err != nil {
		t.Fatalf("UpdatePublish partiel: %v", err)
	}
	s = m.Snapshot()
	if s.PublishName != DefaultStreamName || s.PublishAccessibility != 1 || s.PublishViewerLimit != 0 ||
		s.PublishBitrate != 1200000 || s.PublishFPS != 15 || s.PublishResolution != "480p" {
		t.Fatalf("snapshot apres mise a jour partielle = %+v", s)
	}
	// Un arret libere l'etat de publication.
	m.StopPublish()
	if s := m.Snapshot(); s.PublishActive || s.PublishName != "" {
		t.Fatalf("snapshot apres arret = %+v", s)
	}
	// Le message d'erreur de demarrage sans ffmpeg n'affecte pas UpdatePublish.
	m2 := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m2.Close)
	m2.ffOnce.Do(func() {})
	m2.ffmpeg = filepath.Join(t.TempDir(), "absent-ffmpeg.exe")
	m2.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	time.Sleep(50 * time.Millisecond)
	if err := m2.UpdatePublish(PublishUpdate{Name: "x"}); err == nil {
		t.Fatal("UpdatePublish doit echouer apres echec de demarrage")
	}
}
