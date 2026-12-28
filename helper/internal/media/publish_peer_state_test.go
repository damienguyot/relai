package media

import (
	"testing"

	"github.com/pion/webrtc/v4"
)

func TestPublishPeerConnectionRefreshesOnConnected(t *testing.T) {
	changes := 0
	m := New(Options{Logger: discardLogger(), NoNetwork: true, OnChange: func() { changes++ }})
	t.Cleanup(m.Close)
	m.onPublishPeerConnectionState("r1", webrtc.PeerConnectionStateConnecting)
	if changes != 0 {
		t.Fatalf("OnChange appele avant connexion : %d", changes)
	}
	m.onPublishPeerConnectionState("r1", webrtc.PeerConnectionStateConnected)
	if changes != 1 {
		t.Fatalf("OnChange attendu une fois sur connexion WebRTC : %d", changes)
	}
}
