package media

import (
	"bytes"
	"errors"
	"fmt"
)

const (
	// Un paquet RTP WebRTC standard tient dans une MTU ; on tolere large
	// (16 Kio) pour les chemins de test ou une fragmentation agressive,
	// sans jamais accepter un payload de plusieurs Mo.
	maxRTPPayloadBytes = 16 << 10
	// Taille maximale d'un NAL H264 reconstitue (fragments FU-A compris)
	// et d'une image IVF/AV1 en cours d'assemblage.
	maxRemoteFrameBytes = 8 << 20
	// Opus RFC 6716 : un paquet audio fait au plus 1275 octets.
	maxOpusPayloadBytes = 1275
	// Capacite de buffer FU-A conservee entre images pour reutilisation ; un
	// buffer plus grand (trame geante ou malformee) est libere au reset suivant.
	h264RetainedBufferMax = 1 << 20
)

var (
	annexBStartCode       = []byte{0, 0, 0, 1}
	annexBStartCode3      = []byte{0, 0, 1}
	errUnsafeRTPPayload   = errors.New("payload RTP invalide ou hors bornes")
	allowedH264NALHeaders = [256]bool{}
)

func init() {
	for _, typ := range []byte{1, 5, 6, 7, 8, 9} {
		allowedH264NALHeaders[typ] = true
	}
}

// safeUnmarshal execute un depacketizer Pion en convertissant toute panique
// en erreur : un payload malforme ne doit jamais tuer le processus TS3.
func safeUnmarshal(depack rtpDepacketizer, payload []byte) (out []byte, err error) {
	if depack == nil {
		return nil, errUnsafeRTPPayload
	}
	if len(payload) == 0 || len(payload) > maxRTPPayloadBytes {
		return nil, errUnsafeRTPPayload
	}
	defer func() {
		if r := recover(); r != nil {
			out = nil
			err = fmt.Errorf("depacketizer en panique: %v", r)
		}
	}()
	return depack.Unmarshal(payload)
}

// boundedH264Depacketizer assemble les NAL H264 Annex-B sans allocation par
// paquet, en reutilisant out (NAL simple / STAP-A) et fuBuf (FU-A). Comme
// l'ancien wrapper Pion, il borne la memoire du buffer FU-A, impose l'ordre
// start/continuation/end, rejette les en-tetes interdits ou types inconnus et
// valide les NAL produits (start code, forbidden_zero_bit, type, taille).
// Contrat : le slice retourne n'est valide que jusqu'au prochain appel a
// Unmarshal (consommation synchrone requise).
type boundedH264Depacketizer struct {
	fuActive bool
	fuBytes  int
	fuType   byte
	fuRefIdc byte
	out      []byte
	fuBuf    []byte
}

func (d *boundedH264Depacketizer) resetFU() {
	d.fuActive = false
	d.fuBytes = 0
	d.fuType = 0
	d.fuRefIdc = 0
	if cap(d.fuBuf) > h264RetainedBufferMax {
		d.fuBuf = nil
	}
}

func h264TypeAllowed(typ byte) bool {
	return allowedH264NALHeaders[typ]
}

func validateAnnexBNALUs(buf []byte) error {
	if len(buf) == 0 || len(buf) > maxRemoteFrameBytes {
		return errUnsafeRTPPayload
	}
	off := 0
	for off < len(buf) {
		// Chaque NAL produit par le depacketizer commence par 00 00 00 01.
		if off+4 > len(buf) || !bytes.Equal(buf[off:off+4], annexBStartCode) {
			return errUnsafeRTPPayload
		}
		start := off + 4
		if start >= len(buf) {
			return errUnsafeRTPPayload
		}
		hdr := buf[start]
		if hdr&0x80 != 0 { // forbidden_zero_bit
			return errUnsafeRTPPayload
		}
		if !h264TypeAllowed(hdr & 0x1f) {
			return errUnsafeRTPPayload
		}
		next := bytes.Index(buf[start+1:], annexBStartCode)
		end := len(buf)
		if next >= 0 {
			end = start + 1 + next
		}
		// ffmpeg accepte aussi les start codes 3 octets (00 00 01) : aucun
		// contenu de NAL ne doit en contenir, sinon un type interdit pourrait
		// etre injecte dans le flux Annex-B.
		if bytes.Contains(buf[start:end], annexBStartCode3) {
			return errUnsafeRTPPayload
		}
		off = end
	}
	return nil
}

