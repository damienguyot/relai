package desktop

import (
	"strings"
	"testing"

	"relai/helper/internal/media"
)

func TestCover2MonitorSourcesEdgeCases(t *testing.T) {
	t.Run("skips non positive dimensions and numbers unnamed screens", func(t *testing.T) {
		entries := []monitorEntry{
			{num: 0, left: 0, top: 0, width: 0, height: 1080},
			{num: 0, left: 10, top: 20, width: 1280, height: 720},
			{num: 3, left: 0, top: 0, width: -1, height: 1080},
			{num: 1, primary: true, left: 0, top: 0, width: 1920, height: 1080},
		}
		got := monitorSourcesFromEntries(entries)
		if len(got) != 2 {
			t.Fatalf("moniteurs = %+v", got)
		}
		if got[0].Label != "Ecran 1 (principal) - 1920x1080" {
			t.Fatalf("label[0] = %q", got[0].Label)
		}
		// L'index de boucle inclut les entrees ignorees (0 et 3).
		if got[1].Label != "Ecran 4 - 1280x720" {
			t.Fatalf("label[1] = %q", got[1].Label)
		}
		if s := got[1].Source; s.Kind != "monitor" || s.Left != 10 || s.Top != 20 || s.Width != 1280 || s.Height != 720 {
			t.Fatalf("source = %+v", s)
		}
	})

	t.Run("sorts primary then number then left then top", func(t *testing.T) {
		entries := []monitorEntry{
			{num: 4, left: 0, top: 0, width: 100, height: 100},
			{num: 0, left: -10, top: 5, width: 100, height: 100},
			{num: 2, left: 50, top: 10, width: 100, height: 100},
			{num: 2, left: 10, top: 30, width: 100, height: 100},
			{num: 2, left: 10, top: 20, width: 100, height: 100},
			{num: 9, primary: true, left: 0, top: 0, width: 100, height: 100},
			{num: 1, primary: true, left: 0, top: 0, width: 100, height: 100},
		}
		got := monitorSourcesFromEntries(entries)
		want := []string{
			"Ecran 1 (principal) - 100x100",
			"Ecran 9 (principal) - 100x100",
			"Ecran 2 - 100x100",
			"Ecran 2 - 100x100",
			"Ecran 2 - 100x100",
			"Ecran 4 - 100x100",
			"Ecran 7 - 100x100",
		}
		if len(got) != len(want) {
			t.Fatalf("moniteurs = %d, attendu %d", len(got), len(want))
		}
		for i := range want {
			if got[i].Label != want[i] {
				t.Errorf("label[%d] = %q, attendu %q", i, got[i].Label, want[i])
			}
		}
		// Les deux ecrans num 2 sont tries par left puis top.
		if got[2].Source.Left != 10 || got[2].Source.Top != 20 {
			t.Fatalf("tri left/top inattendu: %+v", got[2].Source)
		}
		if got[3].Source.Left != 10 || got[3].Source.Top != 30 {
			t.Fatalf("tri top inattendu: %+v", got[3].Source)
		}
		if got[4].Source.Left != 50 {
			t.Fatalf("tri left inattendu: %+v", got[4].Source)
		}
	})

	t.Run("empty input", func(t *testing.T) {
		if got := monitorSourcesFromEntries(nil); len(got) != 0 {
			t.Fatalf("moniteurs = %+v", got)
		}
	})
}

func TestCover2DisplayNumberCaseInsensitive(t *testing.T) {
	cases := map[string]int{
		`\\.\display7`:   7,
		`\\?\DISPLAY2`:   2,
		`DISPLAY12`:      12,
		`DISPLAY 3`:      3,
		`DISPLAYx`:       0,
		`\\.\DISPLAY-1`:  -1,
		`\\.\DISPLAY 12`: 12,
	}
	for in, want := range cases {
		if got := displayNumber(in); got != want {
			t.Errorf("displayNumber(%q) = %d, attendu %d", in, got, want)
		}
	}
}

