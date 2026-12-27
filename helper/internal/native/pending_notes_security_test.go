package native

import "testing"

func TestPendingCommandNotificationsAreBounded(t *testing.T) {
	a, _ := newTestApp(t)
	ch := make(chan cmdResult, 1)
	a.mu.Lock()
	a.pending[7] = &pendingCmd{waitNote: "notifystreamstarted", ch: ch}
	a.mu.Unlock()

	for range 5000 {
		a.OnPacket("notifystreamstarted id=st-1 clid=1 return_code=7")
	}
	a.mu.Lock()
	notes := len(a.pending[7].notes)
	a.mu.Unlock()
	if notes > 8 {
		t.Fatalf("notes accumulees=%d > 8", notes)
	}
	a.OnPacket("error id=0 msg=ok return_code=7")
	select {
	case res := <-ch:
		if res.err != nil || len(res.notes) == 0 {
			t.Fatalf("commande non resolue: %+v", res)
		}
	default:
		t.Fatal("commande en attente non resolue apres la ligne error")
	}
}
