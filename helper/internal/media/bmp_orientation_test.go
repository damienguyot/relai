package media

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"testing"
)

func buildTestBMP(w, h int, topDown bool, rows [][][3]byte) []byte {
	bpp := 24
	rowBytes := ((w*bpp + 31) / 32) * 4
	img := make([]byte, rowBytes*h)
	for y, row := range rows {
		for x, px := range row {
			off := y*rowBytes + x*3
			img[off] = px[0]
			img[off+1] = px[1]
			img[off+2] = px[2]
		}
	}
	dib := make([]byte, 40)
	binary.LittleEndian.PutUint32(dib[0:4], 40)
	binary.LittleEndian.PutUint32(dib[4:8], uint32(w)) //nolint:gosec // conversion de valeur de fixture de test bornee
	hh := int32(h)                                     //nolint:gosec // conversion de valeur de fixture de test bornee
	if topDown {
		hh = -hh
	}
	binary.LittleEndian.PutUint32(dib[8:12], uint32(hh)) //nolint:gosec // conversion de valeur de fixture de test bornee
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], uint16(bpp))
	var buf bytes.Buffer
	buf.WriteString("BM")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(14+40+len(img))) //nolint:gosec // conversion de valeur de fixture de test bornee
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(14+40))
	buf.Write(dib)
	buf.Write(img)
	return buf.Bytes()
}

func TestReadFrameBMPKeepsBottomUpOrder(t *testing.T) {
	red := [3]byte{0, 0, 255}
	blue := [3]byte{255, 0, 0}
	// BMP bottom-up : la premiere rangee du fichier est la rangee du bas.
	rows := [][][3]byte{{red, red}, {blue, blue}}
	f, err := readFrameBMP(bufio.NewReader(bytes.NewReader(buildTestBMP(2, 2, false, rows))))
	if err != nil {
		t.Fatal(err)
	}
	if f.W != 2 || f.H != 2 || len(f.Pix) != 16 {
		t.Fatalf("frame %dx%d len=%d", f.W, f.H, len(f.Pix))
	}
	if !bytes.Equal(f.Pix[0:4], []byte{0, 0, 255, 255}) {
		t.Fatalf("rangee basse = %v, attendu rouge BGRA", f.Pix[0:4])
	}
	if !bytes.Equal(f.Pix[8:12], []byte{255, 0, 0, 255}) {
		t.Fatalf("rangee haute = %v, attendu bleu BGRA", f.Pix[8:12])
	}
}

func TestReadFrameBMPConvertsTopDownToBottomUp(t *testing.T) {
	red := [3]byte{0, 0, 255}
	blue := [3]byte{255, 0, 0}
	// BMP top-down (hauteur negative) : la premiere rangee est celle du haut.
	rows := [][][3]byte{{red, red}, {blue, blue}}
	f, err := readFrameBMP(bufio.NewReader(bytes.NewReader(buildTestBMP(2, 2, true, rows))))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.Pix[0:4], []byte{255, 0, 0, 255}) {
		t.Fatalf("rangee basse = %v, attendu bleu BGRA", f.Pix[0:4])
	}
	if !bytes.Equal(f.Pix[8:12], []byte{0, 0, 255, 255}) {
		t.Fatalf("rangee haute = %v, attendu rouge BGRA", f.Pix[8:12])
	}
}
