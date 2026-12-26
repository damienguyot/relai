package native

import (
	"io"
	"log/slog"
	"testing"

	"relai/helper/internal/config"
)

func TestAppConfigureAppliesNormalizedVolume(t *testing.T) {
	a := New(Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Send: func(string) int { return 0 }, Preferences: config.Default()})
	defer a.Close()
	a.Configure(config.Config{Volume: 130})
	if got := a.media.AudioVolume(); got != 100 {
		t.Fatalf("volume borne = %d, attendu 100", got)
	}
	a.Configure(config.Config{Volume: 35})
	if got := a.media.AudioVolume(); got != 35 {
		t.Fatalf("volume applique = %d, attendu 35", got)
	}
	a.mu.Lock()
	prefs := a.prefs
	a.mu.Unlock()
	if prefs.Volume != 35 {
		t.Fatalf("preferences memoire = %+v", prefs)
	}
}
