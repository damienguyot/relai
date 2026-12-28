package media

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/pion/rtp/codecs"
)

func bmpHeaderOnly(w, h int32, bpp uint16, offBits uint32) []byte {
	buf := make([]byte, 54)
	copy(buf[0:2], "BM")
	binary.LittleEndian.PutUint32(buf[10:14], offBits)
	binary.LittleEndian.PutUint32(buf[14:18], 40)
	binary.LittleEndian.PutUint32(buf[18:22], uint32(w)) //nolint:gosec // conversion de valeur de fixture de test bornee
	binary.LittleEndian.PutUint32(buf[22:26], uint32(h)) //nolint:gosec // conversion de valeur de fixture de test bornee
	binary.LittleEndian.PutUint16(buf[26:28], 1)
	binary.LittleEndian.PutUint16(buf[28:30], bpp)
	return buf
}

func TestDecodeFrameBMPRejectsHostileHeaders(t *testing.T) {
	cases := []struct {
		name string
		hdr  []byte
	}{
		{"largeur negative", bmpHeaderOnly(-4, 4, 32, 54)},
		{"hauteur min int32", bmpHeaderOnly(4, -2147483648, 32, 54)},
		{"largeur hors borne", bmpHeaderOnly(8193, 1, 32, 54)},
		{"hauteur hors borne", bmpHeaderOnly(1, 8193, 32, 54)},
		{"pixels hors borne", bmpHeaderOnly(7680, 4320, 32, 54)},
		{"multiplication debordante", bmpHeaderOnly(2147483647, 2147483647, 32, 54)},
		{"offBits trop petit", bmpHeaderOnly(2, 2, 32, 20)},
		{"offBits geant", bmpHeaderOnly(2, 2, 32, 1<<30)},
		{"bpp invalide", bmpHeaderOnly(2, 2, 16, 54)},
		{"dib tronque", append([]byte("BM"), make([]byte, 12)...)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			br := bufio.NewReader(bytes.NewReader(tc.hdr))
			var row []byte
			var hdr [bmpHeaderMax]byte
			var dst Frame
			if _, err := decodeFrameBMP(br, &row, &hdr, &dst); err == nil {
				t.Fatalf("BMP hostile accepte: %v", tc.hdr)
			}
			if dst.W != 0 || dst.H != 0 {
				t.Fatalf("dst modifie apres rejet: %+v", dst)
			}
		})
	}
}

func TestDecodeFrameBMPRejectsNilBuffers(t *testing.T) {
	br := bufio.NewReaderSize(bytes.NewReader(buildTestBMP32(1, 1, false, [][][4]byte{{{1, 2, 3, 4}}})), 64)
	if _, err := decodeFrameBMP(br, nil, &[bmpHeaderMax]byte{}, nil); err == nil {
		t.Fatal("rowBuf nil doit etre refuse")
	}
	br.Reset(bytes.NewReader(buildTestBMP32(1, 1, false, [][][4]byte{{{1, 2, 3, 4}}})))
	if _, err := decodeFrameBMP(br, &[]byte{}, nil, nil); err == nil {
		t.Fatal("hdrBuf nil doit etre refuse")
	}
}

func TestFrameBytesBounds(t *testing.T) {
	if _, ok := FrameBytes(0, 1); ok {
		t.Fatal("largeur 0 acceptee")
	}
	if _, ok := FrameBytes(-1, 1); ok {
		t.Fatal("largeur negative acceptee")
	}
	if _, ok := FrameBytes(8193, 1); ok {
		t.Fatal("largeur > 8192 acceptee")
	}
	if _, ok := FrameBytes(7680, 4320); ok {
		t.Fatal("8K (33 Mpx) doit etre refuse")
	}
	if got, ok := FrameBytes(7680, 2160); !ok || got != 7680*2160*4 {
		t.Fatalf("7680x2160 refuse ou taille fausse: %d %v", got, ok)
	}
	if _, ok := FrameBytes(2147483647, 2147483647); ok {
		t.Fatal("debordement accepte")
	}
	if ValidFrame(nil) || ValidFrame(&Frame{W: 2, H: 2, Pix: make([]byte, 15)}) {
		t.Fatal("ValidFrame accepte une trame invalide")
	}
	if !ValidFrame(&Frame{W: 2, H: 2, Pix: make([]byte, 16)}) {
		t.Fatal("ValidFrame refuse une trame valide")
	}
	if ValidFrame(&Frame{W: 0, H: 2, Pix: make([]byte, 16)}) {
		t.Fatal("ValidFrame accepte largeur 0")
	}
}

