package media

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func buildIVFBenchStream(frames, frameSize int) []byte {
	var buf bytes.Buffer
	head := make([]byte, 32)
	copy(head, "DKIF")
	buf.Write(head)
	payload := make([]byte, frameSize)
	for i := range payload {
		payload[i] = byte(i*7 + i>>5)
	}
	for i := range frames {
		var hdr [12]byte
		binary.LittleEndian.PutUint32(hdr[0:4], uint32(frameSize)) //nolint:gosec // conversion de valeur de fixture de test bornee
		binary.LittleEndian.PutUint64(hdr[4:12], uint64(i))
		buf.Write(hdr[:])
		buf.Write(payload)
	}
	return buf.Bytes()
}

var benchIVFFrame []byte

func benchmarkReadIVFFrames(b *testing.B, frames, frameSize int) {
	data := buildIVFBenchStream(frames, frameSize)
	r := bytes.NewReader(data)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for range b.N {
		r.Reset(data)
		if err := readIVFFrames(r, func(f []byte) error {
			benchIVFFrame = f
			return nil
		}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReadIVFFrames20x32K(b *testing.B)  { benchmarkReadIVFFrames(b, 20, 32<<10) }
func BenchmarkReadIVFFrames20x128K(b *testing.B) { benchmarkReadIVFFrames(b, 20, 128<<10) }
