package media

import (
	"math"
	"testing"
	"time"
)

func TestViewMetricsCountersAndRates(t *testing.T) {
	base := time.Unix(1000, 0)
	m := newViewMetricsAt(base)
	m.SetDecoder("H.264")
	for i := range 10 {
		m.OnPacket(base.Add(time.Duration(i)*100*time.Millisecond), 1000, i == 2 || i == 5)
	}
	m.SetLost(2)
	m.OnPLI()
	info := m.snapshotAt(base.Add(1 * time.Second))
	if info.PLICount != 1 {
		t.Fatalf("pli = %d", info.PLICount)
	}
	if info.Decoder != "ffmpeg (H.264)" || info.TLSVersion != "DTLS 1.2" {
		t.Fatalf("labels = %+v", info)
	}
	if info.PacketsReceived != 10 || info.BytesReceived != 10000 {
		t.Fatalf("recu = %d/%d", info.PacketsReceived, info.BytesReceived)
	}
	if info.PacketsRetransmitted != 2 || info.BytesRetransmitted != 2000 {
		t.Fatalf("retransmis = %d/%d", info.PacketsRetransmitted, info.BytesRetransmitted)
	}
	if math.Abs(info.RetransmitPct-20) > 1e-9 {
		t.Fatalf("retransmit pct = %v", info.RetransmitPct)
	}
	if math.Abs(info.PacketLossPct-2.0/12.0*100) > 1e-9 {
		t.Fatalf("loss pct = %v", info.PacketLossPct)
	}
	// 10 paquets de 1000 octets recus en 1 s : 80 kb/s.
	if math.Abs(info.BitrateKbps-80) > 1e-6 {
		t.Fatalf("bitrate = %v, attendu 80 kb/s", info.BitrateKbps)
	}
}

func TestViewMetricsFrameTimingAndDecodeLatency(t *testing.T) {
	base := time.Unix(2000, 0)
	m := newViewMetricsAt(base)
	// 4 images a 25 ms d'intervalle, latence de decodage 5 ms.
	for i := range 4 {
		in := base.Add(time.Duration(i) * 25 * time.Millisecond)
		m.OnInputFrame(in)
		m.OnDecodedFrame(in.Add(5 * time.Millisecond))
	}
	info := m.snapshotAt(base.Add(100 * time.Millisecond))
	if info.FramesDecoded != 4 {
		t.Fatalf("frames = %d", info.FramesDecoded)
	}
	if math.Abs(info.FrameTimeAvgMs-25) > 1e-6 {
		t.Fatalf("frametime moyen = %v", info.FrameTimeAvgMs)
	}
	if info.FrameTimeJitterMs != 0 {
		t.Fatalf("jitter = %v, attendu 0", info.FrameTimeJitterMs)
	}
	if math.Abs(info.DecodeTimeMs-5) > 1e-6 {
		t.Fatalf("decode time = %v", info.DecodeTimeMs)
	}
	if math.Abs(info.TimeToFirstFrameMs-5) > 1e-6 {
		t.Fatalf("time to first frame = %v", info.TimeToFirstFrameMs)
	}

	// Une image irreguliere (50 ms) cree une fluctuation non nulle.
	in := base.Add(100 * time.Millisecond)
	m.OnInputFrame(in)
	m.OnDecodedFrame(in.Add(15 * time.Millisecond))
	info = m.snapshotAt(base.Add(200 * time.Millisecond))
	if info.FrameTimeJitterMs <= 0 {
		t.Fatalf("jitter devrait etre > 0: %+v", info)
	}
	if info.DecodeTimeMs <= 5 {
		t.Fatalf("decode time moyen devrait augmenter: %v", info.DecodeTimeMs)
	}
}

func TestViewMetricsNilSafetyAndEmptySnapshot(t *testing.T) {
	var m *viewMetrics
	m.SetDecoder("H.264")
	m.OnPacket(time.Now(), 10, false)
	m.SetLost(1)
	m.OnInputFrame(time.Now())
	m.OnDecodedFrame(time.Now())
	if got := m.Snapshot(); got != (VideoInfo{}) {
		t.Fatalf("snapshot nil = %+v", got)
	}
	empty := newViewMetricsAt(time.Unix(0, 0)).snapshotAt(time.Unix(0, 0))
	if empty.Decoder != "ffmpeg (en attente)" || empty.TLSVersion != "DTLS 1.2" {
		t.Fatalf("snapshot vide = %+v", empty)
	}
	if empty.BitrateKbps != 0 || empty.PacketLossPct != 0 || empty.RetransmitPct != 0 {
		t.Fatalf("snapshot vide non nul = %+v", empty)
	}
}
