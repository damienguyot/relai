package media

import (
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
)

type benchRTPTrack struct {
	pkt *rtp.Packet
}

func (t *benchRTPTrack) SetReadDeadline(time.Time) error { return nil }

func (t *benchRTPTrack) ReadRTP() (*rtp.Packet, interceptor.Attributes, error) {
	t.pkt.SequenceNumber++
	return t.pkt, nil, nil
}

var (
	benchSinkOrderedPacket orderedVideoPacket
	benchSinkNAL           []byte
	benchSinkUint64        uint64
)

var errBenchStop = errors.New("bench stop")

func BenchmarkReadOrderedVideoRTPInOrder(b *testing.B) {
	pkt := &rtp.Packet{Header: rtp.Header{Version: 2}, Payload: make([]byte, 1100)}
	for i := range pkt.Payload {
		pkt.Payload[i] = byte(i)
	}
	track := &benchRTPTrack{pkt: pkt}
	metrics := newViewMetricsAt(time.Unix(1000, 0))
	count := 0
	b.ReportAllocs()
	b.SetBytes(int64(len(pkt.Payload)))
	b.ResetTimer()
	err := readOrderedVideoRTP(track, nil, nil, metrics, func(d orderedVideoPacket) error {
		count++
		benchSinkOrderedPacket = d
		if count >= b.N {
			return errBenchStop
		}
		return nil
	})
	b.StopTimer()
	if !errors.Is(err, errBenchStop) {
		b.Fatalf("erreur inattendue: %v", err)
	}
	benchSinkUint64 = metrics.packetsReceived
}

func h264SingleNALPayload() []byte {
	p := make([]byte, 1200)
	p[0] = 0x65
	for i := 1; i < len(p); i++ {
		p[i] = byte(i*31 + 7) //nolint:gosec // conversion de valeur de fixture de test bornee
	}
	return p
}

func h264FUA3Payloads() [][]byte {
	mk := func(head byte, fill int) []byte {
		p := make([]byte, 1200)
		p[0] = 0x7c
		p[1] = head
		for i := 2; i < len(p); i++ {
			p[i] = byte(i*17 + fill) //nolint:gosec // conversion de valeur de fixture de test bornee
		}
		return p
	}
	return [][]byte{mk(0x85, 1), mk(0x05, 2), mk(0x45, 3)}
}

func BenchmarkH264DepacketizerSingleNAL(b *testing.B) {
	payload := h264SingleNALPayload()
	var d boundedH264Depacketizer
	b.ReportAllocs()
	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for range b.N {
		out, err := d.Unmarshal(payload)
		if err != nil {
			b.Fatal(err)
		}
		benchSinkNAL = out
	}
}

func BenchmarkH264DepacketizerFUAThreeFragments(b *testing.B) {
	frags := h264FUA3Payloads()
	var d boundedH264Depacketizer
	b.ReportAllocs()
	b.SetBytes(int64(len(frags[0]) * len(frags)))
	b.ResetTimer()
	for range b.N {
		for j, frag := range frags {
			out, err := d.Unmarshal(frag)
			if err != nil {
				b.Fatal(err)
			}
			if j == len(frags)-1 {
				benchSinkNAL = out
			}
		}
	}
}

func benchmarkViewPipeWrites(b *testing.B, buffered bool) {
	r, w, err := os.Pipe()
	if err != nil {
		b.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, r)
		close(done)
	}()
	defer func() {
		_ = w.Close()
		_ = r.Close()
		<-done
	}()
	payload := make([]byte, 1200)
	for i := range payload {
		payload[i] = byte(i)
	}
	fw := newViewFrameWriter(w)
	b.ReportAllocs()
	b.SetBytes(int64(len(payload) * 1000))
	b.ResetTimer()
	for range b.N {
		// 100 images de 10 NAL de 1 200 octets, flush par image si tamponne.
		for range 100 {
			for range 10 {
				if buffered {
					if _, err := fw.Write(payload); err != nil {
						b.Fatal(err)
					}
				} else if _, err := w.Write(payload); err != nil {
					b.Fatal(err)
				}
			}
			if buffered {
				if err := fw.Flush(); err != nil {
					b.Fatal(err)
				}
			}
		}
	}
	b.StopTimer()
}

func BenchmarkViewPipeWritesDirect1000(b *testing.B)   { benchmarkViewPipeWrites(b, false) }
func BenchmarkViewPipeWritesBuffered1000(b *testing.B) { benchmarkViewPipeWrites(b, true) }