func TestCover2MonitorSourcesWrapper(t *testing.T) {
	// Enumeration reelle en lecture seule : on verifie seulement les invariants.
	got := MonitorSources()
	list := listMonitorSources()
	if len(got) != len(list) {
		t.Fatalf("MonitorSources=%d listMonitorSources=%d", len(got), len(list))
	}
	for i, m := range got {
		if m.Label == "" || m.Source.Kind != "monitor" {
			t.Fatalf("moniteur %d invalide: %+v", i, m)
		}
		if m.Source.Width <= 0 || m.Source.Height <= 0 {
			t.Fatalf("moniteur %d dimensions invalides: %+v", i, m.Source)
		}
	}
}

func TestCover2WindowTitlesSmoke(t *testing.T) {
	titles := WindowTitles()
	if len(titles) > 80 {
		t.Fatalf("trop de titres: %d", len(titles))
	}
	forbidden := map[string]bool{
		"": true, "Program Manager": true, "Relai": true, "relai": true,
		"RelaiRegieWindow": true, "relaiRegieWindow": true,
	}
	for _, title := range titles {
		if forbidden[title] || strings.TrimSpace(title) == "" {
			t.Fatalf("titre interdit expose: %q", title)
		}
	}
}

func TestCover2CaptureEnrichment(t *testing.T) {
	entries := []monitorEntry{
		{hmon: 11, num: 1, primary: true, left: 0, top: 0, width: 1920, height: 1080},
		{hmon: 22, num: 2, left: 1920, top: 0, width: 1280, height: 1024},
	}
	list := monitorSourcesFromEntries(entries)
	if len(list) != 2 || list[0].Source.HMonitor != 11 || list[1].Source.HMonitor != 22 {
		t.Fatalf("HMonitor non propage: %+v", list)
	}
	if got := findMonitorHandle(list, 1920, 0, 1280, 1024); got != 22 {
		t.Fatalf("findMonitorHandle = %d, attendu 22", got)
	}
	if got := findMonitorHandle(list, 0, 0, 800, 600); got != 0 {
		t.Fatalf("findMonitorHandle multi-ecran sans correspondance = %d", got)
	}
	if got := findMonitorHandle(list[:1], 0, 0, 800, 600); got != 11 {
		t.Fatalf("findMonitorHandle mono-ecran = %d, attendu 11", got)
	}
	if got := EnrichCaptureSource(media.CaptureSource{Kind: "window", Title: "Fenetre introuvable relai test"}); got.HWND != 0 {
		t.Fatalf("fenetre introuvable enrichie = %d", got.HWND)
	}
	preserved := EnrichCaptureSource(media.CaptureSource{Kind: "monitor", HMonitor: 123, HWND: 456})
	if preserved.HMonitor != 123 || preserved.HWND != 456 {
		t.Fatalf("handles existants perdus: %+v", preserved)
	}
	actual := MonitorSources()
	if len(actual) == 1 {
		enriched := EnrichCaptureSource(media.CaptureSource{Kind: "screen"})
		if enriched.HMonitor != actual[0].Source.HMonitor || enriched.HMonitor == 0 {
			t.Fatalf("screen mono-ecran non enrichi: %+v (moniteur %+v)", enriched, actual[0].Source)
		}
	}
	if len(actual) > 0 {
		first := actual[0].Source
		enriched := EnrichCaptureSource(media.CaptureSource{Kind: "monitor", Left: first.Left, Top: first.Top,
			Width: first.Width, Height: first.Height})
		if enriched.HMonitor != first.HMonitor || enriched.HMonitor == 0 {
			t.Fatalf("moniteur non enrichi: %+v (attendu %+v)", enriched, first)
		}
	}
}

func TestCover2RestoreDpiContextRunsClosure(t *testing.T) {
	ran := false
	restoreDpiContext(func() { ran = true })
	if !ran {
		t.Fatal("restoreDpiContext doit executer la fonction fournie")
	}
}
