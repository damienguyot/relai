package media

import "github.com/pion/rtp/codecs"

// boundedVP9Depacketizer reutilise un unique VP9Packet entre les paquets pour
// supprimer les allocations de PDiff/SS tout en bornant naturellement les
// champs (PDiff <= 3, couches spatiales <= 8, groupes <= 255). Chaque appel
// remet a longueur zero les seules tranches que le paquet va alimenter ;
// le slice retourne reste une sous-tranche du payload d'entree.
type boundedVP9Depacketizer struct {
	pkt codecs.VP9Packet
}

func (d *boundedVP9Depacketizer) reset() {
	p := d.pkt
	d.pkt = codecs.VP9Packet{
		PDiff:   p.PDiff[:0],
		Width:   p.Width[:0],
		Height:  p.Height[:0],
		PGTID:   p.PGTID[:0],
		PGU:     p.PGU[:0],
		PGPDiff: p.PGPDiff[:0],
	}
}

// clearForPayload ne remet a zero que les tranches que Pion va alimenter :
// PDiff si F&P, champs de scalabilite si V. Les autres champs scalaires sont
// reecrits par Unmarshal a chaque appel.
func (d *boundedVP9Depacketizer) clearForPayload(payload []byte) {
	if len(payload) == 0 {
		return
	}
	flags := payload[0]
	if flags&0x50 == 0x50 { // F=0x10, P=0x40
		d.pkt.PDiff = d.pkt.PDiff[:0]
	}
	if flags&0x02 != 0 { // V
		d.pkt.Width = d.pkt.Width[:0]
		d.pkt.Height = d.pkt.Height[:0]
		d.pkt.PGTID = d.pkt.PGTID[:0]
		d.pkt.PGU = d.pkt.PGU[:0]
		d.pkt.PGPDiff = d.pkt.PGPDiff[:0]
	}
}

func (d *boundedVP9Depacketizer) Unmarshal(payload []byte) ([]byte, error) {
	d.clearForPayload(payload)
	out, err := safeUnmarshal(&d.pkt, payload)
	if err != nil {
		d.reset()
		return nil, err
	}
	return out, nil
}
