package perftest

import (
	"strings"
	"testing"
	"time"
)

func TestComputePercentiles(t *testing.T) {
	in := []time.Duration{50, 10, 40, 20, 30}
	s := Compute(in)
	if s.N != 5 || s.P50 != 30 || s.P95 != 50 || s.P99 != 50 || s.Max != 50 || s.Mean != 30 {
		t.Fatalf("stats = %+v", s)
	}
	if empty := Compute(nil); empty.N != 0 || empty.P50 != 0 {
		t.Fatalf("stats vides = %+v", empty)
	}
	// L'entree ne doit pas etre modifiee.
	if in[0] != 50 {
		t.Fatal("la tranche d'entree a ete triee en place")
	}
	var samples []time.Duration
	for i := 1; i <= 100; i++ {
		samples = append(samples, time.Duration(i)*time.Microsecond)
	}
	s = Compute(samples)
	if s.P50 != 50*time.Microsecond || s.P95 != 95*time.Microsecond || s.P99 != 99*time.Microsecond {
		t.Fatalf("percentiles 1..100 = %+v", s)
	}
}

func TestStatsLine(t *testing.T) {
	s := Compute([]time.Duration{time.Microsecond, 3 * time.Microsecond})
	line := s.Line("demo")
	for _, want := range []string{"PERFTAIL demo n=2", "p50=1.00us", "p95=3.00us", "p99=3.00us", "max=3.00us", "mean=2.00us"} {
		if !strings.Contains(line, want) {
			t.Fatalf("ligne %q sans %q", line, want)
		}
	}
}

func TestMeasureBatchedUsesHighResolutionClock(t *testing.T) {
	var n int
	s, err := MeasureBatched(50, 100, func() error {
		n++
		return nil
	})
	if err != nil || s.N != 50 || n != 5000 {
		t.Fatalf("stats=%+v err=%v n=%d", s, err, n)
	}
	// Une boucle non vide doit produire une duree non nulle avec QPC.
	var x uint64
	s, err = Measure(1, func() error {
		for i := range 20000 {
			x += uint64(i)
		}
		return nil
	})
	if err != nil || s.P50 <= 0 || x == 0 {
		t.Fatalf("horloge haute resolution: stats=%+v err=%v x=%d", s, err, x)
	}
}
