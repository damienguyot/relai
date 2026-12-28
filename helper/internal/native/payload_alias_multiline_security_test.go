package native

import (
	"strings"
	"testing"
)

// Un paquet TS6 peut contenir plusieurs lignes : une ligne courte personnellement
// stockee ne doit pas retenir la charge utile complete d'un paquet volumineux.
func TestStoredNotificationStringsDoNotRetainMultiLinePacket(t *testing.T) {
	a, _ := newTestApp(t)
	pad := "dummy " + strings.Repeat("X", 1<<14)

	clientPayload := "notifycliententerview clid=2 client_nickname=Nick\n" + pad
	a.OnPacket(clientPayload)
	a.mu.Lock()
	nick, ok := a.clients[2]
	a.mu.Unlock()
	if !ok {
		t.Fatal("nickname non stocke")
	}
	if stringWithin(nick, clientPayload) {
		t.Fatalf("le nickname stocke retient le paquet multi-lignes de %d octets", len(clientPayload))
	}

	streamPayload := "notifystreaminfo clid=7 id=st-big name=Flux\n" + pad
	a.OnPacket(streamPayload)
	a.mu.Lock()
	var storedName, storedID string
	for id, st := range a.streams {
		if strings.HasPrefix(id, "st-big") {
			storedName, storedID = st.Name, st.ID
		}
	}
	a.mu.Unlock()
	if storedName == "" || storedID == "" {
		t.Fatal("flux non stocke")
	}
	if stringWithin(storedName, streamPayload) || stringWithin(storedID, streamPayload) {
		t.Fatalf("le flux stocke retient le paquet multi-lignes de %d octets", len(streamPayload))
	}

	longKey := strings.Repeat("K", 3000)
	notePayload := "notifystreamstarted return_code=1 " + longKey + "=v\n" + pad
	a.mu.Lock()
	a.pending[1] = &pendingCmd{waitNote: "notifystreamstarted", ch: make(chan cmdResult, 1)}
	a.mu.Unlock()
	a.OnPacket(notePayload)
	a.mu.Lock()
	var storedKey string
	if p := a.pending[1]; p != nil && len(p.notes) > 0 {
		for k := range p.notes[0] {
			if strings.HasPrefix(k, "KKK") {
				storedKey = k
			}
		}
	}
	delete(a.pending, 1)
	a.mu.Unlock()
	if storedKey == "" {
		t.Fatal("note correlee non stockee")
	}
	if stringWithin(storedKey, notePayload) {
		t.Fatalf("la cle de note stockee retient le paquet multi-lignes de %d octets", len(notePayload))
	}
}
