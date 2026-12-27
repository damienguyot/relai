package native

import (
	"testing"

	"relai/helper/internal/protocol"
)

func TestOnStreamSignalingIgnoresUnacceptedPublishSender(t *testing.T) {
	a, _ := newTestApp(t)
	a.mu.Lock()
	a.pubStreamID = "st-pub"
	a.mu.Unlock()

	if a.isAcceptedPublishViewerLocked(9) {
		t.Fatal("client inconnu accepte comme spectateur")
	}

	a.mu.Lock()
	a.pubPeers["c7"] = 7
	a.joinLook["r9"] = joinReq{streamID: "st-pub", viewer: protocol.Viewer{ClientID: 9}, slotReserved: true}
	a.joinLook["r10"] = joinReq{streamID: "st-pub", viewer: protocol.Viewer{ClientID: 10}}
	a.mu.Unlock()
	if !a.isAcceptedPublishViewerLocked(7) {
		t.Fatal("spectateur connecte refuse")
	}
	if !a.isAcceptedPublishViewerLocked(9) {
		t.Fatal("spectateur en cours d'acceptation refuse")
	}
	if a.isAcceptedPublishViewerLocked(10) {
		t.Fatal("demande en attente acceptee comme spectateur")
	}
	if a.isAcceptedPublishViewerLocked(0) {
		t.Fatal("clid nul accepte")
	}

	// La signalisation d'un client non accepte ne doit pas atteindre le moteur
	// media (ici nil : l'appel ne doit pas paniquer ni etre transmis).
	saved := a.media
	a.media = nil
	a.mu.Lock()
	a.pubStreamID = "st-pub"
	a.pubPeers = map[string]uint16{}
	a.joinLook = map[string]joinReq{}
	a.mu.Unlock()
	func() {
		defer func() {
			a.mu.Lock()
			a.media = saved
			a.mu.Unlock()
		}()
		a.OnPacket(`notifystreamsignaling id=st-pub clid=9 json={"cmd":"iceCandidate","args":{"sdp":"candidate:1","mid":"0","mLine":0}}`)
	}()
}
