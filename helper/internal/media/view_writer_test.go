package media

import (
	"bytes"
	"testing"
)

type countingWriter struct {
	writes   int
	bytes    int
	maxWrite int
	buf      bytes.Buffer
}

func (c *countingWriter) Write(p []byte) (int, error) {
	c.writes++
	c.bytes += len(p)
	if len(p) > c.maxWrite {
		c.maxWrite = len(p)
	}
	return c.buf.Write(p)
}

func TestViewFrameWriterBuffersUntilFlush(t *testing.T) {
	cw := &countingWriter{}
	fw := newViewFrameWriter(cw)
	nal1 := []byte{0, 0, 0, 1, 0x67, 0x42}
	nal2 := []byte{0, 0, 0, 1, 0x65, 0x88, 0x84}
	if _, err := fw.Write(nal1); err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(nal2); err != nil {
		t.Fatal(err)
	}
	if cw.writes != 0 {
		t.Fatalf("ecritures avant flush = %d, attendu 0 (regroupement)", cw.writes)
	}
	if err := fw.Flush(); err != nil {
		t.Fatal(err)
	}
	want := append(append([]byte(nil), nal1...), nal2...)
	if cw.writes != 1 || !bytes.Equal(cw.buf.Bytes(), want) {
		t.Fatalf("apres flush: writes=%d data=%x, attendu 1 et %x", cw.writes, cw.buf.Bytes(), want)
	}
	// Un deuxieme flush sans nouvelle ecriture ne doit rien renvoyer.
	if err := fw.Flush(); err != nil {
		t.Fatal(err)
	}
	if cw.writes != 1 {
		t.Fatalf("flush vide a ecrit: writes=%d", cw.writes)
	}
}

func TestViewFrameWriterLargeFrameIntegrity(t *testing.T) {
	cw := &countingWriter{}
	fw := newViewFrameWriter(cw)
	// 10 NAL de 8 Kio (80 Kio > tampon 64 Kio) : bufio vide par blocs avant le
	// flush final, sans perte ni reordonnancement.
	var want []byte
	for i := range 10 {
		nal := make([]byte, 8000)
		for j := range nal {
			nal[j] = byte(i*31 + j*7) //nolint:gosec // conversion de valeur de fixture de test bornee
		}
		if _, err := fw.Write(nal); err != nil {
			t.Fatal(err)
		}
		want = append(want, nal...)
	}
	if err := fw.Flush(); err != nil {
		t.Fatal(err)
	}
	if cw.writes < 2 {
		t.Fatalf("image > tampon: writes=%d, attendu plusieurs ecritures bornees", cw.writes)
	}
	if cw.maxWrite > viewPipeBufferBytes {
		t.Fatalf("ecriture pipe = %d octets > tampon %d", cw.maxWrite, viewPipeBufferBytes)
	}
	if !bytes.Equal(cw.buf.Bytes(), want) {
		t.Fatalf("octets alteres: recu %d, attendu %d", cw.buf.Len(), len(want))
	}
}
