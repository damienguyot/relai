package native

import (
	"fmt"
	"strings"
	"testing"
)

type batchCountNotifier struct {
	notify int
	frames int
}

func (n *batchCountNotifier) Notify()      { n.notify++ }
func (n *batchCountNotifier) NotifyFrame() { n.frames++ }

func clientEnterBatch(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		if i > 1 {
			b.WriteByte('|')
		}
		fmt.Fprintf(&b, "clid=%d client_nickname=user%d", i, i)
		if i == 1 {
			b.WriteString(" client_is_streaming=0")
		}
	}
	return "notifycliententerview " + b.String()
}

func TestOnPacketCoalescesNotifications(t *testing.T) {
	a := New(Options{})
	defer a.Close()
	ui := &batchCountNotifier{}
	a.AttachUI(ui)

	a.OnPacket(clientEnterBatch(50))
	if ui.notify != 1 {
		t.Fatalf("notifications pour 50 entrees = %d, attendu 1", ui.notify)
	}
	a.mu.Lock()
	gotClients := len(a.clients)
	a.mu.Unlock()
	if gotClients != 50 {
		t.Fatalf("clients = %d, attendu 50", gotClients)
	}

	// Deux paquets distincts : une notification chacun.
	a.OnPacket(clientEnterBatch(2))
	if ui.notify != 2 {
		t.Fatalf("notifications apres 2e paquet = %d, attendu 2", ui.notify)
	}
	// Hors paquet, la notification reste immediate.
	a.notifyUI()
	if ui.notify != 3 {
		t.Fatalf("notification hors paquet = %d, attendu 3", ui.notify)
	}
	// Un paquet sans changement visible ne notifie pas.
	a.OnPacket("notifyclientupdated clid=25 client_nickname=alpha\n" +
		"notifyclientupdated clid=26 client_nickname=bravo")
	if ui.notify != 3 {
		t.Fatalf("paquet sans changement a notifie: %d", ui.notify)
	}
	// Les notifications de trames ne sont pas coalescees.
	a.onFrame()
	if ui.frames != 1 {
		t.Fatalf("frames = %d, attendu 1", ui.frames)
	}
}

func TestOnPacketBatchWithAggregateNotifier(t *testing.T) {
	a := New(Options{})
	defer a.Close()
	ui := &batchAggregateNotifier{}
	a.AttachUI(ui)
	a.OnPacket("notifystreamstarted id=st-1 clid=5 name=Live type=2 accessibility=1 mode=1 bitrate=500000 audio=0|" +
		"id=st-2 clid=6 name=Autre type=2 accessibility=1 mode=1 bitrate=500000 audio=0")
	if ui.notify != 1 {
		t.Fatalf("notifications paquet multi-flux = %d, attendu 1", ui.notify)
	}
	a.mu.Lock()
	streams := len(a.streams)
	a.mu.Unlock()
	if streams != 2 {
		t.Fatalf("flux = %d, attendu 2", streams)
	}
}

// batchAggregateNotifier verifie qu'aucune notification n'est perdue quand
// plusieurs handlers modifient l'etat dans le meme paquet.
type batchAggregateNotifier struct{ notify int }

func (n *batchAggregateNotifier) Notify()      { n.notify++ }
func (n *batchAggregateNotifier) NotifyFrame() {}
