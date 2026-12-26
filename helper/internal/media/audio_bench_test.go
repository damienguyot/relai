package media

import (
	"bytes"
	"io"
	"testing"
)

func oggBenchData(packets, size int) []byte {
	var buf bytes.Buffer
	ow := newOggWriter(&buf)
	for i := range packets {
		pkt := make([]byte, size)
		for j := range pkt {
			pkt[j] = byte(i + j*3)
		}
		_ = ow.writePage(0, uint64(i+1)*960, pkt)
	}
	return buf.Bytes()
}

func BenchmarkOggWritePage(b *testing.B) {
	ow := newOggWriter(io.Discard)
	pkt := make([]byte, 120)
	for i := range pkt {
		pkt[i] = byte(i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		if err := ow.writePage(0, uint64(i+1)*960, pkt); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOggReadNextPacket(b *testing.B) {
	data := oggBenchData(1, 120)
	src := &benchBytesReader{}
	o := newOggReader(src, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		src.Reset(data)
		o.r.Reset(src)
		o.partial = nil
		o.packets = nil
		o.skipped = 0
		pkt, err := o.nextPacket()
		if err != nil {
			b.Fatal(err)
		}
		benchAudioPkt = pkt
	}
}

var benchAudioPkt []byte
