//go:build !race

package native

import (
	"testing"
	"time"

	"relai/helper/internal/perftest"
)

func TestPerfTailWire(t *testing.T) {
	s, err := perftest.MeasureBatched(300, 100, func() error {
		benchSinkLines = splitLines(benchPacket)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(s.Line("native_split_lines_packet"))
	if s.P99 > 50*time.Microsecond {
		t.Fatalf("P99 splitLines = %v, porte <= 50us", s.P99)
	}

	s, err = perftest.MeasureBatched(300, 100, func() error {
		benchSinkName, benchSinkParams = parseLine(benchClientLine)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(s.Line("native_parse_line_client"))
	if s.P99 > 100*time.Microsecond {
		t.Fatalf("P99 parseLine = %v, porte <= 100us", s.P99)
	}

	s, err = perftest.MeasureBatched(300, 50, func() error {
		benchSinkStr = buildCommand("streamsignaling",
			[2]string{"id", "11111111-1111-4111-8111-111111111111"},
			[2]string{"clid", "25"},
			[2]string{"json", `{"cmd":"iceCandidate","args":{"candidate":"candidate:1 1 UDP 2122252543 192.0.2.20 51234 typ host","sdpMid":"0","sdpMLineIndex":0}}`},
		)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(s.Line("native_build_command_signaling"))
	if s.P99 > 100*time.Microsecond {
		t.Fatalf("P99 buildCommand = %v, porte <= 100us", s.P99)
	}
}
