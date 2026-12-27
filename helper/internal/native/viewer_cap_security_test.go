package native

import (
	"fmt"
	"testing"

	"relai/helper/internal/media"
	"relai/helper/internal/protocol"
)

const testMaxPublishViewers = 1024

func TestAcceptedPublishViewersAreCapped(t *testing.T) {
	t.Run("callAccept", func(t *testing.T) {
		a, _ := newTestApp(t)
		a.mu.Lock()
		a.pubStreamID = "st-cap"
		a.mu.Unlock()
		accepted := 0
		for i := range testMaxPublishViewers + 100 {
			reqID := fmt.Sprintf("r%d", i)
			clid := uint16(i + 2)
			a.mu.Lock()
			a.joinLook[reqID] = joinReq{streamID: "st-cap", viewer: protocol.Viewer{ClientID: clid}, slotReserved: true}
			a.mu.Unlock()
			if _, err := a.callAccept(protocol.AcceptPayload{RequestID: reqID}); err == nil {
				accepted++
			}
		}
		a.mu.Lock()
		peers, look := len(a.pubPeers), len(a.joinLook)
		a.mu.Unlock()
		if peers > testMaxPublishViewers || accepted > testMaxPublishViewers {
			t.Fatalf("spectateurs acceptes non bornes: peers=%d accepted=%d", peers, accepted)
		}
		if look != 0 {
			t.Fatalf("reservations residuelles: %d", look)
		}
	})

	t.Run("onJoinRequest", func(t *testing.T) {
		a, _ := newTestApp(t)
		oldMedia := a.media
		t.Cleanup(oldMedia.Close)
		a.media = media.New(media.Options{Host: acceptRetentionHost{}, Logger: testNativeLogger(), NoNetwork: true})
		a.mu.Lock()
		a.pubStreamID = "st-1"
		a.pubAccess = 1
		a.pubViewerLimit = 0
		for i := range testMaxPublishViewers {
			clid := uint16(i + 2)
			a.pubPeers[fmt.Sprintf("c%d", clid)] = clid
		}
		a.mu.Unlock()
		a.OnPacket("notifyjoinstreamrequest id=st-1 clid=60000 msg=hi is_remove=0")
		a.mu.Lock()
		reqs, look := len(a.joinReqs), len(a.joinLook)
		a.mu.Unlock()
		if reqs != 0 || look != 0 {
			t.Fatalf("demande ajoutee au-dela du plafond: reqs=%d look=%d", reqs, look)
		}
	})

	t.Run("onAccept", func(t *testing.T) {
		a, _ := newTestApp(t)
		oldMedia := a.media
		t.Cleanup(oldMedia.Close)
		a.media = media.New(media.Options{Host: acceptRetentionHost{}, Logger: testNativeLogger(), NoNetwork: true})
		a.mu.Lock()
		a.pubStreamID = "st-1"
		for i := range testMaxPublishViewers {
			clid := uint16(i + 2)
			a.pubPeers[fmt.Sprintf("c%d", clid)] = clid
		}
		jr := joinReq{streamID: "st-1", viewer: protocol.Viewer{ClientID: 60000}}
		a.joinReqs["r1"] = jr
		a.joinOrder = []string{"r1"}
		a.joinLook["r1"] = jr
		a.mu.Unlock()
		a.OnAccept("r1")
		a.mu.Lock()
		reqs, look, order := len(a.joinReqs), len(a.joinLook), len(a.joinOrder)
		a.mu.Unlock()
		if reqs != 0 || look != 0 || order != 0 {
			t.Fatalf("acceptation au-dela du plafond conservee: reqs=%d look=%d order=%d", reqs, look, order)
		}
	})
}
