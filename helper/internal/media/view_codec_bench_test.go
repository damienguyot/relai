package media

import (
	"io"
	"testing"

	"github.com/pion/rtp/codecs"
)

func benchmarkIVFAssemblerAV1(b *testing.B) {
	frame := make([]byte, 30<<10)
	frame[0] = 0x30 // OBU_FRAME sans size field
	for i := 1; i < len(frame); i++ {
		frame[i] = byte(i*31 + 7) //nolint:gosec // conversion de valeur de fixture de test bornee
	}
	payloads := (&codecs.AV1Payloader{}).Payload(1200, frame)
	if len(payloads) < 2 {
		b.Fatalf("paquets AV1 insuffisants: %d", len(payloads))
	}
	asm := newIVFFrameAssembler(&boundedAV1Depacketizer{}, io.Discard, "AV01")
	run := func() {
		for i, payload := range payloads {
			if err := asm.Push(payload, i == len(payloads)-1); err != nil {
				b.Fatal(err)
			}
		}
	}
	asm.Reset()
	run()
	b.ReportAllocs()
	b.SetBytes(int64(len(frame)))
	b.ResetTimer()
	for range b.N {
		run()
	}
}

func BenchmarkIVFAssemblerAV1Fragmented30K(b *testing.B) { benchmarkIVFAssemblerAV1(b) }

func benchmarkIVFAssemblerVP9(b *testing.B, payloads [][]byte) {
	asm := newIVFFrameAssembler(&boundedVP9Depacketizer{}, io.Discard, "VP90")
	run := func() {
		for i, payload := range payloads {
			if err := asm.Push(payload, i == len(payloads)-1); err != nil {
				b.Fatal(err)
			}
		}
	}
	run()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		run()
	}
}

func BenchmarkIVFAssemblerVP9Simple30K(b *testing.B) {
	payload := make([]byte, 1200)
	// I=1, PictureID 15 bits, pas de L/F/V : en-tete de 3 octets.
	payload[0], payload[1], payload[2] = 0x80, 0x82, 0x00
	payloads := make([][]byte, 0, 26)
	for off := 0; off < 30<<10; off += 1200 {
		p := make([]byte, len(payload))
		copy(p, payload)
		payloads = append(payloads, p)
	}
	benchmarkIVFAssemblerVP9(b, payloads)
}

func BenchmarkIVFAssemblerVP9FlexibleRef30K(b *testing.B) {
	payload := make([]byte, 1200)
	// I=1, P=1, F=1, PictureID, P_DIFF : declare des indices de reference.
	payload[0], payload[1], payload[2], payload[3] = 0xD0, 0x02, 0x03, 0x04
	payloads := make([][]byte, 0, 26)
	for off := 0; off < 30<<10; off += 1200 {
		p := make([]byte, len(payload))
		copy(p, payload)
		payloads = append(payloads, p)
	}
	benchmarkIVFAssemblerVP9(b, payloads)
}

func benchmarkIVFAssemblerVP8(b *testing.B, payloads [][]byte) {
	asm := newIVFFrameAssembler(&codecs.VP8Packet{}, io.Discard, "VP80")
	run := func() {
		for i, payload := range payloads {
			if err := asm.Push(payload, i == len(payloads)-1); err != nil {
				b.Fatal(err)
			}
		}
	}
	run()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		run()
	}
}

func BenchmarkIVFAssemblerVP8Fragmented30K(b *testing.B) {
	payload := make([]byte, 1200)
	payload[0] = 0x10 // S=1, pas d'extension VP8
	payloads := make([][]byte, 0, 26)
	for off := 0; off < 30<<10; off += 1200 {
		p := make([]byte, len(payload))
		copy(p, payload)
		payloads = append(payloads, p)
	}
	benchmarkIVFAssemblerVP8(b, payloads)
}
