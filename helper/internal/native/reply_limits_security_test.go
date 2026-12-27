package native

import (
	"strings"
	"testing"
	"time"

	"relai/helper/internal/config"
	"relai/helper/internal/protocol"
)

func TestWatchResponseRejectsOversizedOffer(t *testing.T) {
	response := "notifyrespondjoinstreamrequest id=st-big clid=5 decision=1 offer=" +
		strings.Repeat("A", 32<<10) + " msg=ok"
	app := newWatchResponseApp(t, response)
	app.mu.Lock()
	app.streams["st-big"] = protocol.Stream{ID: "st-big", ClientID: 5, Name: "Big"}
	app.mu.Unlock()

	data, err := app.callWatch(protocol.WatchPayload{ID: "st-big"})
	if err == nil {
		t.Fatalf("offre initiale de %d octets acceptee", len(data.Offer))
	}
	app.mu.Lock()
	id, peer := app.viewStreamID, app.viewPeer
	app.mu.Unlock()
	if id != "" || peer != 0 {
		t.Fatalf("etat de visionnage residuel: id=%q peer=%d", id, peer)
	}
}

func TestWatchRefusalMessageIsTruncated(t *testing.T) {
	response := "notifyrespondjoinstreamrequest id=st-msg clid=5 decision=0 msg=" +
		strings.Repeat("M", 8<<10)
	app := newWatchResponseApp(t, response)
	app.mu.Lock()
	app.streams["st-msg"] = protocol.Stream{ID: "st-msg", ClientID: 5, Name: "Msg"}
	app.mu.Unlock()

	_, err := app.callWatch(protocol.WatchPayload{ID: "st-msg"})
	if err == nil {
		t.Fatal("refus attendu")
	}
	if len(err.Error()) > 1500 {
		t.Fatalf("message de refus non borne: %d octets", len(err.Error()))
	}
}

func TestServerErrorLineIsTruncated(t *testing.T) {
	var app *App
	app = New(Options{
		Logger:      testNativeLogger(),
		Preferences: config.Default(),
		Send: func(line string) int {
			rc := rcOf(t, line)
			app.OnPacket("error id=1 msg=" + strings.Repeat("E", 8<<10) + " return_code=" + rc)
			return 0
		},
	})
	t.Cleanup(app.Close)
	app.OnConnected(1)

	_, err := app.sendCmd("cmd", "", time.Second)
	if err == nil {
		t.Fatal("erreur serveur attendue")
	}
	if len(err.Error()) > 1500 {
		t.Fatalf("message d'erreur serveur non borne: %d octets", len(err.Error()))
	}
}
