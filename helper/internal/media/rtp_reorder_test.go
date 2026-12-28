package media

import (
	"testing"
	"time"

	"github.com/pion/rtp"
)

func reorderTestPacket(seq uint16, ts uint32, marker bool, payload string) *rtp.Packet {
	return &rtp.Packet{
		Header:  rtp.Header{Version: 2, SequenceNumber: seq, Timestamp: ts, Marker: marker},
		Payload: []byte(payload),
	}
}

func reorderSeqs(out []orderedVideoPacket) []uint16 {
	seqs := make([]uint16, len(out))
	for i, d := range out {
		seqs[i] = d.Packet.SequenceNumber
	}
	return seqs
}

func equalSeqs(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] { //nolint:gosec // tableaux de meme longueur verifies avant la boucle
			return false
		}
	}
	return true
}

func TestRTPReorderBufferInOrder(t *testing.T) {
	b := newRTPReorderBuffer(8, 1<<20, 250*time.Millisecond)
	base := time.Unix(1000, 0)
	for i := range 5 {
		out := b.Push(reorderTestPacket(uint16(i), uint32(i*3000), i == 4, "data"), base.Add(time.Duration(i)*time.Millisecond))
		if len(out) != 1 || out[0].Packet.SequenceNumber != uint16(i) || out[0].GapBefore {
			t.Fatalf("paquet %d: out=%+v", i, reorderSeqs(out))
		}
	}
	if _, ok := b.Deadline(); ok {
		t.Fatal("aucune echeance attendue en flux ordonne")
	}
}

func TestRTPReorderBufferReordersWithinWindow(t *testing.T) {
	b := newRTPReorderBuffer(8, 1<<20, 250*time.Millisecond)
	base := time.Unix(1000, 0)
	out := b.Push(reorderTestPacket(10, 1, false, "a"), base)
	if len(out) != 1 || out[0].Packet.SequenceNumber != 10 {
		t.Fatalf("seq 10: %v", reorderSeqs(out))
	}
	if out := b.Push(reorderTestPacket(12, 2, false, "c"), base.Add(time.Millisecond)); len(out) != 0 {
		t.Fatalf("seq 12 livre trop tot: %v", reorderSeqs(out))
	}
	dl, ok := b.Deadline()
	if !ok || !dl.Equal(base.Add(time.Millisecond+250*time.Millisecond)) {
		t.Fatalf("echeance=%v ok=%v", dl, ok)
	}
	out = b.Push(reorderTestPacket(11, 2, false, "b"), base.Add(10*time.Millisecond))
	if got := reorderSeqs(out); !equalSeqs(got, []uint16{11, 12}) {
		t.Fatalf("seqs=%v, attendu [11 12]", got)
	}
	for i, d := range out {
		if d.GapBefore {
			t.Fatalf("paquet %d marque GapBefore apres recuperation", i)
		}
	}
	if _, ok := b.Deadline(); ok {
		t.Fatal("echeance non effacee apres comblement du trou")
	}
}

func TestRTPReorderBufferTimeoutEmitsSortedWithGap(t *testing.T) {
	b := newRTPReorderBuffer(8, 1<<20, 250*time.Millisecond)
	base := time.Unix(1000, 0)
	out := b.Push(reorderTestPacket(10, 1, false, "a"), base)
	if len(out) != 1 {
		t.Fatalf("seq 10: %v", reorderSeqs(out))
	}
	if out := b.Push(reorderTestPacket(12, 2, false, "c"), base.Add(time.Millisecond)); len(out) != 0 {
		t.Fatalf("seq 12 livre trop tot")
	}
	if out := b.Push(reorderTestPacket(14, 3, true, "e"), base.Add(2*time.Millisecond)); len(out) != 0 {
		t.Fatalf("seq 14 livre trop tot")
	}
	if out := b.Poll(base.Add(250 * time.Millisecond)); len(out) != 0 {
		t.Fatalf("expire avant delai: %v", reorderSeqs(out))
	}
	out = b.Poll(base.Add(251 * time.Millisecond))
	if got := reorderSeqs(out); !equalSeqs(got, []uint16{12, 14}) {
		t.Fatalf("seqs=%v, attendu [12 14]", got)
	}
	if !out[0].GapBefore || out[1].GapBefore {
		t.Fatalf("GapBefore=%v,%v attendu true,false", out[0].GapBefore, out[1].GapBefore)
	}
	if _, ok := b.Deadline(); ok {
		t.Fatal("echeance restante apres expiration")
	}
	if out := b.Push(reorderTestPacket(11, 2, false, "b"), base.Add(260*time.Millisecond)); len(out) != 0 {
		t.Fatalf("paquet tardif accepte: %v", reorderSeqs(out))
	}
	out = b.Push(reorderTestPacket(15, 4, true, "f"), base.Add(270*time.Millisecond))
	if got := reorderSeqs(out); !equalSeqs(got, []uint16{15}) || out[0].GapBefore {
		t.Fatalf("apres trou: seqs=%v gap=%v", got, out[0].GapBefore)
	}
}

