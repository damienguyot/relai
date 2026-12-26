package media

import (
	"bufio"
	"bytes"
	"testing"
)

func TestForceBMPAlphaVariousLengths(t *testing.T) {
	for pixels := 1; pixels <= 20; pixels++ {
		pix := make([]byte, pixels*4)
		for i := range pix {
			pix[i] = byte(i + 1)
		}
		orig := append([]byte(nil), pix...)
		forceBMPAlpha(pix)
		for p := range pixels {
			if pix[p*4+3] != 0xff {
				t.Fatalf("pixels=%d pixel=%d alpha=%x", pixels, p, pix[p*4+3])
			}
			for c := range 3 {
				if pix[p*4+c] != orig[p*4+c] {
					t.Fatalf("pixels=%d pixel=%d canal=%d modifie", pixels, p, c)
				}
			}
		}
	}
}

func TestDecodeFrameBMPInto24TopDownReuse(t *testing.T) {
	red := [3]byte{0, 0, 255}
	blue := [3]byte{255, 0, 0}
	green := [3]byte{0, 255, 0}
	frameA := buildTestBMP(2, 2, true, [][][3]byte{{red, red}, {blue, blue}})
	frameB := buildTestBMP(2, 2, false, [][][3]byte{{green, green}, {red, red}})
	wantA, err := readFrameBMP(bufio.NewReader(bytes.NewReader(frameA)))
	if err != nil {
		t.Fatal(err)
	}
	wantB, err := readFrameBMP(bufio.NewReader(bytes.NewReader(frameB)))
	if err != nil {
		t.Fatal(err)
	}
	var stream bytes.Buffer
	stream.Write(frameA)
	stream.Write(frameB)
	br := newBMPReader(&stream)
	var dst Frame
	first, err := br.nextInto(&dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Pix, wantA.Pix) {
		t.Fatalf("24 bits top-down = %v, attendu %v", first.Pix, wantA.Pix)
	}
	second, err := br.nextInto(&dst)
	if err != nil {
		t.Fatal(err)
	}
	if &second.Pix[0] != &first.Pix[0] {
		t.Fatal("Pix 24 bits non reutilisee")
	}
	if !bytes.Equal(second.Pix, wantB.Pix) {
		t.Fatalf("24 bits suivant = %v, attendu %v", second.Pix, wantB.Pix)
	}
}

func TestDecodeFrameBMPIntoTruncatedReturnsError(t *testing.T) {
	valid := buildTestBMP32(2, 2, false, [][][4]byte{{{1, 2, 3, 0}, {4, 5, 6, 0}}, {{7, 8, 9, 0}, {10, 11, 12, 0}}})
	truncated := valid[:len(valid)-3]
	var dst Frame
	br := newBMPReader(bytes.NewReader(truncated))
	if _, err := br.nextInto(&dst); err == nil {
		t.Fatal("erreur attendue sur BMP tronque")
	}

	// Un dst deja publie conserve ses dimensions si la nouvelle lecture echoue.
	full := newBMPReader(bytes.NewReader(valid))
	if _, err := full.nextInto(&dst); err != nil {
		t.Fatal(err)
	}
	oldW, oldH := dst.W, dst.H
	br2 := newBMPReader(bytes.NewReader(truncated))
	if _, err := br2.nextInto(&dst); err == nil {
		t.Fatal("erreur attendue sur BMP tronque avec dst existant")
	}
	if dst.W != oldW || dst.H != oldH {
		t.Fatalf("dimensions modifiees apres erreur: %dx%d", dst.W, dst.H)
	}
}
