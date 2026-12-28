package media

import (
	"sort"
	"time"

	"github.com/pion/rtp"
)

const (
	// Fenetre de reordonnancement RTP video : au-dela, les paquets en retard
	// sont ignores ou le trou est declare (discontinuite signalee au decodeur).
	// Les bornes doivent couvrir la fenetre de retransmission RTX a haut debit :
	// a 20 Mb/s (~520 paquets de 1200 octets par 250 ms), 256 paquets
	// saturaient en ~130 ms, avant le retour du NACK/RTX (tick Pion 100 ms +
	// aller-retour), forcant une discontinuite a chaque perte.
	viewRTPReorderPackets = 2048
	viewRTPReorderBytes   = 4 << 20
)

// viewRTPReorderDelay laisse le temps au generateur NACK Pion (tick 100 ms) et
// a un aller-retour reseau de livrer le paquet retransmis avant de declarer
// une perte. Variable pour permettre aux tests deterministes de reduire le
// delai sans attendre 350 ms par scenario.
var viewRTPReorderDelay = 350 * time.Millisecond

// orderedVideoPacket est un paquet RTP remis dans l'ordre de sequence.
// GapBefore signale qu'au moins un paquet precedent n'a pas ete recupere.
type orderedVideoPacket struct {
	Packet    *rtp.Packet
	GapBefore bool
}

// rtpReorderBuffer remet les paquets RTP dans l'ordre de sequence avec une
// fenetre bornee en nombre de paquets et en octets. Les paquets en avance sont
// retenus jusqu'a l'arrivee du trou ou expiration du delai ; les doublons et
// paquets trop tardifs sont ignores.
type rtpReorderBuffer struct {
	maxPackets   int
	maxBytes     int
	maxDelay     time.Duration
	started      bool
	nextSeq      uint16
	waiting      bool
	deadline     time.Time
	pending      map[uint16]*rtp.Packet
	pendingBytes int
	lost         uint64
	scratch      []*rtp.Packet
}

func newRTPReorderBuffer(maxPackets, maxBytes int, maxDelay time.Duration) *rtpReorderBuffer {
	if maxPackets <= 0 {
		maxPackets = 1
	}
	if maxBytes <= 0 {
		maxBytes = 1
	}
	if maxDelay < 0 {
		maxDelay = 0
	}
	return &rtpReorderBuffer{
		maxPackets: maxPackets,
		maxBytes:   maxBytes,
		maxDelay:   maxDelay,
		pending:    make(map[uint16]*rtp.Packet),
	}
}

func rtpPacketCharge(p *rtp.Packet) int {
	return len(p.Payload) + 12
}

func (b *rtpReorderBuffer) clearPending() {
	for seq := range b.pending {
		delete(b.pending, seq)
	}
	b.pendingBytes = 0
}

func (b *rtpReorderBuffer) drain(out []orderedVideoPacket) []orderedVideoPacket {
	for {
		p, ok := b.pending[b.nextSeq]
		if !ok {
			return out
		}
		delete(b.pending, b.nextSeq)
		b.pendingBytes -= rtpPacketCharge(p)
		if b.pendingBytes < 0 {
			b.pendingBytes = 0
		}
		out = append(out, orderedVideoPacket{Packet: p})
		b.nextSeq++
	}
}

// Push insere un paquet recu a l'instant now et retourne les paquets prets a
// etre consommes dans l'ordre de sequence.
func (b *rtpReorderBuffer) Push(pkt *rtp.Packet, now time.Time) []orderedVideoPacket {
	return b.PushInto(pkt, now, nil)
}

