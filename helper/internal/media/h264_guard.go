package media

import "github.com/pion/rtp"

type h264PayloadClass int

const (
	h264ClassOther h264PayloadClass = iota
	h264ClassParam
	h264ClassKeyStart
	h264ClassKeyPart
)

// classifyH264Payload identifie le debut d'une image IDR, un jeu de parametres
// (SPS/PPS/SEI/AUD) ou un autre NAL sans allouer.
func classifyH264Payload(payload []byte) h264PayloadClass {
	if len(payload) == 0 {
		return h264ClassOther
	}
	first := payload[0]
	if first&0x80 != 0 {
		return h264ClassOther
	}
	typ := first & 0x1f
	switch {
	case typ >= 1 && typ <= 23:
		switch typ {
		case 5:
			return h264ClassKeyStart
		case 6, 7, 8, 9:
			return h264ClassParam
		default:
			return h264ClassOther
		}
	case typ == 24: // STAP-A
		if len(payload) < 3 {
			return h264ClassOther
		}
		off := 1
		sawParam := false
		for off < len(payload) {
			if off+2 > len(payload) {
				return h264ClassOther
			}
			size := int(payload[off])<<8 | int(payload[off+1])
			off += 2
			if size <= 0 || off+size > len(payload) {
				return h264ClassOther
			}
			nal := payload[off : off+size]
			if nal[0]&0x80 != 0 {
				return h264ClassOther
			}
			switch nal[0] & 0x1f {
			case 5:
				return h264ClassKeyStart
			case 6, 7, 8, 9:
				sawParam = true
			default:
				return h264ClassOther
			}
			off += size
		}
		if sawParam {
			return h264ClassParam
		}
		return h264ClassOther
	case typ == 28: // FU-A
		if len(payload) < 3 {
			return h264ClassOther
		}
		fu := payload[1]
		start := fu&0x80 != 0
		switch fu & 0x1f {
		case 5:
			if start {
				return h264ClassKeyStart
			}
			return h264ClassKeyPart
		case 6, 7, 8, 9:
			if start {
				return h264ClassParam
			}
			return h264ClassOther
		default:
			return h264ClassOther
		}
	default:
		return h264ClassOther
	}
}

// h264ViewGuard filtre les paquets H264 apres une discontinuite RTP : il jette
// les trames dependantes jusqu'a la prochaine image IDR complete (ou ses
// parametres SPS/PPS) pour ne jamais alimenter ffmpeg avec une reference perdue.
type h264ViewGuard struct {
	waitingKeyframe bool
	dropUntilMarker bool
	haveTS          bool
	lastTS          uint32
}

func newH264ViewGuard() *h264ViewGuard {
	return &h264ViewGuard{waitingKeyframe: true}
}

func (g *h264ViewGuard) NeedsKeyframe() bool {
	return g.waitingKeyframe
}

// GapBefore note un trou RTP non comble avant pkt. Si le trou est dans la meme
// image (meme timestamp), le reste de l'image est jete jusqu'au marqueur.
func (g *h264ViewGuard) GapBefore(pkt *rtp.Packet) {
	g.waitingKeyframe = true
	g.dropUntilMarker = g.haveTS && pkt != nil && pkt.Timestamp == g.lastTS
}

// Admit decide si le paquet doit etre depacketise et ecrit au decodeur.
func (g *h264ViewGuard) Admit(pkt *rtp.Packet) bool {
	if pkt == nil {
		return false
	}
	ts := pkt.Timestamp
	defer func() {
		g.lastTS = ts
		g.haveTS = true
	}()
	if g.dropUntilMarker {
		if pkt.Marker {
			g.dropUntilMarker = false
		}
		return false
	}
	class := classifyH264Payload(pkt.Payload)
	if g.waitingKeyframe {
		switch class {
		case h264ClassKeyStart:
			g.waitingKeyframe = false
			return true
		case h264ClassParam:
			return true
		default:
			return false
		}
	}
	return true
}

// OnDepacketizeError signale un NAL incoherent : on attend une nouvelle IDR.
func (g *h264ViewGuard) OnDepacketizeError(pkt *rtp.Packet) {
	g.waitingKeyframe = true
	if pkt != nil && !pkt.Marker {
		g.dropUntilMarker = true
	}
}
