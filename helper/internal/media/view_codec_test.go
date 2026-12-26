package media

import (
	"bytes"
	"testing"

	"github.com/pion/rtp/codecs"
	"github.com/pion/rtp/codecs/av1/obu"
)

func av1TestOBU(typ obu.Type, payload []byte, hasSize bool) []byte {
	h := obu.Header{Type: typ, HasSizeField: hasSize}
	out := h.Marshal()
	if hasSize {
		out = append(out, obu.WriteToLeb128(uint(len(payload)))...)
	}
	return append(out, payload...)
}

func TestBoundedAV1DepacketizerMatchesReference(t *testing.T) {
	payload := make([]byte, 30<<10)
	for i := range payload {
		payload[i] = byte(i*31 + 7)
	}
	small := []byte{1, 2, 3, 4, 5}
	cases := []struct {
		name  string
		frame []byte
	}{
		{"OBU unique 30K", av1TestOBU(obu.OBUFrame, payload, false)},
		{"OBU multiples", append(append(av1TestOBU(obu.OBUSequenceHeader, small, false),
			av1TestOBU(obu.OBUFrameHeader, small[:3], false)...), av1TestOBU(obu.OBUTileGroup, payload[:5000], false)...)},
		{"plusieurs OBU courts", append(append(av1TestOBU(obu.OBUFrameHeader, small, false),
			av1TestOBU(obu.OBUFrame, small[:4], false)...), av1TestOBU(obu.OBURedundantFrameHeader, small[:2], false)...)},
		{"fragments 70K", av1TestOBU(obu.OBUTileGroup, make([]byte, 70<<10), false)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			packets := (&codecs.AV1Payloader{}).Payload(1200, tc.frame)
			if len(packets) == 0 {
				t.Fatal("aucun paquet AV1")
			}
			ref := &codecs.AV1Depacketizer{}
			var got boundedAV1Depacketizer
			for i, pkt := range packets {
				want, wantErr := ref.Unmarshal(pkt)
				out, err := got.Unmarshal(pkt)
				if (err != nil) != (wantErr != nil) {
					t.Fatalf("paquet %d: err=%v, reference=%v", i, err, wantErr)
				}
				if !bytes.Equal(out, want) {
					t.Fatalf("paquet %d: sortie divergente: got=%d want=%d", i, len(out), len(want))
				}
				if got.buffered < 0 || got.buffered > maxRemoteFrameBytes {
					t.Fatalf("paquet %d: buffered hors borne %d", i, got.buffered)
				}
			}
		})
	}
}

func TestBoundedAV1DepacketizerMatchesReferenceVectors(t *testing.T) {
	vectors := [][]byte{
		{0x00, 0x01, 0x30},
		{0x00, 0x05, 0x22, 0x04, 0x03, 0x01, 0x02},
		{0x00, 0x05, 0x22, 0x02, 0x03, 0x01, 0x02},
		{0x00, 0x02, 0x22, 0x02},
		{0x00, 0x03, 0x0a, 0x02, 0x03},
		{0x10, 0x22, 0x02, 0x03, 0x01, 0x02},
		{0x40, 0x01, 0x04},
		{0x80, 0x01, 0x20},
	}
	for i, pkt := range vectors {
		ref := &codecs.AV1Depacketizer{}
		var got boundedAV1Depacketizer
		want, wantErr := ref.Unmarshal(pkt)
		out, err := got.Unmarshal(pkt)
		if (err != nil) != (wantErr != nil) {
			t.Fatalf("vecteur %d: err=%v, reference=%v", i, err, wantErr)
		}
		if !bytes.Equal(out, want) {
			t.Fatalf("vecteur %d: got=%x want=%x", i, out, want)
		}
	}
}

func TestBoundedVP9DepacketizerMatchesReference(t *testing.T) {
	vectors := [][]byte{
		{0x00, 0xAA},
		{0x80, 0x02, 0xAA},
		{0x80, 0x81, 0xFF, 0xAA},
		{0xA0, 0x02, 0x23, 0x01, 0xAA},
		{0xB0, 0x02, 0x23, 0x01, 0xAA},
		{0xD0, 0x02, 0x03, 0x04, 0xAA},
		{0xF0, 0x80, 0x01, 0x28, 0x00, 0x02, 0xAA},
		{0xFE, 0x11, 0x51, 0x02, 0x58, 0, 1, 0, 2, 0, 3, 0, 4, 0, 5, 0, 6, 0x01, 0x14, 0x03, 0xAA},
		{0xDE, 0x12, 0x04, 0x38, 0, 7, 0, 8, 0, 9, 0, 10, 0x01, 0x14, 0x05, 0xBB},
	}
	var d boundedVP9Depacketizer
	for i, pkt := range vectors {
		for repeat := range 2 {
			ref := &codecs.VP9Packet{}
			want, wantErr := ref.Unmarshal(pkt)
			out, err := d.Unmarshal(pkt)
			if (err != nil) != (wantErr != nil) {
				t.Fatalf("vecteur %d repeat %d: err=%v, reference=%v", i, repeat, err, wantErr)
			}
			if !bytes.Equal(out, want) {
				t.Fatalf("vecteur %d repeat %d: got=%x want=%x", i, repeat, out, want)
			}
			if len(d.pkt.PDiff) > 3 || len(d.pkt.Width) > 8 || len(d.pkt.Height) > 8 {
				t.Fatalf("vecteur %d: champs VP9 non bornes: pdiff=%d width=%d height=%d",
					i, len(d.pkt.PDiff), len(d.pkt.Width), len(d.pkt.Height))
			}
		}
	}
}

func TestBoundedAV1DepacketizerKeepsLargeFragmentedFrame(t *testing.T) {
	// Une trame fragmentee de plus de 1 Mio ne doit pas etre perdue par la
	// liberation des gros buffers en cours d'assemblage.
	payload := make([]byte, 1200<<10)
	for i := range payload {
		payload[i] = byte(i*29 + 3)
	}
	frame := av1TestOBU(obu.OBUTileGroup, payload, false)
	packets := (&codecs.AV1Payloader{}).Payload(16000, frame)
	if len(packets) < 2 {
		t.Fatalf("paquets insuffisants: %d", len(packets))
	}
	var d boundedAV1Depacketizer
	var total int
	for i, pkt := range packets {
		out, err := d.Unmarshal(pkt)
		if err != nil {
			t.Fatalf("paquet %d: %v", i, err)
		}
		total += len(out)
	}
	if total < len(payload) {
		t.Fatalf("sortie AV1 tronquee: %d < %d", total, len(payload))
	}
	if cap(d.buffer) > av1RetainedBufferMax {
		t.Fatalf("gros buffer AV1 non libere: %d", cap(d.buffer))
	}
	// La sortie geante reste valide jusqu'au prochain appel (contrat synchrone),
	// puis est liberee au debut de l'appel suivant ou au reset.
	if _, err := d.Unmarshal([]byte{0x00, 0x01, 0x30}); err != nil {
		t.Fatalf("paquet suivant: %v", err)
	}
	if cap(d.out) > av1RetainedBufferMax {
		t.Fatalf("gros buffer de sortie AV1 non libere: %d", cap(d.out))
	}
}
