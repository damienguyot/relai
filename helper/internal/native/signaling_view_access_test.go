package native

import (
	"testing"

	"relai/helper/internal/protocol"
)

func TestViewOfferBeforeWatchAcceptanceIsIgnored(t *testing.T) {
	a, _ := newTestApp(t)
	saved := a.media
	a.media = nil // toute transmission au moteur media paniquerait
	a.mu.Lock()
	a.streams["st-v"] = protocol.Stream{ID: "st-v", ClientID: 5, Name: "V"}
	a.viewStreamID = "st-v"
	a.viewPeer = 5
	a.watchWait["st-v"] = make(chan watchResult, 1)
	a.mu.Unlock()
	func() {
		defer func() {
			a.mu.Lock()
			a.media = saved
			a.mu.Unlock()
		}()
		a.OnPacket(`notifystreamsignaling id=st-v clid=5 json={"cmd":"offer","args":{"offer":"v=0mock"}}`)
	}()
}
