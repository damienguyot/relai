package media

import (
	"bufio"
	"encoding/binary"
	"io"
	"testing"
)

// benchBytesReader evite l'allocation d'un bytes.Reader a chaque iteration.
type benchBytesReader struct {
	data []byte
	off  int
}

func (r *benchBytesReader) Reset(data []byte) {
	r.data = data
	r.off = 0
}

func (r *benchBytesReader) Read(p []byte) (int, error) {
	if r.off >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.off:])
	r.off += n
	return n, nil
}

func benchmarkBMPBytes(w, h, bpp int) []byte {
	rowBytes := ((w*bpp + 31) / 32) * 4
	size := 14 + 40 + rowBytes*h
	buf := make([]byte, size)
	copy(buf[0:2], "BM")
	binary.LittleEndian.PutUint32(buf[2:6], uint32(size)) //nolint:gosec // conversion de valeur de fixture de test bornee
	binary.LittleEndian.PutUint32(buf[10:14], 54)
	dib := buf[14:54]
	binary.LittleEndian.PutUint32(dib[0:4], 40)
	binary.LittleEndian.PutUint32(dib[4:8], uint32(w))  //nolint:gosec // conversion de valeur de fixture de test bornee
	binary.LittleEndian.PutUint32(dib[8:12], uint32(h)) //nolint:gosec // conversion de valeur de fixture de test bornee
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], uint16(bpp)) //nolint:gosec // conversion de valeur de fixture de test bornee
	for i := 54; i < len(buf); i++ {
		buf[i] = byte(i*31 + i>>8) //nolint:gosec // conversion de valeur de fixture de test bornee
	}
	return buf
}

func benchmarkReadFrameBMP(b *testing.B, bpp int) {
	data := benchmarkBMPBytes(1920, 1080, bpp)
	src := &benchBytesReader{}
	br := bufio.NewReaderSize(src, 1<<20)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	var sink *Frame
	for range b.N {
		src.Reset(data)
		br.Reset(src)
		f, err := readFrameBMP(br)
		if err != nil {
			b.Fatal(err)
		}
		sink = f
	}
	benchSinkFrame = sink
}

var benchSinkFrame *Frame

func BenchmarkReadFrameBMP1080p32(b *testing.B) { benchmarkReadFrameBMP(b, 32) }
func BenchmarkReadFrameBMP1080p24(b *testing.B) { benchmarkReadFrameBMP(b, 24) }

func benchmarkReadFrameBMPReuse(b *testing.B, bpp int) {
	data := benchmarkBMPBytes(1920, 1080, bpp)
	src := &benchBytesReader{}
	br := bufio.NewReaderSize(src, 1<<20)
	var row []byte
	var hdr [bmpHeaderMax]byte
	var dst Frame
	src.Reset(data)
	br.Reset(src)
	if _, err := decodeFrameBMP(br, &row, &hdr, &dst); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for range b.N {
		src.Reset(data)
		br.Reset(src)
		if _, err := decodeFrameBMP(br, &row, &hdr, &dst); err != nil {
			b.Fatal(err)
		}
	}
	benchSinkFrame = &dst
}

func BenchmarkReadFrameBMP1080p32Reuse(b *testing.B) { benchmarkReadFrameBMPReuse(b, 32) }
func BenchmarkReadFrameBMP1080p24Reuse(b *testing.B) { benchmarkReadFrameBMPReuse(b, 24) }

func BenchmarkApplyGainPCM3840(b *testing.B) {
	src := make([]byte, 3840)
	for i := range src {
		src[i] = byte(i)
	}
	buf := make([]byte, len(src))
	b.ReportAllocs()
	b.SetBytes(int64(len(buf)))
	b.ResetTimer()
	for range b.N {
		copy(buf, src)
		applyGain(buf, 55)
	}
	benchSinkBytes = buf
}

var benchSinkBytes []byte
