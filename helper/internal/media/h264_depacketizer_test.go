package media

import (
	"bytes"
	"math/rand"
	"testing"

	"github.com/pion/rtp/codecs"
)

// TestBoundedH264DepacketizerRoundTripsPayloader verifie que l'assembleur a
// buffers reutilisables restitue exactement le flux Annex-B produit par le
// payloader Pion (NAL simples, STAP-A SPS/PPS et FU-A de tailles variables).
func TestBoundedH264DepacketizerRoundTripsPayloader(t *testing.T) {
	rng := rand.New(rand.NewSource(424242)) //nolint:gosec // RNG deterministe de test, pas un usage cryptographique
	for iter := range 300 {
		mtu := uint16(64 + rng.Intn(1300)) //nolint:gosec // conversion de valeur de fixture de test bornee
		nalBytes := func(header byte, n int) []byte {
			nal := make([]byte, n)
			nal[0] = header
			for i := 1; i < n; i++ {
				// Pas d'octet nul : evite les start codes embarques dans les NAL.
				nal[i] = byte(1 + rng.Intn(255)) //nolint:gosec // conversion de valeur de fixture de test bornee
			}
			return nal
		}
		sps := nalBytes(0x67, 4+rng.Intn(24))
		pps := nalBytes(0x68, 4+rng.Intn(24))
		sliceLen := 1 + rng.Intn(int(mtu)*5)
		slice := nalBytes(0x65, sliceLen)
		var annexB []byte
		for _, nal := range [][]byte{sps, pps, slice} {
			annexB = append(annexB, 0, 0, 0, 1)
			annexB = append(annexB, nal...)
		}
		payloads := (&codecs.H264Payloader{}).Payload(mtu, annexB)
		var d boundedH264Depacketizer
		var got []byte
		for _, p := range payloads {
			out, err := d.Unmarshal(p)
			if err != nil {
				t.Fatalf("iter %d mtu=%d payload %x: %v", iter, mtu, p[:min(len(p), 8)], err)
			}
			got = append(got, out...)
		}
		if !bytes.Equal(got, annexB) {
			t.Fatalf("iter %d mtu=%d: NAL reconstruit different (len %d != %d)", iter, mtu, len(got), len(annexB))
		}
	}
}

