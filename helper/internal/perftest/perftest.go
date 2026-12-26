// Package perftest fournit la mesure de percentiles (P50/P95/P99) pour les
// tests de performance reproductibles, avec une horloge haute resolution.
package perftest

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
)

// Stats resume une serie de durees.
type Stats struct {
	N    int
	Mean time.Duration
	P50  time.Duration
	P95  time.Duration
	P99  time.Duration
	Max  time.Duration
}

// Compute calcule les percentiles par rang le plus proche sur une copie triee
// (index = ceil(p*n)-1).
func Compute(samples []time.Duration) Stats {
	s := Stats{N: len(samples)}
	if len(samples) == 0 {
		return s
	}
	sorted := append([]time.Duration(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	at := func(p float64) time.Duration {
		idx := int(math.Ceil(p*float64(len(sorted)))) - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sorted) {
			idx = len(sorted) - 1
		}
		return sorted[idx]
	}
	s.P50 = at(0.50)
	s.P95 = at(0.95)
	s.P99 = at(0.99)
	s.Max = sorted[len(sorted)-1]
	var sum time.Duration
	for _, d := range sorted {
		sum += d
	}
	s.Mean = sum / time.Duration(len(sorted))
	return s
}

// Measure execute n mesures unitaires d'une fonction.
func Measure(n int, fn func() error) (Stats, error) {
	return MeasureBatched(n, 1, fn)
}

// MeasureBatched execute n mesures, chacune couvrant batch executions de fn ;
// la duree reportee est ramenee a une execution. Utile pour les operations
// inferieures a la resolution de l'horloge.
func MeasureBatched(n, batch int, fn func() error) (Stats, error) {
	if n <= 0 || batch <= 0 {
		return Stats{}, errors.New("perftest: n et batch doivent etre > 0")
	}
	samples := make([]time.Duration, 0, n)
	for i := range n {
		start := Now()
		for k := range batch {
			if err := fn(); err != nil {
				return Stats{}, fmt.Errorf("perftest iteration %d/%d: %w", i, k, err)
			}
		}
		samples = append(samples, Since(start)/time.Duration(batch))
	}
	return Compute(samples), nil
}

// Line formate une ligne stable et lisible par script.
func (s Stats) Line(name string) string {
	us := func(d time.Duration) float64 { return float64(d) / float64(time.Microsecond) }
	return fmt.Sprintf("PERFTAIL %s n=%d p50=%.2fus p95=%.2fus p99=%.2fus max=%.2fus mean=%.2fus",
		name, s.N, us(s.P50), us(s.P95), us(s.P99), us(s.Max), us(s.Mean))
}
