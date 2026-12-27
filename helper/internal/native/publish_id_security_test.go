package native

import (
	"strings"
	"testing"

	"relai/helper/internal/config"
	"relai/helper/internal/protocol"
)

func TestPublishStartRejectsOversizedStreamID(t *testing.T) {
	var app *App
	app = New(Options{
		Logger:      testNativeLogger(),
		Preferences: config.Default(),
		Send: func(line string) int {
			rc := rcOf(t, line)
			app.OnPacket("notifystreamstarted id=" + strings.Repeat("I", 4096) +
				" clid=1 name=demo type=2 return_code=" + rc +
				"\nerror id=0 msg=ok return_code=" + rc)
			return 0
		},
	})
	t.Cleanup(app.Close)
	app.OnConnected(1)

	pd, err := app.callPublishStart(protocol.PublishPayload{Name: "demo"})
	if err == nil {
		t.Fatalf("identifiant de flux de %d octets accepte", len(pd.Stream.ID))
	}
	app.mu.Lock()
	pub := app.pubStreamID
	app.mu.Unlock()
	if pub != "" {
		t.Fatalf("pubStreamID residuel de %d octets", len(pub))
	}
}