// Unmarshal valide le payload RTP H264 puis retourne un ou plusieurs NAL
// Annex-B (start code 4 octets) prets pour le decodeur ffmpeg.
func (d *boundedH264Depacketizer) Unmarshal(payload []byte) ([]byte, error) {
	if len(payload) == 0 || len(payload) > maxRTPPayloadBytes {
		d.resetFU()
		return nil, errUnsafeRTPPayload
	}
	first := payload[0]
	if first&0x80 != 0 {
		d.resetFU()
		return nil, errUnsafeRTPPayload
	}
	typ := first & 0x1f
	refIdc := first & 0x60
	switch {
	case typ >= 1 && typ <= 23:
		if typ == 12 {
			// Donnees de remplissage (RFC 6184 5.5) emises par libwebrtc pour
			// caler le debit : a ignorer sans invalider la garde IDR.
			d.resetFU()
			return nil, nil
		}
		if !h264TypeAllowed(typ) {
			d.resetFU()
			return nil, errUnsafeRTPPayload
		}
		d.resetFU()
		if bytes.Contains(payload, annexBStartCode3) {
			return nil, errUnsafeRTPPayload
		}
		out := d.out[:0]
		out = append(out, annexBStartCode...)
		out = append(out, payload...)
		d.out = out
		if err := validateAnnexBNALUs(out); err != nil {
			return nil, err
		}
		return out, nil
	case typ == 24: // STAP-A
		if len(payload) < 3 {
			d.resetFU()
			return nil, errUnsafeRTPPayload
		}
		d.resetFU()
		off := 1
		nals := 0
		for off < len(payload) {
			if off+2 > len(payload) {
				return nil, errUnsafeRTPPayload
			}
			size := int(payload[off])<<8 | int(payload[off+1]) //nolint:gosec // off+2 <= len(payload) verifie juste avant
			off += 2
			if size <= 0 || off+size > len(payload) {
				return nil, errUnsafeRTPPayload
			}
			nal := payload[off : off+size]
			if nal[0]&0x80 != 0 {
				return nil, errUnsafeRTPPayload
			}
			nalType := nal[0] & 0x1f
			if nalType == 12 {
				// Filler data dans un STAP-A : ignore comme un NAL simple 12.
				off += size
				continue
			}
			if !h264TypeAllowed(nalType) || bytes.Contains(nal, annexBStartCode3) {
				return nil, errUnsafeRTPPayload
			}
			off += size
			nals++
		}
		if nals == 0 {
			// STAP-A compose uniquement de filler data : rien a transmettre.
			return nil, nil
		}
		out := d.out[:0]
		off = 1
		for off < len(payload) {
			size := int(payload[off])<<8 | int(payload[off+1]) //nolint:gosec // structure STAP-A deja validee par la premiere passe
			off += 2
			nal := payload[off : off+size]
			off += size
			if nal[0]&0x1f == 12 {
				continue
			}
			out = append(out, annexBStartCode...)
			out = append(out, nal...)
		}
		d.out = out
		if err := validateAnnexBNALUs(out); err != nil {
			return nil, err
		}
		return out, nil
	case typ == 28: // FU-A
		if len(payload) < 3 {
			d.resetFU()
			return nil, errUnsafeRTPPayload
		}
		fuHdr := payload[1]
		startBit := fuHdr&0x80 != 0
		endBit := fuHdr&0x40 != 0
		fragType := fuHdr & 0x1f
		if fragType == 12 {
			d.resetFU()
			return nil, nil
		}
		if !h264TypeAllowed(fragType) || (startBit && endBit) {
			d.resetFU()
			return nil, errUnsafeRTPPayload
		}
		if startBit {
			// Un nouveau start sans end precedent jette le fragment incomplet.
			d.resetFU()
			d.fuActive = true
			d.fuType = fragType
			d.fuRefIdc = refIdc
		} else if !d.fuActive || fragType != d.fuType || refIdc != d.fuRefIdc {
			d.resetFU()
			return nil, errUnsafeRTPPayload
		}
		fragLen := len(payload) - 2
		if d.fuBytes+fragLen > maxRemoteFrameBytes {
			d.resetFU()
			return nil, errUnsafeRTPPayload
		}
		d.fuBytes += fragLen
		if startBit {
			d.fuBuf = append(d.fuBuf[:0], annexBStartCode...)
			d.fuBuf = append(d.fuBuf, refIdc|fragType)
			d.fuBuf = append(d.fuBuf, payload[2:]...)
		} else {
			d.fuBuf = append(d.fuBuf, payload[2:]...)
		}
		if !endBit {
			return nil, nil
		}
		// Pion retournait le NAL complet avec start code ; la borne inclut
		// aussi ce start code et l'octet d'en-tete reconstruit.
		d.fuActive = false
		d.fuBytes = 0
		if len(d.fuBuf) == 0 || len(d.fuBuf) > maxRemoteFrameBytes {
			d.resetFU()
			return nil, errUnsafeRTPPayload
		}
		if d.fuBuf[4]&0x80 != 0 || d.fuBuf[4]&0x1f != fragType {
			d.resetFU()
			return nil, errUnsafeRTPPayload
		}
		if bytes.Contains(d.fuBuf[4:], annexBStartCode3) {
			d.resetFU()
			return nil, errUnsafeRTPPayload
		}
		if err := validateAnnexBNALUs(d.fuBuf); err != nil {
			d.resetFU()
			return nil, err
		}
		return d.fuBuf, nil
	default:
		d.resetFU()
		return nil, errUnsafeRTPPayload
	}
}
