//go:build !race

package main

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"relai/helper/internal/config"
	"relai/helper/internal/perftest"
)

var errStartupRouter = errors.New("routeur ou preferences non initialises")

func TestPerfTailQtBridge(t *testing.T) {
	snap := benchmarkQtSnapshot()
	prefs := config.Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 75}
	s, err := perftest.MeasureBatched(300, 50, func() error {
		data, err := json.Marshal(stateFromSnapshot(snap, prefs))
		if err != nil {
			return err
		}
		benchSinkJSON = data
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(s.Line("qt_bridge_state_build_json"))
	if s.P99 > 500*time.Microsecond {
		t.Fatalf("P99 etat Qt = %v, porte <= 500us", s.P99)
	}
}

func TestPerfTailStartup(t *testing.T) {
	dir := t.TempDir()
	if err := config.Save(dir, config.Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 75}); err != nil {
		t.Fatal(err)
	}
	s, err := perftest.Measure(200, func() error {
		r := newHostRouter(dir)
		if r == nil || !r.prefs.ShareAudio {
			return errStartupRouter
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(s.Line("startup_router_init_config_load"))
	if s.P99 > 100*time.Millisecond {
		t.Fatalf("P99 demarrage routeur = %v, porte <= 100ms", s.P99)
	}
}
