//go:build !race

package media

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
)

// Budgets deterministes d'allocations par image. Ils completent les benchmarks
// (-benchmem) et servent de garde-fous en CI : toute hausse doit etre justifiee
// par une mesure avant/apres.
func TestPerfBudgetBMPDecodeAllocs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		bpp   int
		limit float64
	}{
		{"32 bits", 32, 4},
		{"24 bits", 24, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := benchmarkBMPBytes(320, 180, tc.bpp)
			src := &benchBytesReader{}
			br := bufio.NewReaderSize(src, 1<<16)
			allocs := testing.AllocsPerRun(50, func() {
				src.Reset(data)
				br.Reset(src)
				if _, err := readFrameBMP(br); err != nil {
					t.Fatal(err)
				}
			})
			if allocs > tc.limit {
				t.Fatalf("allocations/image = %.1f, budget %.0f", allocs, tc.limit)
			}
		})
	}
}

// Le buffer de ligne 24 bits ne doit pas etre realloue d'une image a l'autre.
func TestPerfBudgetBMPReaderReuse(t *testing.T) {
	const w, h = 320, 180
	frame32 := benchmarkBMPBytes(w, h, 32)
	frame24 := benchmarkBMPBytes(w, h, 24)
	stream := bytes.NewReader(append(append([]byte{}, frame32...), frame24...))
	br := newBMPReader(stream)
	if _, err := br.next(); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(20, func() {
		// rejoue une image 24 bits avec le meme buffer de ligne
		stream.Reset(frame24)
		br.br.Reset(stream)
		if _, err := br.next(); err != nil {
			t.Fatal(err)
		}
	})
	if allocs > 3 {
		t.Fatalf("allocations/image 24 bits apres reuse = %.1f, budget 3", allocs)
	}
}

// Decoupage Annex-B H264 en blocs : 5 allocations pour 20 access units.
func TestPerfBudgetH264AccessUnitsAllocs(t *testing.T) {
	data := buildH264BenchStream(20, 32<<10)
	allocs := testing.AllocsPerRun(10, func() {
		if err := readH264AccessUnits(bytes.NewReader(data), func([]byte) error { return nil }); err != nil {
			t.Fatal(err)
		}
	})
	if allocs > 6 {
		t.Fatalf("allocations/lecture 20 AU H264 = %.1f, budget 6", allocs)
	}
}

// Le buffer d'image IVF est reutilise : une seule allocation de charge pour
// tout le flux (plus le buffer de lecture), independamment du nombre d'images.
func TestPerfBudgetIVFFramesReuse(t *testing.T) {
	data := buildIVFBenchStream(20, 4<<10)
	allocs := testing.AllocsPerRun(10, func() {
		r := bytes.NewReader(data)
		if err := readIVFFrames(r, func([]byte) error { return nil }); err != nil {
			t.Fatal(err)
		}
	})
	if allocs > 6 {
		t.Fatalf("allocations/flux 20 images = %.1f, budget 6", allocs)
	}
}

// En regime stable, le decodage dans une Frame reutilisee (en-tete, ligne et
// Pix reutilises) n'alloue plus rien pour les BMP 32 et 24 bits.
func TestPerfBudgetDecodeFrameIntoReuseZeroAlloc(t *testing.T) {
	for _, bpp := range []int{32, 24} {
		data := benchmarkBMPBytes(320, 180, bpp)
		src := &benchBytesReader{}
		br := bufio.NewReaderSize(src, 1<<16)
		var row []byte
		var hdr [bmpHeaderMax]byte
		var dst Frame
		src.Reset(data)
		br.Reset(src)
		if _, err := decodeFrameBMP(br, &row, &hdr, &dst); err != nil {
			t.Fatal(err)
		}
		allocs := testing.AllocsPerRun(30, func() {
			src.Reset(data)
			br.Reset(src)
			if _, err := decodeFrameBMP(br, &row, &hdr, &dst); err != nil {
				t.Fatal(err)
			}
		})
		if allocs != 0 {
			t.Fatalf("bpp=%d : %.1f allocations/image en reuse, budget 0", bpp, allocs)
		}
	}
}

func TestPerfBudgetApplyGainNoAlloc(t *testing.T) {
	buf := make([]byte, 3840)
	allocs := testing.AllocsPerRun(100, func() { applyGain(buf, 75) })
	if allocs != 0 {
		t.Fatalf("applyGain alloue %.1f fois, budget 0", allocs)
	}
}

// Le depaquetage H264 de reception reutilise ses buffers : aucune allocation
// en regime stable pour un NAL simple, un STAP-A ou un FU-A complet.
func TestPerfBudgetH264DepacketizerZeroAlloc(t *testing.T) {
	single := h264SingleNALPayload()
	frags := h264FUA3Payloads()
	stapA := []byte{0x78, 0x00, 0x02, 0x67, 0x42, 0x00, 0x02, 0x68, 0xce}
	var d boundedH264Depacketizer
	run := func(payloads ...[]byte) {
		for _, p := range payloads {
			out, err := d.Unmarshal(p)
			if err != nil {
				t.Fatal(err)
			}
			benchSinkNAL = out
		}
	}
	// Warmup : alloue les capacites des deux buffers reutilises.
	run(single)
	run(frags...)
	run(stapA)
	for _, tc := range []struct {
		name     string
		payloads [][]byte
	}{
		{"NAL simple", [][]byte{single}},
		{"STAP-A", [][]byte{stapA}},
		{"FU-A 3 fragments", frags},
	} {
		t.Run(tc.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(50, func() { run(tc.payloads...) })
			if allocs != 0 {
				t.Fatalf("allocations = %.1f, budget 0", allocs)
			}
		})
	}
}

