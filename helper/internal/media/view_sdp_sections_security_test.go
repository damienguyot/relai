package media

import (
	"testing"

	"github.com/pion/webrtc/v4"
)

func multiTrackOffer(t *testing.T, videoTracks, audioTracks int) string {
	t.Helper()
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	pc, err := m.newViewPC()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	for range videoTracks {
		tr, err := webrtc.NewTrackLocalStaticSample(
			webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000}, "video", "s")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pc.AddTrack(tr); err != nil {
			t.Fatal(err)
		}
	}
	for range audioTracks {
		tr, err := webrtc.NewTrackLocalStaticSample(
			webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2}, "audio", "s")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pc.AddTrack(tr); err != nil {
			t.Fatal(err)
		}
	}
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(offer.SDP) > maxSignalingSDPBytes {
		t.Fatalf("offre de test trop grande: %d", len(offer.SDP))
	}
	return offer.SDP
}

func TestStartViewRejectsOfferWithMultipleMediaTracks(t *testing.T) {
	for _, tc := range []struct {
		name   string
		videos int
		audios int
	}{
		{"plusieurs videos", 4, 0},
		{"plusieurs audios", 0, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			offer := multiTrackOffer(t, tc.videos, tc.audios)
			m := New(Options{Logger: discardLogger(), NoNetwork: true})
			t.Cleanup(m.Close)
			s, err := m.startView("st", "Nom", offer)
			if err == nil {
				m.closeViewSession(s, false)
				t.Fatalf("offre avec %d pistes video et %d audio acceptee", tc.videos, tc.audios)
			}
		})
	}
}
