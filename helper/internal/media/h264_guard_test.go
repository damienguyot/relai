package media

import (
	"bytes"
	"testing"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
)

func h264TestSPS() []byte    { return []byte{0x67, 0x42, 0x00, 0x1f} }
func h264TestPPS() []byte    { return []byte{0x68, 0xce, 0x3c, 0x80} }
func h264TestIDR() []byte    { return []byte{0x65, 0x88, 0x84, 0x00} }
func h264TestNonIDR() []byte { return []byte{0x41, 0x9a, 0x00} }

func h264TestFUA(start, end bool, frag byte) []byte {
	fu := frag
	if start {
		fu |= 0x80
	}
	if end {
		fu |= 0x40
	}
	return []byte{0x7c, fu, 0xaa, 0xbb}
}

func h264TestSTAPA(nals ...[]byte) []byte {
	out := []byte{0x78}
	for _, nal := range nals {
		out = append(out, byte(len(nal)>>8), byte(len(nal))) //nolint:gosec // conversion de valeur de fixture de test bornee
		out = append(out, nal...)
	}
	return out
}

func guardTestPacket(ts uint32, marker bool, payload []byte) *rtp.Packet {
	return &rtp.Packet{Header: rtp.Header{Version: 2, Timestamp: ts, Marker: marker}, Payload: payload}
}

func TestClassifyH264Payload(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		want h264PayloadClass
	}{
		{"vide", nil, h264ClassOther},
		{"forbidden", []byte{0xe5, 0x00}, h264ClassOther},
		{"sps", h264TestSPS(), h264ClassParam},
		{"pps", h264TestPPS(), h264ClassParam},
		{"idr", h264TestIDR(), h264ClassKeyStart},
		{"non-idr", h264TestNonIDR(), h264ClassOther},
		{"fua idr start", h264TestFUA(true, false, 5), h264ClassKeyStart},
		{"fua idr continue", h264TestFUA(false, true, 5), h264ClassKeyPart},
		{"fua non-idr start", h264TestFUA(true, false, 1), h264ClassOther},
		{"fua sps start", h264TestFUA(true, true, 7), h264ClassParam},
		{"fua sps continuation", h264TestFUA(false, true, 7), h264ClassOther},
		{"stap-a parametres", h264TestSTAPA(h264TestSPS(), h264TestPPS()), h264ClassParam},
		{"stap-a idr", h264TestSTAPA(h264TestSPS(), h264TestPPS(), h264TestIDR()), h264ClassKeyStart},
		{"stap-a non-idr", h264TestSTAPA(h264TestSPS(), h264TestNonIDR()), h264ClassOther},
		{"stap-a tronque", []byte{0x78, 0x00, 0x10, 0x65}, h264ClassOther},
		{"stap-a taille nulle", []byte{0x78, 0x00, 0x00}, h264ClassOther},
		{"fua tronque", []byte{0x7c, 0x85}, h264ClassOther},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyH264Payload(tc.in); got != tc.want {
				t.Fatalf("classe=%v, attendu %v", got, tc.want)
			}
		})
	}
}

func TestH264ViewGuardWaitsForKeyframe(t *testing.T) {
	g := newH264ViewGuard()
	if !g.NeedsKeyframe() {
		t.Fatal("le guard doit attendre une IDR au depart")
	}
	if !g.Admit(guardTestPacket(100, true, h264TestSPS())) || !g.NeedsKeyframe() {
		t.Fatal("SPS doit etre transmis sans lever l'attente d'IDR")
	}
	if g.Admit(guardTestPacket(100, true, h264TestNonIDR())) {
		t.Fatal("trame P transmise avant la premiere IDR")
	}
	if !g.Admit(guardTestPacket(200, false, h264TestFUA(true, false, 5))) || g.NeedsKeyframe() {
		t.Fatal("debut FU-A IDR doit etre accepte et lever l'attente")
	}
	if !g.Admit(guardTestPacket(200, true, h264TestFUA(false, true, 5))) {
		t.Fatal("suite FU-A IDR refusee")
	}
}

func TestH264ViewGuardGapBetweenFrames(t *testing.T) {
	g := newH264ViewGuard()
	if !g.Admit(guardTestPacket(100, true, h264TestIDR())) {
		t.Fatal("IDR initial refusee")
	}
	gap := guardTestPacket(200, true, h264TestNonIDR())
	g.GapBefore(gap)
	if !g.NeedsKeyframe() {
		t.Fatal("gap doit redemander une IDR")
	}
	if g.Admit(gap) {
		t.Fatal("trame P suivant un gap transmise")
	}
	if g.Admit(guardTestPacket(300, true, h264TestNonIDR())) {
		t.Fatal("trame P suivante transmise avant IDR")
	}
	if !g.Admit(guardTestPacket(400, true, h264TestIDR())) || g.NeedsKeyframe() {
		t.Fatal("IDR de reprise refusee")
	}
}