func TestBoundedH264DepacketizerValidatesAndBounds(t *testing.T) {
	t.Run("NAL simple", func(t *testing.T) {
		var d boundedH264Depacketizer
		out, err := d.Unmarshal([]byte{0x65, 0x88, 0x84})
		if err != nil {
			t.Fatalf("NAL valide refuse: %v", err)
		}
		if !bytes.Equal(out, []byte{0, 0, 0, 1, 0x65, 0x88, 0x84}) {
			t.Fatalf("sortie = %x", out)
		}
	})
	t.Run("FU-A complet", func(t *testing.T) {
		var d boundedH264Depacketizer
		if out, err := d.Unmarshal([]byte{0x7c, 0x85, 0xaa, 0xbb}); err != nil || len(out) != 0 {
			t.Fatalf("start FU-A: out=%x err=%v", out, err)
		}
		if out, err := d.Unmarshal([]byte{0x7c, 0x05, 0xcc}); err != nil || len(out) != 0 {
			t.Fatalf("continuation FU-A: out=%x err=%v", out, err)
		}
		out, err := d.Unmarshal([]byte{0x7c, 0x45, 0xdd})
		if err != nil {
			t.Fatalf("end FU-A: %v", err)
		}
		want := []byte{0, 0, 0, 1, 0x65, 0xaa, 0xbb, 0xcc, 0xdd}
		if !bytes.Equal(out, want) {
			t.Fatalf("FU-A reassemble = %x, attendu %x", out, want)
		}
	})
	t.Run("STAP-A SPS PPS", func(t *testing.T) {
		var d boundedH264Depacketizer
		payload := []byte{0x78, 0x00, 0x02, 0x67, 0x42, 0x00, 0x02, 0x68, 0xce}
		out, err := d.Unmarshal(payload)
		if err != nil {
			t.Fatalf("STAP-A valide refuse: %v", err)
		}
		if !bytes.Contains(out, []byte{0, 0, 0, 1, 0x67, 0x42}) ||
			!bytes.Contains(out, []byte{0, 0, 0, 1, 0x68, 0xce}) {
			t.Fatalf("STAP-A sortie = %x", out)
		}
	})
	t.Run("filler data ignore", func(t *testing.T) {
		var d boundedH264Depacketizer
		for _, p := range [][]byte{
			{0x0c, 0xff, 0xff, 0xff},
			{0x1c, 0x8c, 0xff, 0xff},
			{0x7c, 0x8c, 0xaa}, // FU-A start type 12
			{0x7c, 0x0c, 0xbb}, // continuation type 12
			{0x7c, 0x4c, 0xcc}, // end type 12
		} {
			out, err := d.Unmarshal(p)
			if err != nil || len(out) != 0 {
				t.Fatalf("filler %x: out=%x err=%v", p, out, err)
			}
		}
		out, err := d.Unmarshal([]byte{0x65, 0x88, 0x84})
		if err != nil || !bytes.Equal(out, []byte{0, 0, 0, 1, 0x65, 0x88, 0x84}) {
			t.Fatalf("NAL apres filler: out=%x err=%v", out, err)
		}
	})
	t.Run("types et en-tetes interdits", func(t *testing.T) {
		bad := [][]byte{
			{0xe5, 0x88},             // forbidden_zero_bit
			{0x0d, 0x00},             // type 13 hors liste blanche
			{0x7c},                   // FU-A trop court
			{0x7c, 0x85},             // FU-A sans charge (fragment vide accepte?) -> doit survivre sans panique
			{0x78, 0x00, 0x02, 0x67}, // STAP-A tronque
			{0x78, 0xff, 0xff, 0x65}, // STAP-A taille hors bornes
			{0x1f, 0x00},             // type 31
			{0x00},                   // type 0
		}
		for _, p := range bad {
			var d boundedH264Depacketizer
			_, _ = d.Unmarshal(p) // aucune panique toleree
			// apres un rejet, un NAL valide doit encore passer
			if _, err := d.Unmarshal([]byte{0x65, 0x88}); err != nil {
				t.Fatalf("etat corrompu apres rejet %x: %v", p, err)
			}
		}
	})
	t.Run("borne memoire FU-A", func(t *testing.T) {
		var d boundedH264Depacketizer
		chunk := make([]byte, maxRTPPayloadBytes)
		chunk[0], chunk[1] = 0x7c, 0x85
		if out, err := d.Unmarshal(chunk); err != nil || len(out) != 0 {
			t.Fatalf("start: out=%x err=%v", out, err)
		}
		cont := make([]byte, maxRTPPayloadBytes)
		cont[0], cont[1] = 0x7c, 0x05
		hit := false
		for i := 0; i < 600 && !hit; i++ {
			_, err := d.Unmarshal(cont)
			if err != nil {
				hit = true
				if d.fuActive || d.fuBytes != 0 {
					t.Fatalf("etat FU non nettoye apres depassement: active=%v bytes=%d", d.fuActive, d.fuBytes)
				}
			}
		}
		if !hit {
			t.Fatal("depassement du buffer FU-A non detecte")
		}
		if out, err := d.Unmarshal([]byte{0x65, 0x88}); err != nil || len(out) == 0 {
			t.Fatalf("NAL valide refuse apres reset: %v", err)
		}
	})
}

