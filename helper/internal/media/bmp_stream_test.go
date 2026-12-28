package media

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"testing"
)

func buildTestBMP32(w, h int, topDown bool, rows [][][4]byte) []byte {
	rowBytes := w * 4
	img := make([]byte, rowBytes*h)
	for y, row := range rows {
		for x, px := range row {
			off := y*rowBytes + x*4
			copy(img[off:off+4], px[:])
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
	binary.LittleEndian.PutUint16(dib[14:16], 32)
	var buf bytes.Buffer
	buf.WriteString("BM")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(14+40+len(img))) //nolint:gosec // conversion de valeur de fixture de test bornee
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(14+40))
	buf.Write(dib)
	buf.Write(img)
	return buf.Bytes()
}

func TestReadFrameBMP32BottomUpAndAlpha(t *testing.T) {
	rowBottom := [][4]byte{{10, 20, 30, 1}, {40, 50, 60, 2}}
	rowTop := [][4]byte{{70, 80, 90, 3}, {100, 110, 120, 4}}
	f, err := readFrameBMP(bufio.NewReader(bytes.NewReader(buildTestBMP32(2, 2, false, [][][4]byte{rowBottom, rowTop}))))
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{10, 20, 30, 0xff, 40, 50, 60, 0xff, 70, 80, 90, 0xff, 100, 110, 120, 0xff}
	if !bytes.Equal(f.Pix, want) {
		t.Fatalf("bottom-up 32 = %v, attendu %v", f.Pix, want)
	}
}

func TestReadFrameBMP32TopDown(t *testing.T) {
	rowTop := [][4]byte{{1, 2, 3, 0}, {4, 5, 6, 0}}
	rowBottom := [][4]byte{{7, 8, 9, 0}, {10, 11, 12, 0}}
	f, err := readFrameBMP(bufio.NewReader(bytes.NewReader(buildTestBMP32(2, 2, true, [][][4]byte{rowTop, rowBottom}))))
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{7, 8, 9, 0xff, 10, 11, 12, 0xff, 1, 2, 3, 0xff, 4, 5, 6, 0xff}
	if !bytes.Equal(f.Pix, want) {
		t.Fatalf("top-down 32 = %v, attendu %v", f.Pix, want)
	}
}

func TestBMPReaderSequentialFramesReusesRowBuffer(t *testing.T) {
	red := [3]byte{0, 0, 255}
	blue := [3]byte{255, 0, 0}
	frame := buildTestBMP(3, 2, false, [][][3]byte{{red, red, red}, {blue, blue, blue}})
	var stream bytes.Buffer
	stream.Write(frame)
	stream.Write(frame)
	br := newBMPReader(&stream)
	first, err := br.next()
	if err != nil {
		t.Fatal(err)
	}
	if len(br.row) == 0 {
		t.Fatal("buffer de ligne non initialise")
	}
	second, err := br.next()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Pix, second.Pix) {
		t.Fatalf("images consecutives differentes: %v / %v", first.Pix, second.Pix)
	}
}

func TestDecodeFrameBMPIntoReusesAndHandlesResize(t *testing.T) {
	// Deux images 32 bits de meme taille dans le meme Frame : la Pix est
	// reutilisee et la seconde image ecrase integralement la premiere.
	rowBottom := [][4]byte{{1, 2, 3, 9}, {4, 5, 6, 9}}
	rowTop := [][4]byte{{7, 8, 9, 9}, {10, 11, 12, 9}}
	frameA := buildTestBMP32(2, 2, false, [][][4]byte{rowBottom, rowTop})
	frameB := buildTestBMP32(2, 2, true, [][][4]byte{rowBottom, rowTop})
	var stream bytes.Buffer
	stream.Write(frameA)
	stream.Write(frameB)
	br := newBMPReader(&stream)
	var dst Frame
	first, err := br.nextInto(&dst)
	if err != nil {
		t.Fatal(err)
	}
	pix := &first.Pix[0]
	wantA := []byte{1, 2, 3, 0xff, 4, 5, 6, 0xff, 7, 8, 9, 0xff, 10, 11, 12, 0xff}
	if !bytes.Equal(first.Pix, wantA) {
		t.Fatalf("image A = %v", first.Pix)
	}
	second, err := br.nextInto(&dst)
	if err != nil {
		t.Fatal(err)
	}
	if &second.Pix[0] != pix {
		t.Fatal("la Pix aurait du etre reutilisee")
	}
	wantB := []byte{7, 8, 9, 0xff, 10, 11, 12, 0xff, 1, 2, 3, 0xff, 4, 5, 6, 0xff}
	if !bytes.Equal(second.Pix, wantB) {
		t.Fatalf("image B = %v", second.Pix)
	}

	// Changement de dimensions : nouvelle Pix, contenu correct.
	small := buildTestBMP32(3, 1, false, [][][4]byte{{{20, 21, 22, 0}, {23, 24, 25, 0}, {26, 27, 28, 0}}})
	br2 := newBMPReader(bytes.NewReader(small))
	sized, err := br2.nextInto(&dst)
	if err != nil {
		t.Fatal(err)
	}
	if sized.W != 3 || sized.H != 1 || len(sized.Pix) != 12 {
		t.Fatalf("resize = %dx%d len=%d", sized.W, sized.H, len(sized.Pix))
	}
	wantSmall := []byte{20, 21, 22, 0xff, 23, 24, 25, 0xff, 26, 27, 28, 0xff}
	if !bytes.Equal(sized.Pix, wantSmall) {
		t.Fatalf("petite image = %v", sized.Pix)
	}
}