func TestBoundedH264DepacketizerEdgeCases(t *testing.T) {
	// Un nouveau start sans end jette le fragment incomplet ; un paquet
	// FU-A de moins de 3 octets est rejete.
	var d boundedH264Depacketizer
	if _, err := d.Unmarshal([]byte{0x7c, 0x85}); err == nil {
		t.Fatal("FU-A de 2 octets accepte")
	}
	if out, err := d.Unmarshal([]byte{0x7c, 0x85, 0xaa}); err != nil || len(out) != 0 {
		t.Fatalf("start: out=%x err=%v", out, err)
	}
	if out, err := d.Unmarshal([]byte{0x7c, 0x05, 0xbb}); err != nil || len(out) != 0 {
		t.Fatalf("continuation: out=%x err=%v", out, err)
	}
	out, err := d.Unmarshal([]byte{0x7c, 0x45, 0xcc})
	if err != nil || !bytes.Equal(out, []byte{0, 0, 0, 1, 0x65, 0xaa, 0xbb, 0xcc}) {
		t.Fatalf("end: out=%x err=%v", out, err)
	}
	// Un nouveau start sans end precedent jette le fragment incomplet.
	if _, err := d.Unmarshal([]byte{0x7c, 0x85, 0xaa}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Unmarshal([]byte{0x7c, 0x85, 0xbb}); err != nil {
		t.Fatal(err)
	}
	out, err = d.Unmarshal([]byte{0x7c, 0x45, 0xcc})
	if err != nil || !bytes.Equal(out, []byte{0, 0, 0, 1, 0x65, 0xbb, 0xcc}) {
		t.Fatalf("start->start: out=%x err=%v", out, err)
	}
	// Start codes embarques (4 octets ou 3 octets) : toujours rejetes, car un
	// decodeur Annex-B les interpreterait comme de nouveaux NAL.
	bad := []byte{0x65, 0xff, 0x00, 0x00, 0x00, 0x01, 0x81}
	if _, err := d.Unmarshal(bad); err == nil {
		t.Fatal("start code 4 octets embarque accepte")
	}
	ok := []byte{0x65, 0xff, 0x00, 0x00, 0x00, 0x01, 0x68, 0x02}
	if _, err = d.Unmarshal(ok); err == nil {
		t.Fatal("start code 4 octets embarque avec NAL valide accepte")
	}
	bad3 := []byte{0x65, 0xff, 0x00, 0x00, 0x01, 0x81}
	if _, err = d.Unmarshal(bad3); err == nil {
		t.Fatal("start code 3 octets embarque accepte")
	}
}

func TestBoundedH264DepacketizerSkipsFillerInSTAP(t *testing.T) {
	var d boundedH264Depacketizer
	// STAP-A : filler (type 12) puis SPS (0x67) valide.
	payload := []byte{0x78, 0x00, 0x03, 0x0c, 0xff, 0xff, 0x00, 0x04, 0x67, 0x42, 0x00, 0x1f}
	out, err := d.Unmarshal(payload)
	if err != nil {
		t.Fatalf("STAP-A filler+SPS refuse: %v", err)
	}
	want := []byte{0, 0, 0, 1, 0x67, 0x42, 0x00, 0x1f}
	if !bytes.Equal(out, want) {
		t.Fatalf("STAP-A filler+SPS = %x, attendu %x", out, want)
	}
	// STAP-A uniquement filler : ignore sans erreur, comme le NAL simple 12.
	out, err = d.Unmarshal([]byte{0x78, 0x00, 0x03, 0x0c, 0xff, 0xff})
	if err != nil || len(out) != 0 {
		t.Fatalf("STAP-A filler seul: out=%x err=%v", out, err)
	}
	// Start code 3 octets dans un NAL de STAP-A : rejete.
	bad := []byte{0x78, 0x00, 0x05, 0x67, 0x00, 0x00, 0x01, 0x81}
	if _, err := d.Unmarshal(bad); err == nil {
		t.Fatal("STAP-A avec start code 3 octets accepte")
	}
}

func TestBoundedH264DepacketizerRejectsStartCodeInFUA(t *testing.T) {
	var d boundedH264Depacketizer
	if _, err := d.Unmarshal([]byte{0x7c, 0x85, 0xaa, 0x00}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Unmarshal([]byte{0x7c, 0x05, 0x00}); err != nil {
		t.Fatal(err)
	}
	// Le start code 3 octets est reconstitue a travers la frontiere des fragments.
	out, err := d.Unmarshal([]byte{0x7c, 0x45, 0x01, 0x81})
	if err == nil || len(out) != 0 {
		t.Fatalf("FU-A avec start code 3 octets accepte: out=%x err=%v", out, err)
	}
}

func TestBoundedH264DepacketizerReleasesLargeFUBuffer(t *testing.T) {
	var d boundedH264Depacketizer
	const chunkSize = 16000
	chunk := make([]byte, chunkSize)
	for i := range chunk {
		chunk[i] = 0xaa
	}
	chunk[0] = 0x7c
	chunk[1] = 0x85 // start FU-A type 5
	if out, err := d.Unmarshal(chunk); err != nil || len(out) != 0 {
		t.Fatalf("start: out=%x err=%v", out, err)
	}
	chunk[1] = 0x05
	for i := range 68 {
		if out, err := d.Unmarshal(chunk); err != nil || len(out) != 0 {
			t.Fatalf("continuation %d: out=%x err=%v", i, out, err)
		}
	}
	chunk[1] = 0x45 // end
	out, err := d.Unmarshal(chunk)
	if err != nil || len(out) <= h264RetainedBufferMax {
		t.Fatalf("end: len=%d err=%v, attendu > %d", len(out), err, h264RetainedBufferMax)
	}
	if cap(d.fuBuf) <= h264RetainedBufferMax {
		t.Fatalf("capacite FU-A = %d, attendu > %d", cap(d.fuBuf), h264RetainedBufferMax)
	}
	// Le paquet suivant (NAL simple) reinitialise l'etat et libere le gros buffer.
	if _, err := d.Unmarshal([]byte{0x65, 0x88}); err != nil {
		t.Fatalf("NAL apres grosse trame: %v", err)
	}
	if d.fuBuf != nil || cap(d.fuBuf) != 0 {
		t.Fatalf("gros buffer FU-A conserve apres reset: len=%d cap=%d", len(d.fuBuf), cap(d.fuBuf))
	}
}

func TestBoundedH264DepacketizerResetsFUOnMalformedPacket(t *testing.T) {
	var d boundedH264Depacketizer
	for _, bad := range [][]byte{
		{0x0d, 0x00}, // NAL simple de type interdit
		{0x78, 0x00}, // STAP-A trop court
	} {
		if _, err := d.Unmarshal([]byte{0x7c, 0x81, 0xaa}); err != nil {
			t.Fatalf("start FU-A: %v", err)
		}
		if _, err := d.Unmarshal(bad); err == nil {
			t.Fatalf("paquet malforme %x accepte", bad)
		}
		if d.fuActive || d.fuBytes != 0 {
			t.Fatalf("etat FU-A conserve apres %x: active=%v bytes=%d", bad, d.fuActive, d.fuBytes)
		}
		if _, err := d.Unmarshal([]byte{0x7c, 0x01, 0xbb}); err == nil {
			t.Fatalf("continuation acceptee apres reset (paquet %x)", bad)
		}
	}
}
