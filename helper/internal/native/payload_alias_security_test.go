package native

import (
	"strings"
	"testing"
	"unsafe"
)

// stringWithin indique si s pointe dans la memoire de outer : en Go, une
// sous-chaine conserve tout le tableau d'octets d'origine jusqu'a sa liberation.
func stringWithin(s, outer string) bool {
	if len(s) == 0 || len(outer) == 0 {
		return false
	}
	p := uintptr(unsafe.Pointer(unsafe.StringData(s)))      //nolint:gosec // test d alias memoire sur des chaines locales
	lo := uintptr(unsafe.Pointer(unsafe.StringData(outer))) //nolint:gosec // test d alias memoire sur des chaines locales
	return p >= lo && p < lo+uintptr(len(outer))
}

// Une notification TS6 de grande taille dont les champs utiles sont courts ne
// doit pas laisser les champs stockes pointer dans la charge utile complete :
// sinon 2048 clients ou 256 flux suffisent a retenir des centaines de Mio.
func TestStoredNotificationStringsDoNotRetainPayload(t *testing.T) {
	a, _ := newTestApp(t)
	pad := " pad=" + strings.Repeat("X", 1<<14)

	clientPayload := "notifycliententerview clid=2 client_nickname=Nick" + pad
	a.OnPacket(clientPayload)
	a.mu.Lock()
	nick, ok := a.clients[2]
	a.mu.Unlock()
	if !ok {
		t.Fatal("nickname non stocke")
	}
	if stringWithin(nick, clientPayload) {
		t.Fatalf("le nickname stocke pointe dans le payload de %d octets", len(clientPayload))
	}

	streamPayload := "notifystreaminfo clid=7 id=st-big name=Flux" + pad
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
		t.Fatalf("le flux stocke pointe dans le payload de %d octets", len(streamPayload))
	}
}