func TestH264ViewGuardGapMidFrame(t *testing.T) {
	g := newH264ViewGuard()
	if !g.Admit(guardTestPacket(100, true, h264TestIDR())) {
		t.Fatal("IDR initiale refusee")
	}
	if !g.Admit(guardTestPacket(200, false, h264TestNonIDR())) {
		t.Fatal("debut de trame P refuse")
	}
	cont := guardTestPacket(200, true, h264TestFUA(false, true, 1))
	g.GapBefore(cont)
	if g.Admit(cont) {
		t.Fatal("fin de trame coupee transmise")
	}
	if !g.NeedsKeyframe() {
		t.Fatal("gap intra-image doit attendre une IDR")
	}
	if g.Admit(guardTestPacket(300, true, h264TestNonIDR())) {
		t.Fatal("trame P suivante transmise")
	}
	if !g.Admit(guardTestPacket(400, true, h264TestIDR())) {
		t.Fatal("IDR de reprise refusee")
	}
}

func TestH264ViewGuardDepacketizeError(t *testing.T) {
	g := newH264ViewGuard()
	if !g.Admit(guardTestPacket(100, true, h264TestIDR())) {
		t.Fatal("IDR initiale refusee")
	}
	bad := guardTestPacket(200, false, h264TestNonIDR())
	g.OnDepacketizeError(bad)
	if !g.NeedsKeyframe() {
		t.Fatal("erreur depacketizer doit attendre une IDR")
	}
	if g.Admit(guardTestPacket(200, true, h264TestNonIDR())) {
		t.Fatal("fin de trame en erreur transmise")
	}
	if g.Admit(guardTestPacket(300, true, h264TestNonIDR())) {
		t.Fatal("trame P transmise apres erreur")
	}
	if !g.Admit(guardTestPacket(400, true, h264TestIDR())) {
		t.Fatal("IDR de reprise refusee apres erreur")
	}
}

// Simule un paquet RTP inverse dans une image H264 fragmentee en FU-A :
// le buffer de reordonnancement doit restituer les fragments dans l'ordre et
// le depacketizer doit reconstruire exactement le NAL d'origine.
func TestH264ReorderRecoversOutOfOrderFUA(t *testing.T) {
	nal := make([]byte, 4000)
	nal[0] = 0x65
	for i := 1; i < len(nal); i++ {
		nal[i] = byte(i * 31) //nolint:gosec // conversion de valeur de fixture de test bornee
	}
	annexB := append([]byte{0x00, 0x00, 0x00, 0x01}, nal...)
	payloads := (&codecs.H264Payloader{}).Payload(1200, annexB)
	if len(payloads) < 4 {
		t.Fatalf("fragments=%d, attendu >= 4", len(payloads))
	}

	order := make([]int, 0, len(payloads))
	order = append(order, 1, 0) // paire inversee
	for i := 2; i < len(payloads); i++ {
		order = append(order, i)
	}
	base := time.Unix(1000, 0)
	b := newRTPReorderBuffer(64, 1<<20, 250*time.Millisecond)
	g := newH264ViewGuard()
	var depack boundedH264Depacketizer
	// Paquet d'amorcage (SPS) pour etablir la sequence attendue avant la paire inversee.
	warm := &rtp.Packet{
		Header:  rtp.Header{Version: 2, SequenceNumber: 99, Timestamp: 8000, Marker: true},
		Payload: h264TestSPS(),
	}
	for _, d := range b.Push(warm, base) {
		if !g.Admit(d.Packet) {
			t.Fatal("SPS d'amorcage rejete")
		}
	}
	var gotNal []byte
	for step, idx := range order {
		pkt := &rtp.Packet{
			Header: rtp.Header{
				Version:        2,
				SequenceNumber: uint16(100 + idx), //nolint:gosec // conversion de valeur de fixture de test bornee
				Timestamp:      9000,
				Marker:         idx == len(payloads)-1,
			},
			Payload: payloads[idx],
		}
		for _, d := range b.Push(pkt, base.Add(time.Duration(step)*time.Millisecond)) {
			if d.GapBefore {
				t.Fatalf("gap inattendu sur fragment %d", d.Packet.SequenceNumber)
			}
			if !g.Admit(d.Packet) {
				t.Fatalf("fragment %d rejete par le guard", d.Packet.SequenceNumber)
			}
			out, err := depack.Unmarshal(d.Packet.Payload)
			if err != nil {
				t.Fatalf("depacketizer fragment %d: %v", d.Packet.SequenceNumber, err)
			}
			if len(out) > 0 {
				gotNal = append(gotNal, out...)
			}
		}
	}
	if len(gotNal) == 0 {
		t.Fatal("aucun NAL reconstruit")
	}
	if !bytes.Equal(gotNal, annexB) {
		t.Fatalf("NAL reconstruit different (len=%d, attendu %d)", len(gotNal), len(annexB))
	}
}