func TestRTPReorderBufferSequenceWrap(t *testing.T) {
	b := newRTPReorderBuffer(8, 1<<20, 250*time.Millisecond)
	base := time.Unix(1000, 0)
	out := b.Push(reorderTestPacket(65534, 1, false, "a"), base)
	if len(out) != 1 || out[0].Packet.SequenceNumber != 65534 {
		t.Fatalf("65534: %v", reorderSeqs(out))
	}
	if out := b.Push(reorderTestPacket(0, 2, false, "c"), base.Add(time.Millisecond)); len(out) != 0 {
		t.Fatalf("0 livre trop tot")
	}
	out = b.Push(reorderTestPacket(65535, 2, true, "b"), base.Add(2*time.Millisecond))
	if got := reorderSeqs(out); !equalSeqs(got, []uint16{65535, 0}) {
		t.Fatalf("seqs=%v, attendu [65535 0]", got)
	}
	if out[0].GapBefore || out[1].GapBefore {
		t.Fatalf("wrap marque GapBefore: %v", out)
	}
}

func TestRTPReorderBufferDropsDuplicatesAndLate(t *testing.T) {
	b := newRTPReorderBuffer(8, 1<<20, 250*time.Millisecond)
	base := time.Unix(1000, 0)
	if out := b.Push(reorderTestPacket(5, 1, false, "a"), base); len(out) != 1 {
		t.Fatalf("seq 5: %v", reorderSeqs(out))
	}
	if out := b.Push(reorderTestPacket(4, 0, false, "old"), base); len(out) != 0 {
		t.Fatalf("paquet anterieur accepte: %v", reorderSeqs(out))
	}
	if out := b.Push(reorderTestPacket(5, 1, false, "dup"), base); len(out) != 0 {
		t.Fatalf("doublon accepte: %v", reorderSeqs(out))
	}
	if out := b.Push(reorderTestPacket(7, 2, false, "c"), base.Add(time.Millisecond)); len(out) != 0 {
		t.Fatalf("seq 7 livre trop tot")
	}
	if out := b.Push(reorderTestPacket(7, 2, false, "dup"), base.Add(2*time.Millisecond)); len(out) != 0 {
		t.Fatalf("doublon futur accepte: %v", reorderSeqs(out))
	}
	if out := b.Push(reorderTestPacket(6, 2, true, "b"), base.Add(3*time.Millisecond)); !equalSeqs(reorderSeqs(out), []uint16{6, 7}) {
		t.Fatalf("seqs=%v, attendu [6 7]", reorderSeqs(out))
	}
}

func TestRTPReorderBufferBounds(t *testing.T) {
	t.Run("paquets", func(t *testing.T) {
		b := newRTPReorderBuffer(2, 1<<20, 250*time.Millisecond)
		base := time.Unix(1000, 0)
		if out := b.Push(reorderTestPacket(10, 1, false, "a"), base); len(out) != 1 {
			t.Fatalf("seq 10: %v", reorderSeqs(out))
		}
		if out := b.Push(reorderTestPacket(12, 2, false, "c"), base.Add(time.Millisecond)); len(out) != 0 {
			t.Fatalf("seq 12 livre trop tot")
		}
		if out := b.Push(reorderTestPacket(13, 3, false, "d"), base.Add(2*time.Millisecond)); len(out) != 0 {
			t.Fatalf("seq 13 livre trop tot")
		}
		out := b.Push(reorderTestPacket(14, 4, true, "e"), base.Add(3*time.Millisecond))
		if got := reorderSeqs(out); !equalSeqs(got, []uint16{14}) || !out[0].GapBefore {
			t.Fatalf("saturation: seqs=%v gap=%v", got, out[0].GapBefore)
		}
		if _, ok := b.Deadline(); ok {
			t.Fatal("echeance restante apres saturation")
		}
		if out := b.Push(reorderTestPacket(12, 2, false, "c"), base.Add(4*time.Millisecond)); len(out) != 0 {
			t.Fatalf("paquet retenu livre apres saturation: %v", reorderSeqs(out))
		}
	})
	t.Run("octets", func(t *testing.T) {
		b := newRTPReorderBuffer(100, 4, 250*time.Millisecond)
		base := time.Unix(1000, 0)
		if out := b.Push(reorderTestPacket(10, 1, false, "a"), base); len(out) != 1 {
			t.Fatalf("seq 10: %v", reorderSeqs(out))
		}
		out := b.Push(reorderTestPacket(12, 2, true, "payload"), base.Add(time.Millisecond))
		if got := reorderSeqs(out); !equalSeqs(got, []uint16{12}) || !out[0].GapBefore {
			t.Fatalf("saturation octets: seqs=%v gap=%v", got, out[0].GapBefore)
		}
	})
}

