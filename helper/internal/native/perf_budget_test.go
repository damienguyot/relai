//go:build !race

package native

import "testing"

// Budgets deterministes d'allocations pour le traitement des paquets de
// notification (chemin chaud protocole). Garde-fous CI, independants du CPU.
func TestPerfBudgetWireAllocs(t *testing.T) {
	cases := []struct {
		name  string
		fn    func()
		limit float64
	}{
		{
			name:  "splitLines",
			fn:    func() { benchSinkLines = splitLines(benchPacket) },
			limit: 1,
		},
		{
			name:  "parseLine client",
			fn:    func() { benchSinkName, benchSinkParams = parseLine(benchClientLine) },
			limit: 6,
		},
		{
			name:  "parseLine stream",
			fn:    func() { benchSinkName, benchSinkParams = parseLine(benchStreamStartedLine) },
			limit: 6,
		},
		{
			name: "buildCommand",
			fn: func() {
				benchSinkStr = buildCommand("streamsignaling",
					[2]string{"id", "11111111-1111-4111-8111-111111111111"},
					[2]string{"clid", "25"},
					[2]string{"json", `{"cmd":"iceCandidate","args":{"candidate":"candidate:1 1 UDP 2122252543 192.0.2.20 51234 typ host","sdpMid":"0","sdpMLineIndex":0}}`},
				)
			},
			limit: 4,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(100, tc.fn)
			if allocs > tc.limit {
				t.Fatalf("allocations = %.1f, budget %.0f", allocs, tc.limit)
			}
		})
	}
}

// Le traitement d'un paquet complet reutilise son espace de travail : aucune
// allocation en regime stable pour des paquets non echappes, y compris groupes.
func TestPerfBudgetOnPacketZeroAlloc(t *testing.T) {
	a := New(Options{})
	defer a.Close()
	for _, tc := range []struct {
		name    string
		payload string
	}{
		{"trois lignes", benchNoopPacket},
		{"enregistrements groupes", benchNoopBatchedPacket},
	} {
		t.Run(tc.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(100, func() { a.OnPacket(tc.payload) })
			if allocs != 0 {
				t.Fatalf("allocations/paquet = %.1f, budget 0", allocs)
			}
		})
	}
}