func TestBoundedAV1DepacketizerBoundsBuffer(t *testing.T) {
	var d boundedAV1Depacketizer
	// Fragment OBU final avec bit Y : le depacketizer Pion conserve la charge.
	frag := []byte{0x40, 0x02, 0x0a, 0x0a}
	if _, err := d.Unmarshal(frag); err != nil {
		t.Fatalf("fragment AV1 simple: %v", err)
	}
	// Paquet de continuation (Z=1) alors que le buffer est deja plein.
	cont := []byte{0xc0, 0x02, 0x0a, 0x0a}
	d.buffered = maxRemoteFrameBytes
	if _, err := d.Unmarshal(cont); err == nil {
		t.Fatal("buffer AV1 au-dela de la borne accepte")
	}
	if d.buffered != 0 {
		t.Fatalf("buffer AV1 non reset: %d", d.buffered)
	}
	if _, err := d.Unmarshal(make([]byte, maxRTPPayloadBytes+1)); err == nil {
		t.Fatal("payload RTP hors borne accepte")
	}
}

func TestIVFAssemblerDropsOversizedFrame(t *testing.T) {
	var out bytes.Buffer
	asm := newIVFFrameAssembler(&codecs.VP8Packet{}, &out, "VP80")
	asm.maxFrame = 64
	// Paquet VP8 simple sans extension : octet d'en-tete VP8 RTP 0x10 (S=1) + charge.
	part := make([]byte, 40)
	part[0] = 0x10
	if err := asm.Push(part, false); err != nil {
		t.Fatal(err)
	}
	if err := asm.Push(part, false); err != nil {
		t.Fatal(err)
	}
	if len(asm.buf) > asm.maxFrame {
		t.Fatalf("buffer assembleur depasse: %d > %d", len(asm.buf), asm.maxFrame)
	}
	if err := asm.Push(part, true); err != nil {
		t.Fatal(err)
	}
	if len(asm.buf) > asm.maxFrame {
		t.Fatalf("buffer assembleur depasse apres marker: %d", len(asm.buf))
	}
}

