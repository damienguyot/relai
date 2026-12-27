package native

import (
	"strings"
	"testing"
	"time"

	"relai/helper/internal/config"
	"relai/helper/internal/protocol"
)

func newWatchResponseApp(t *testing.T, response string) *App {
	t.Helper()
	var app *App
	app = New(Options{
		Logger:      testNativeLogger(),
		Preferences: config.Default(),
		Send: func(line string) int {
			rc := rcOf(t, line)
			app.OnPacket("error id=0 msg=ok return_code=" + rc)
			if response != "" && strings.HasPrefix(line, "joinstreamrequest ") && !strings.Contains(line, "is_remove=1") {
				go app.OnPacket(response)
			}
			return 0
		},
	})
	t.Cleanup(app.Close)
	app.OnConnected(1)
	return app
}

func TestRefusedOrTimedOutWatchClearsNativeViewState(t *testing.T) {
	oldTimeout := watchResponseTimeout
	watchResponseTimeout = 25 * time.Millisecond
	t.Cleanup(func() { watchResponseTimeout = oldTimeout })

	cases := []struct {
		name     string
		response string
	}{
		{"refus", "notifyrespondjoinstreamrequest id=st-r clid=5 decision=0 msg="},
		{"timeout", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := newWatchResponseApp(t, tc.response)
			app.mu.Lock()
			app.streams["st-r"] = protocol.Stream{ID: "st-r", ClientID: 5, Name: "R"}
			app.mu.Unlock()
			_, err := app.callWatch(protocol.WatchPayload{ID: "st-r"})
			if err == nil {
				t.Fatal("callWatch doit echouer")
			}
			if tc.name == "refus" && !strings.Contains(err.Error(), "refuse") {
				t.Fatalf("erreur refus inattendue: %v", err)
			}
			app.mu.Lock()
			id, peer, name := app.viewStreamID, app.viewPeer, app.viewName
			app.mu.Unlock()
			if id != "" || peer != 0 || name != "" {
				t.Fatalf("etat de visionnage residuel: id=%q peer=%d name=%q", id, peer, name)
			}
		})
	}
}
