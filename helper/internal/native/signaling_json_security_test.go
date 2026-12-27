package native

import (
	"strings"
	"testing"
)

func TestOnStreamSignalingRejectsOversizedJSON(t *testing.T) {
	a, _ := newTestApp(t)
	saved := a.media
	a.media = nil // toute transmission au moteur media paniquerait
	a.mu.Lock()
	a.pubStreamID = "st-pub"
	a.pubPeers["c9"] = 9
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.media = saved
		a.mu.Unlock()
	}()
	// 128 Kio depasse la borne attendue de 64 Kio pour la signalisation JSON.
	payload := `{"cmd":"answer","args":{"answer":"` + strings.Repeat("A", 128<<10) + `"}}`
	a.OnPacket("notifystreamsignaling id=st-pub clid=9 json=" + payload)
}
