package media

import (
	"bytes"
	"testing"
)

func buildH264BenchStream(frames, frameSize int) []byte {
	var buf bytes.Buffer
	// Payload pseudo-aleatoire deterministe avec une proportion de zeros et de 1
	// proche d'un flux Annex-B x264 mesure (~1 % de 0x00, ~0,6 % de 0x01).
	payload := make([]byte, frameSize)
	var state uint32 = 0x1234567
	for i := range payload {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		b := byte(state >> 24)
		switch {
		case i%97 == 0:
			b = 0
		case i%163 == 0:
			b = 1
		}
		payload[i] = b
	}
	for range frames {
		buf.Write([]byte{0, 0, 0, 1, 0x09, 0xf0}) // AUD
		buf.Write([]byte{0, 0, 0, 1, 0x65})       // IDR slice
		buf.Write(payload)
	}
	return buf.Bytes()
}

var benchH264AU []byte

func BenchmarkReadH264AccessUnits20x32K(b *testing.B) {
	data := buildH264BenchStream(20, 32<<10)
	r := bytes.NewReader(data)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for range b.N {
		r.Reset(data)
		if err := readH264AccessUnits(r, func(au []byte) error {
			benchH264AU = au
			return nil
		}); err != nil {
			b.Fatal(err)
		}
	}
}