func TestIVFAssemblerDropsAV1FrameAfterDepacketizerError(t *testing.T) {
	var out bytes.Buffer
	asm := newIVFFrameAssembler(&boundedAV1Depacketizer{}, &out, "AV01")
	// OBU complet (W=1) : le depacketizer Pion produit des octets des le 1er paquet.
	frag := []byte{0x10, 0x22, 0x02, 0x03, 0x01, 0x02}
	if err := asm.Push(frag, false); err != nil {
		t.Fatal(err)
	}
	// Payload trop court : erreur du depacketizer, la trame en cours est jetee.
	if err := asm.Push([]byte{0x00}, false); err != nil {
		t.Fatal(err)
	}
	if !asm.dropFrame || len(asm.buf) != 0 {
		t.Fatalf("etat apres erreur: drop=%v buf=%d", asm.dropFrame, len(asm.buf))
	}
	// Les fragments suivants jusqu'au marqueur sont ignores.
	if err := asm.Push(frag, true); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 || asm.dropFrame {
		t.Fatalf("sortie apres trame abandonnee: len=%d drop=%v", out.Len(), asm.dropFrame)
	}
	// La trame suivante complete est ecrite normalement.
	if err := asm.Push(frag, true); err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 {
		t.Fatal("trame AV1 suivante non ecrite")
	}
}

func FuzzDecodeFrameBMP(f *testing.F) {
	f.Add(buildTestBMP32(2, 2, false, [][][4]byte{{{1, 2, 3, 4}, {5, 6, 7, 8}}, {{9, 10, 11, 12}, {13, 14, 15, 16}}}))
	f.Add(buildTestBMP(2, 2, true, [][][3]byte{{{1, 2, 3}, {4, 5, 6}}, {{7, 8, 9}, {10, 11, 12}}}))
	f.Add(bmpHeaderOnly(7680, 4320, 32, 54))
	f.Fuzz(func(t *testing.T, data []byte) {
		br := bufio.NewReaderSize(bytes.NewReader(data), 128)
		var row []byte
		var hdr [bmpHeaderMax]byte
		var dst Frame
		fr, err := decodeFrameBMP(br, &row, &hdr, &dst)
		if err != nil {
			return
		}
		if !ValidFrame(fr) {
			t.Fatalf("trame invalide acceptee: %+v", fr)
		}
		if len(fr.Pix) > MaxFrameBytes {
			t.Fatalf("Pix hors borne: %d", len(fr.Pix))
		}
	})
}

func FuzzBoundedH264Depacketizer(f *testing.F) {
	f.Add([]byte{0x65, 0x88, 0x84})
	f.Add([]byte{0x7c, 0x85, 0xaa, 0xbb})
	f.Add([]byte{0x78, 0x00, 0x02, 0x67, 0x42, 0x00, 0x02, 0x68, 0xce})
	f.Fuzz(func(t *testing.T, payload []byte) {
		var d boundedH264Depacketizer
		out, err := d.Unmarshal(payload)
		if err != nil {
			return
		}
		if len(out) > maxRemoteFrameBytes+4 {
			t.Fatalf("sortie H264 hors borne: %d", len(out))
		}
		if len(out) > 0 && validateAnnexBNALUs(out) != nil {
			t.Fatalf("sortie H264 non valide: %x", out)
		}
	})
}