// PushInto variante de Push qui ajoute les paquets prets a out (reutilisable
// par l'appelant) au lieu d'allouer une nouvelle tranche a chaque paquet.
func (b *rtpReorderBuffer) PushInto(pkt *rtp.Packet, now time.Time, out []orderedVideoPacket) []orderedVideoPacket {
	if pkt == nil {
		return out
	}
	if !b.started {
		b.started = true
		b.nextSeq = pkt.SequenceNumber
	}
	delta := int16(pkt.SequenceNumber - b.nextSeq) //nolint:gosec // arithmetique modulo 16 bits RTP voulue
	if delta < 0 {
		return out
	}
	if delta == 0 {
		wasWaiting := b.waiting
		out = append(out, orderedVideoPacket{Packet: pkt})
		b.nextSeq++
		out = b.drain(out)
		if len(b.pending) == 0 {
			b.waiting = false
			b.deadline = time.Time{}
		} else if !wasWaiting {
			// Il reste un trou plus loin dans la fenetre : ne pas repousser
			// l'echeance si un trou etait deja en attente (les paquets retenus
			// derriere le nouveau trou attendent depuis l'echeance initiale).
			b.waiting = true
			b.deadline = now.Add(b.maxDelay)
		}
		return out
	}
	if _, dup := b.pending[pkt.SequenceNumber]; dup {
		return out
	}
	if len(b.pending)+1 > b.maxPackets || b.pendingBytes+rtpPacketCharge(pkt) > b.maxBytes {
		// Fenetre saturee : on abandonne les paquets retenus et on signale la
		// discontinuite sans conserver plus de memoire.
		if d := int(pkt.SequenceNumber - b.nextSeq); d > 0 {
			if missing := d - len(b.pending); missing > 0 {
				b.lost += uint64(missing)
			}
		}
		b.clearPending()
		b.waiting = false
		b.deadline = time.Time{}
		b.nextSeq = pkt.SequenceNumber + 1
		return append(out, orderedVideoPacket{Packet: pkt, GapBefore: true})
	}
	b.pending[pkt.SequenceNumber] = pkt
	b.pendingBytes += rtpPacketCharge(pkt)
	if !b.waiting {
		b.waiting = true
		b.deadline = now.Add(b.maxDelay)
	}
	return out
}

// Poll expire le trou courant si le delai est ecoule. Les paquets retenus sont
// alors livres tries, le premier portant GapBefore.
func (b *rtpReorderBuffer) Poll(now time.Time) []orderedVideoPacket {
	return b.PollInto(now, nil)
}

// PollInto variante de Poll qui ajoute les paquets a out et reutilise le
// buffer de tri interne (aucune allocation apres la premiere perte).
func (b *rtpReorderBuffer) PollInto(now time.Time, out []orderedVideoPacket) []orderedVideoPacket {
	if !b.waiting || now.Before(b.deadline) {
		return out
	}
	b.waiting = false
	b.deadline = time.Time{}
	if len(b.pending) == 0 {
		return out
	}
	items := b.scratch[:0]
	for _, p := range b.pending {
		items = append(items, p)
	}
	base := b.nextSeq
	sort.Slice(items, func(i, j int) bool {
		return int16(items[i].SequenceNumber-base) < int16(items[j].SequenceNumber-base) //nolint:gosec // arithmetique modulo 16 bits RTP voulue
	})
	expected := b.nextSeq
	for _, p := range items {
		if d := int16(p.SequenceNumber - expected); d > 0 { //nolint:gosec // arithmetique modulo 16 bits RTP voulue
			b.lost += uint64(d)
		}
		expected = p.SequenceNumber + 1
	}
	nextSeq := items[len(items)-1].SequenceNumber + 1
	for i, p := range items {
		out = append(out, orderedVideoPacket{Packet: p, GapBefore: i == 0})
	}
	// Ne pas retenir les paquets RTP livres dans le buffer de tri interne.
	clear(items)
	b.scratch = items[:0]
	b.nextSeq = nextSeq
	b.clearPending()
	return out
}

// Lost retourne le nombre cumule de paquets perdus (trous expires ou fenetre
// saturee), c'est-a-dire non recuperes par retransmission.
func (b *rtpReorderBuffer) Lost() uint64 {
	return b.lost
}

// Deadline retourne l'echeance du trou courant, si un trou est en attente.
func (b *rtpReorderBuffer) Deadline() (time.Time, bool) {
	if !b.waiting {
		return time.Time{}, false
	}
	return b.deadline, true
}
