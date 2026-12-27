package native

import (
	"fmt"
	"testing"
)

func TestClientUpdatedStreamingStopRespectsTrackingLimit(t *testing.T) {
	a, _ := newTestApp(t)
	for i := range testMaxClients * 2 {
		clid := uint16(i + 2)
		a.OnPacket(fmt.Sprintf("notifyclientupdated clid=%d client_is_streaming=0", clid))
	}
	a.mu.Lock()
	n := len(a.streaming)
	a.mu.Unlock()
	if n > testMaxClients {
		t.Fatalf("streaming=%d > %d", n, testMaxClients)
	}
}
