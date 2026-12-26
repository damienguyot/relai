//go:build !race

package main

import (
	"encoding/json"
	"testing"

	"relai/helper/internal/config"
	"relai/helper/internal/native"
)

func TestPerfBudgetQtStateAllocs(t *testing.T) {
	st := benchmarkQtState()
	allocs := testing.AllocsPerRun(100, func() {
		b, err := json.Marshal(st)
		if err != nil {
			t.Fatal(err)
		}
		benchSinkJSON = b
	})
	if allocs > 4 {
		t.Fatalf("allocations etat Qt = %.1f, budget 4", allocs)
	}
}

func TestPerfBudgetBatchedClientEnterAllocs(t *testing.T) {
	payload := benchClientEnterPayload(50)
	a := native.New(native.Options{})
	defer a.Close()
	ui := &benchStateNotifier{app: a, prefs: config.Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 75}}
	a.AttachUI(ui)
	allocs := testing.AllocsPerRun(20, func() { a.OnPacket(payload) })
	if allocs > 6 {
		t.Fatalf("allocations paquet 50 entrees (une notification) = %.1f, budget 6", allocs)
	}
}

func TestPerfBudgetStartupRouterAllocs(t *testing.T) {
	dir := t.TempDir()
	if err := config.Save(dir, config.Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 75}); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(20, func() {
		if newHostRouter(dir) == nil {
			t.Fatal("routeur nil")
		}
	})
	if allocs > 16 {
		t.Fatalf("allocations demarrage routeur = %.1f, budget 16 (mesure 13)", allocs)
	}
}