func TestRTPReorderBufferHighBitrateRecoversRetransmit(t *testing.T) {
	// 19 Mb/s (debit TS6 observe) : ~600 paquets de 1200 octets en 300 ms.
	// Un paquet manquant doit rester en attente jusqu'au RTX (retour ~200 ms)
	// sans saturer la fenetre ni produire de discontinuite.
	b := newRTPReorderBuffer(viewRTPReorderPackets, viewRTPReorderBytes, viewRTPReorderDelay)
	if b.maxPackets <= 256 {
		t.Fatalf("fenetre paquets=%d trop petite pour un flux haut debit", b.maxPackets)
	}
	base := time.Unix(1000, 0)
	if out := b.Push(reorderTestPacket(1, 1, false, "start"), base); len(out) != 1 {
		t.Fatalf("seq 1: %v", reorderSeqs(out))
	}
	// Sequence 2 perdue ; les 600 suivantes arrivent en 200 ms.
	for i := range 600 {
		seq := uint16(3 + i)
		now := base.Add(time.Duration(i) * 200 * time.Millisecond / 600)
		out := b.Push(reorderTestPacket(seq, 2+uint32(i/20), false, "video"), now)
		if len(out) != 0 {
			t.Fatalf("sortie avant RTX au paquet %d (seq %d): %v", i, seq, reorderSeqs(out))
		}
		if now.Before(base.Add(viewRTPReorderDelay)) {
			if _, ok := b.Deadline(); !ok {
				t.Fatal("echeance de reordonnancement absente")
			}
		}
	}
	// Le RTX de la sequence 2 arrive a ~220 ms : tout sort dans l'ordre.
	out := b.Push(reorderTestPacket(2, 2, false, "rtx"), base.Add(220*time.Millisecond))
	if len(out) != 601 || out[0].Packet.SequenceNumber != 2 || out[len(out)-1].Packet.SequenceNumber != 602 {
		t.Fatalf("sortie RTX=%d, attendu 601", len(out))
	}
	for i, d := range out {
		if d.GapBefore {
			t.Fatalf("GapBefore inattendu a l'index %d", i)
		}
		if d.Packet.SequenceNumber != uint16(2+i) {
			t.Fatalf("ordre casse a l'index %d: seq=%d", i, d.Packet.SequenceNumber)
		}
	}
	if b.Lost() != 0 {
		t.Fatalf("pertes comptees apres RTX: %d", b.Lost())
	}
}

func TestRTPReorderBufferLostCount(t *testing.T) {
	b := newRTPReorderBuffer(8, 1<<20, 250*time.Millisecond)
	base := time.Unix(1000, 0)
	b.Push(reorderTestPacket(10, 1, false, "a"), base)
	b.Push(reorderTestPacket(12, 2, false, "c"), base.Add(time.Millisecond))
	b.Push(reorderTestPacket(14, 3, true, "e"), base.Add(2*time.Millisecond))
	if got := b.Lost(); got != 0 {
		t.Fatalf("pertes avant expiration = %d", got)
	}
	out := b.Poll(base.Add(260 * time.Millisecond))
	if len(out) != 2 || b.Lost() != 2 {
		t.Fatalf("out=%d lost=%d, attendu 2 et 2", len(out), b.Lost())
	}

	b2 := newRTPReorderBuffer(8, 1<<20, 250*time.Millisecond)
	b2.Push(reorderTestPacket(1, 1, false, "a"), base)
	b2.Push(reorderTestPacket(3, 2, true, "c"), base.Add(time.Millisecond))
	b2.Push(reorderTestPacket(2, 2, true, "b"), base.Add(2*time.Millisecond))
	if b2.Lost() != 0 {
		t.Fatalf("trou comble compte comme perte: %d", b2.Lost())
	}
}

