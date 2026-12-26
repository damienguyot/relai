package desktop

import (
	"testing"

	"relai/helper/internal/media"
)

func TestFindDXGIOutputIndex(t *testing.T) {
	monitors := []uint64{100, 200, 300}
	if idx, ok := findDXGIOutputIndex(monitors, 200); !ok || idx != 1 {
		t.Fatalf("findDXGIOutputIndex(200) = %d, %v", idx, ok)
	}
	if idx, ok := findDXGIOutputIndex(monitors, 300); !ok || idx != 2 {
		t.Fatalf("findDXGIOutputIndex(300) = %d, %v", idx, ok)
	}
	if _, ok := findDXGIOutputIndex(monitors, 999); ok {
		t.Fatal("moniteur absent ne doit pas correspondre")
	}
	if _, ok := findDXGIOutputIndex(monitors, 0); ok {
		t.Fatal("HMONITOR nul ne doit pas correspondre")
	}
}

func TestEnrichCaptureSourceResolvesDXGIOutput(t *testing.T) {
	sources := MonitorSources()
	if len(sources) == 0 {
		t.Skip("aucun moniteur")
	}
	first := sources[0].Source
	idx, ok := resolveDXGIOutput(first.HMonitor)
	if !ok {
		t.Skip("resolution DXGI indisponible sur cette machine")
	}
	enriched := EnrichCaptureSource(media.CaptureSource{
		Kind: "monitor", Left: first.Left, Top: first.Top, Width: first.Width, Height: first.Height,
	})
	if !enriched.DXGIOutputSet || enriched.DXGIOutput != idx {
		t.Fatalf("enrichissement DXGI = (%d, %v), attendu (%d, true)", enriched.DXGIOutput, enriched.DXGIOutputSet, idx)
	}
	if enriched.HMonitor != first.HMonitor {
		t.Fatalf("HMONITOR = %d, attendu %d", enriched.HMonitor, first.HMonitor)
	}
}
