package media

import (
	"errors"
	"testing"

	"github.com/pion/rtp/codecs"
)

func TestBoundedVP9ResetClearsAllReusableSlices(t *testing.T) {
	d := &boundedVP9Depacketizer{pkt: codecs.VP9Packet{
		PDiff:   []byte{1, 2},
		Width:   []uint16{3},
		Height:  []uint16{4},
		PGTID:   []uint8{5},
		PGU:     []bool{true},
		PGPDiff: [][]uint8{{7}, {8}},
	}}
	d.reset()
	if len(d.pkt.PDiff) != 0 || len(d.pkt.Width) != 0 || len(d.pkt.Height) != 0 ||
		len(d.pkt.PGTID) != 0 || len(d.pkt.PGU) != 0 || len(d.pkt.PGPDiff) != 0 {
		t.Fatalf("reset laisse des tranches non vides: %+v", d.pkt)
	}
	if cap(d.pkt.PDiff) == 0 {
		t.Fatal("reset doit conserver la capacite reutilisable de PDiff")
	}
	d.reset()
	if len(d.pkt.PDiff) != 0 {
		t.Fatal("reset sur zero doit rester vide")
	}
}

func TestAV1HeaderAndLEB128Edges(t *testing.T) {
	if _, err := parseAV1OBUHeader(nil); !errors.Is(err, errAV1OBUHeader) {
		t.Fatalf("en-tete vide: %v", err)
	}
	if _, err := parseAV1OBUHeader([]byte{0x80}); !errors.Is(err, errAV1OBUHeader) {
		t.Fatalf("bit interdit: %v", err)
	}
	if _, err := parseAV1OBUHeader([]byte{0x04}); !errors.Is(err, errAV1OBUHeader) {
		t.Fatalf("extension tronquee: %v", err)
	}
	h, err := parseAV1OBUHeader([]byte{0x0a})
	if err != nil || h.typ != 1 || h.headerLen != 1 || !h.hasSize {
		t.Fatalf("en-tete simple = %+v err=%v", h, err)
	}
	h, err = parseAV1OBUHeader([]byte{0x0e, 0x55})
	if err != nil || h.typ != 1 || h.headerLen != 2 || !h.hasSize {
		t.Fatalf("en-tete etendu = %+v err=%v", h, err)
	}
	if _, _, err := readAV1LEB128([]byte{0x80}); !errors.Is(err, errAV1LEB128) {
		t.Fatalf("LEB128 tronque: %v", err)
	}
	if _, _, err := readAV1LEB128(nil); !errors.Is(err, errAV1LEB128) {
		t.Fatalf("LEB128 vide: %v", err)
	}
	for _, v := range []uint{0, 1, 127, 128, 300, 16383, 1 << 20} {
		enc := appendAV1LEB128(nil, v)
		got, n, err := readAV1LEB128(enc)
		if err != nil || got != v || n != len(enc) {
			t.Fatalf("LEB128 %d: got=%d n=%d err=%v enc=%x", v, got, n, err, enc)
		}
	}
}

func TestAV1DepacketizerResetRetentionAndErrors(t *testing.T) {
	big := make([]byte, 4, av1RetainedBufferMax+1)
	small := make([]byte, 4, 16)
	d := &boundedAV1Depacketizer{buffer: big, out: big, buffered: 9}
	d.releaseLarge()
	if d.buffer != nil {
		t.Fatal("releaseLarge doit liberer un tampon au-dela du seuil")
	}
	d.reset()
	if d.buffer != nil || d.out != nil || d.buffered != 0 {
		t.Fatalf("reset gros tampons: %+v", d)
	}
	d = &boundedAV1Depacketizer{buffer: small, out: small, buffered: 3}
	d.releaseLarge()
	if d.buffer == nil || len(d.buffer) != 4 {
		t.Fatal("releaseLarge ne doit pas modifier un petit tampon")
	}
	d.reset()
	if d.buffer == nil || d.out == nil || len(d.buffer) != 0 || len(d.out) != 0 || d.buffered != 0 {
		t.Fatalf("reset petits tampons: %+v", d)
	}

	hdr := av1OBUHeader{typ: 1, headerLen: 1}
	if err := d.appendCalculatedOBU([]byte{0x0a}, hdr, -1); !errors.Is(err, errAV1ShortPacket) {
		t.Fatalf("offset negatif: %v", err)
	}
	if err := d.appendCalculatedOBU([]byte{0x0a}, hdr, 5); !errors.Is(err, errAV1ShortPacket) {
		t.Fatalf("offset hors borne: %v", err)
	}
	hdr2 := av1OBUHeader{typ: 1, headerLen: 2}
	if err := d.appendCalculatedOBU([]byte{0x0e, 0x77, 0xAA}, hdr2, 2); err != nil {
		t.Fatalf("appendCalculatedOBU etendu: %v", err)
	}
	if len(d.out) == 0 || d.out[len(d.out)-1] != 0xAA {
		t.Fatalf("sortie OBU calculee = %x", d.out)
	}

	d.reset()
	if err := d.appendOBU([]byte{0x80}, 1); !errors.Is(err, errAV1OBUHeader) {
		t.Fatalf("appendOBU en-tete invalide: %v", err)
	}
	if err := d.appendOBU([]byte{0x10, 0}, 1); err != nil || len(d.out) != 0 {
		t.Fatalf("temporal delimiter doit etre ignore: err=%v out=%x", err, d.out)
	}
	if err := d.appendOBU([]byte{0x42, 0}, 1); err != nil || len(d.out) != 0 {
		t.Fatalf("tile list doit etre ignoree: err=%v out=%x", err, d.out)
	}
	if err := d.appendOBU([]byte{0x0a, 0x80}, 1); !errors.Is(err, errAV1LEB128) {
		t.Fatalf("appendOBU LEB tronque: %v", err)
	}
	// Taille LEB coherente avec lengthField : copie brute de l'OBU.
	if err := d.appendOBU([]byte{0x0a, 0x03, 1, 2, 3}, 5); err != nil || len(d.out) != 5 {
		t.Fatalf("appendOBU taille coherente: err=%v out=%x", err, d.out)
	}
	// Taille LEB incoherente : reecriture avec taille calculee.
	d.reset()
	if err := d.appendOBU([]byte{0x0a, 0x02, 1, 2, 3}, 7); err != nil || len(d.out) == 0 {
		t.Fatalf("appendOBU taille incoherente: err=%v out=%x", err, d.out)
	}
}