func TestRTPReorderBufferKeepsDeadlineAcrossDrain(t *testing.T) {
	b := newRTPReorderBuffer(8, 1<<20, 250*time.Millisecond)
	base := time.Unix(1000, 0)
	if out := b.Push(reorderTestPacket(1, 1, false, "a"), base); len(out) != 1 {
		t.Fatalf("seq 1 = %v", reorderSeqs(out))
	}
	b.Push(reorderTestPacket(4, 1, false, "d"), base.Add(10*time.Millisecond))
	wantDeadline := base.Add(10*time.Millisecond + 250*time.Millisecond)
	if dl, ok := b.Deadline(); !ok || !dl.Equal(wantDeadline) {
		t.Fatalf("deadline initiale = %v (ok=%v), attendu %v", dl, ok, wantDeadline)
	}
	// Combler le premier trou laisse un second trou (seq 3) derriere seq 4 :
	// l'echeance ne doit pas etre repoussee a now+250ms.
	b.Push(reorderTestPacket(2, 1, false, "b"), base.Add(100*time.Millisecond))
	if dl, ok := b.Deadline(); !ok || !dl.Equal(wantDeadline) {
		t.Fatalf("deadline apres drain = %v (ok=%v), attendu %v", dl, ok, wantDeadline)
	}
	if out := b.Poll(base.Add(200 * time.Millisecond)); len(out) != 0 {
		t.Fatalf("Poll avant echeance a livre %v", reorderSeqs(out))
	}
	out := b.Poll(base.Add(260 * time.Millisecond))
	if len(out) != 1 || out[0].Packet.SequenceNumber != 4 || !out[0].GapBefore {
		t.Fatalf("Poll apres echeance = %+v", out)
	}
}

func TestRTPReorderBufferPollIntoClearsScratch(t *testing.T) {
	b := newRTPReorderBuffer(8, 1<<20, 250*time.Millisecond)
	base := time.Unix(1000, 0)
	b.Push(reorderTestPacket(1, 1, false, "a"), base)
	b.Push(reorderTestPacket(3, 1, true, "c"), base.Add(time.Millisecond))
	b.Push(reorderTestPacket(4, 1, false, "d"), base.Add(2*time.Millisecond))
	out := b.PollInto(base.Add(300*time.Millisecond), nil)
	if len(out) != 2 {
		t.Fatalf("PollInto = %v, attendu 2 paquets", reorderSeqs(out))
	}
	if cap(b.scratch) == 0 {
		t.Fatal("scratch non alloue")
	}
	for i, p := range b.scratch[:cap(b.scratch)] {
		if p != nil {
			t.Fatalf("scratch[%d] retient encore un paquet apres livraison", i)
		}
	}
}

func TestRTPReorderBufferIgnoresNil(t *testing.T) {
	b := newRTPReorderBuffer(8, 1<<20, 250*time.Millisecond)
	if out := b.Push(nil, time.Now()); len(out) != 0 {
		t.Fatalf("nil livre: %v", reorderSeqs(out))
	}
}

// FuzzRTPReorderBufferBounds verifie que les bornes memoire tiennent et que
// chaque Push/Poll reste borne en sortie pour des sequences arbitraires.
func FuzzRTPReorderBufferBounds(f *testing.F) {
	f.Add([]byte{10, 11, 12, 13}, byte(0))
	f.Add([]byte{255, 0, 1, 2, 0, 255}, byte(1))
	f.Add([]byte{7, 9, 5, 9, 8, 7, 6}, byte(15))
	f.Fuzz(func(t *testing.T, data []byte, mode byte) {
		if len(data) > 4096 {
			data = data[:4096]
		}
		const maxPackets = 8
		const maxBytes = 256
		b := newRTPReorderBuffer(maxPackets, maxBytes, 10*time.Millisecond)
		base := time.Unix(0, 0)
		for i, v := range data {
			now := base.Add(time.Duration(i) * time.Millisecond)
			if i%3 == 2 {
				_ = b.Poll(now)
			} else {
				pkt := &rtp.Packet{
					Header: rtp.Header{
						Version:        2,
						SequenceNumber: uint16(v)<<8 | uint16(mode),
						Timestamp:      uint32(i),
					},
					Payload: make([]byte, int(mode)+1),
				}
				out := b.Push(pkt, now)
				if len(out) > maxPackets+1 {
					t.Fatalf("sortie Push=%d > %d", len(out), maxPackets+1)
				}
			}
			if len(b.pending) > maxPackets || b.pendingBytes > maxBytes {
				t.Fatalf("bornes depassees: paquets=%d octets=%d", len(b.pending), b.pendingBytes)
			}
		}
	})
}