// FuzzBoundedH264DepacketizerSequence rejoue plusieurs paquets sur le meme
// depacketizer (prefixe 1 octet = longueur-1, borne 1..64) pour couvrir les
// sequences FU-A start/continuation/end et les paquets malformes intercalés.
func FuzzBoundedH264DepacketizerSequence(f *testing.F) {
	f.Add([]byte{2, 0x65, 0x88, 0x84})
	f.Add([]byte{2, 0x7c, 0x85, 0xaa, 2, 0x7c, 0x05, 0xbb, 2, 0x7c, 0x45, 0xcc})
	f.Add([]byte{2, 0x7c, 0x85, 0xaa, 1, 0x0d, 0x00, 2, 0x7c, 0x05, 0xbb})
	f.Fuzz(func(t *testing.T, data []byte) {
		var d boundedH264Depacketizer
		for len(data) > 0 {
			n := int(data[0])%64 + 1
			data = data[1:]
			if n > len(data) {
				n = len(data)
			}
			if n == 0 {
				return
			}
			payload := data[:n]
			data = data[n:]
			out, err := d.Unmarshal(payload)
			if d.fuBytes < 0 || d.fuBytes > maxRemoteFrameBytes {
				t.Fatalf("fuBytes hors borne: %d", d.fuBytes)
			}
			if err != nil {
				if d.fuActive || d.fuBytes != 0 {
					t.Fatalf("etat FU-A non nettoye apres erreur: active=%v bytes=%d", d.fuActive, d.fuBytes)
				}
				continue
			}
			if len(out) > maxRemoteFrameBytes {
				t.Fatalf("sortie H264 hors borne: %d", len(out))
			}
			if len(out) > 0 && validateAnnexBNALUs(out) != nil {
				t.Fatalf("sortie H264 non valide: %x", out)
			}
		}
		if d.fuActive && (d.fuBytes < 0 || d.fuBytes > maxRemoteFrameBytes) {
			t.Fatalf("etat FU-A final hors borne: %d", d.fuBytes)
		}
	})
}

func FuzzBoundedAV1Depacketizer(f *testing.F) {
	f.Add([]byte{0x40, 0x01})
	f.Add([]byte{0x80, 0x00, 0x01})
	f.Add([]byte{0x08, 0x01, 0x00})
	f.Fuzz(func(t *testing.T, payload []byte) {
		var d boundedAV1Depacketizer
		out, err := d.Unmarshal(payload)
		if err == nil && len(out) > maxRemoteFrameBytes {
			t.Fatalf("sortie AV1 hors borne: %d", len(out))
		}
		if d.buffered > maxRemoteFrameBytes {
			t.Fatalf("buffer AV1 hors borne: %d", d.buffered)
		}
	})
}

func FuzzIVFFrameAssembler(f *testing.F) {
	f.Add([]byte{0x10, 0x00, 0x00}, true)
	f.Add([]byte{0x90, 0x80, 0x00, 0x01}, false)
	f.Fuzz(func(t *testing.T, payload []byte, marker bool) {
		var w bytes.Buffer
		a := newIVFFrameAssembler(&codecs.VP8Packet{}, &w, "VP80")
		_ = a.Push(payload, marker)
		if len(a.buf) > a.maxFrame {
			t.Fatalf("buffer IVF hors borne: %d", len(a.buf))
		}
	})
}

func TestBoundedVP9DepacketizerDoesNotRetainState(t *testing.T) {
	// Chaque paquet VP9 non flexible avec I=1,L=1,F=1,P=1 et P_DIFF unique
	// ne doit pas faire croitre PDiff ni les autres tranches sur un paquet
	// reutilise.
	payload := []byte{0xf0, 0x80, 0x01, 0x28, 0x00, 0x02, 0xaa}
	d := &boundedVP9Depacketizer{}
	for i := range 1000 {
		out, err := d.Unmarshal(payload)
		if err != nil {
			t.Fatalf("paquet %d: %v", i, err)
		}
		if len(out) == 0 || out[len(out)-1] != 0xaa {
			t.Fatalf("payload vide ou altere au paquet %d: %v", i, out)
		}
	}
	if len(d.pkt.PDiff) > 3 {
		t.Fatalf("PDiff non borne: %d", len(d.pkt.PDiff))
	}
}

func FuzzReadIVFFrames(f *testing.F) {
	f.Add([]byte("DKIF"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_ = readIVFFrames(bytes.NewReader(data), func([]byte) error { return nil })
	})
}