// Le tampon d'ecriture par trame vers ffmpeg n'alloue pas en regime stable.
func TestPerfBudgetViewFrameWriterNoAlloc(t *testing.T) {
	fw := newViewFrameWriter(io.Discard)
	nal := make([]byte, 1200)
	for i := range nal {
		nal[i] = byte(i)
	}
	run := func() {
		for range 10 {
			if _, err := fw.Write(nal); err != nil {
				t.Fatal(err)
			}
		}
		if err := fw.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	run()
	allocs := testing.AllocsPerRun(100, run)
	if allocs != 0 {
		t.Fatalf("allocations/ecriture tamponnee = %.1f, budget 0", allocs)
	}
}

// Le chemin de visionnage VP8/VP9/AV1 (assembleur IVF + depacketizers + writer)
// ne doit allouer aucune memoire par paquet ni par trame en regime stable.
func TestPerfBudgetViewCodecAssemblerZeroAlloc(t *testing.T) {
	repeatPayload := func(payload []byte, total int) [][]byte {
		var out [][]byte
		for remaining := total; remaining > 0; remaining -= 1200 {
			out = append(out, payload)
		}
		return out
	}
	av1Frame := make([]byte, 30<<10)
	av1Frame[0] = 0x30
	av1Packets := (&codecs.AV1Payloader{}).Payload(1200, av1Frame)
	vp8 := make([]byte, 1200)
	vp8[0] = 0x10
	vp8Packets := repeatPayload(vp8, 30<<10)
	vp9 := make([]byte, 1200)
	vp9[0], vp9[1], vp9[2], vp9[3] = 0xD0, 0x02, 0x03, 0x04
	vp9Packets := repeatPayload(vp9, 30<<10)
	for _, tc := range []struct {
		name    string
		fourCC  string
		depack  rtpDepacketizer
		packets [][]byte
	}{
		{"AV1 fragmente", "AV01", &boundedAV1Depacketizer{}, av1Packets},
		{"VP9 flexible", "VP90", &boundedVP9Depacketizer{}, vp9Packets},
		{"VP8 fragmente", "VP80", &codecs.VP8Packet{}, vp8Packets},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asm := newIVFFrameAssembler(tc.depack, io.Discard, tc.fourCC)
			run := func() {
				for i, pkt := range tc.packets {
					if err := asm.Push(pkt, i == len(tc.packets)-1); err != nil {
						t.Fatal(err)
					}
				}
			}
			run()
			allocs := testing.AllocsPerRun(20, run)
			if allocs != 0 {
				t.Fatalf("allocations par trame = %.1f, budget 0", allocs)
			}
		})
	}
}

func readOrderedAllocsFor(pkt *rtp.Packet, packets int) float64 {
	return testing.AllocsPerRun(5, func() {
		track := &benchRTPTrack{pkt: pkt}
		metrics := newViewMetricsAt(time.Unix(1000, 0))
		count := 0
		err := readOrderedVideoRTP(track, nil, nil, metrics, func(d orderedVideoPacket) error {
			count++
			if count >= packets {
				return errBenchStop
			}
			return nil
		})
		if !errors.Is(err, errBenchStop) {
			panic("erreur inattendue dans readOrderedAllocsFor")
		}
	})
}

// Le chemin de reception RTP ordonne (reorder + metriques) ne doit pas allouer
// par paquet. Deux garde-fous : boucle PushInto+OnPacketWithLost a 0 allocation
// hors session, et allocations de readOrderedVideoRTP independantes du nombre
// de paquets (100 vs 500).
func TestPerfBudgetReadOrderedRTPNoPerPacketAlloc(t *testing.T) {
	pkt := &rtp.Packet{Header: rtp.Header{Version: 2}, Payload: make([]byte, 1100)}
	reorder := newRTPReorderBuffer(viewRTPReorderPackets, viewRTPReorderBytes, viewRTPReorderDelay)
	ready := make([]orderedVideoPacket, 0, 4)
	metrics := newViewMetricsAt(time.Unix(1000, 0))
	now := time.Unix(1000, 0)
	seq := 0
	allocs := testing.AllocsPerRun(50, func() {
		for range 200 {
			seq++
			pkt.SequenceNumber = uint16(seq) //nolint:gosec // conversion de valeur de fixture de test bornee
			ready = reorder.PushInto(pkt, now, ready[:0])
			if len(ready) != 1 {
				panic("paquet non livre")
			}
			metrics.OnPacketWithLost(now, len(pkt.Payload), false, reorder.Lost())
			ready = ready[:0]
		}
	})
	if allocs != 0 {
		t.Fatalf("allocations par paquet (PushInto+metrique) = %.1f, budget 0", allocs)
	}
	small := readOrderedAllocsFor(pkt, 100)
	large := readOrderedAllocsFor(pkt, 500)
	if large > small+1 {
		t.Fatalf("allocations readOrderedVideoRTP: 100 paquets=%.1f, 500 paquets=%.1f (allocation par paquet detectee)", small, large)
	}
}
