package media

import "errors"

const av1RetainedBufferMax = 1 << 20

var (
	errAV1ShortPacket = errors.New("paquet AV1 trop court")
	errAV1OBUHeader   = errors.New("en-tete OBU AV1 invalide")
	errAV1LEB128      = errors.New("LEB128 AV1 invalide")
)

// boundedAV1Depacketizer reassemble les OBUs AV1 RTP (RFC 9134) avec des
// tampons reutilisables : sortie des OBU completes dans out, fragments d'OBU
// en cours dans buffer, memoire bornee par maxRemoteFrameBytes et liberee
// au-dela de av1RetainedBufferMax. Le slice retourne n'est valide que jusqu'au
// prochain appel a Unmarshal (consommation synchrone par ivfFrameAssembler).
type boundedAV1Depacketizer struct {
	buffer   []byte
	out      []byte
	buffered int
}

func (d *boundedAV1Depacketizer) reset() {
	if cap(d.buffer) > av1RetainedBufferMax {
		d.buffer = nil
	} else {
		d.buffer = d.buffer[:0]
	}
	if cap(d.out) > av1RetainedBufferMax {
		d.out = nil
	} else {
		d.out = d.out[:0]
	}
	d.buffered = 0
}

func (d *boundedAV1Depacketizer) releaseLarge() {
	if cap(d.buffer) > av1RetainedBufferMax {
		d.buffer = nil
	}
}

type av1OBUHeader struct {
	typ       byte
	headerLen int
	hasSize   bool
}

func parseAV1OBUHeader(data []byte) (av1OBUHeader, error) {
	if len(data) < 1 || data[0]&0x80 != 0 {
		return av1OBUHeader{}, errAV1OBUHeader
	}
	h := av1OBUHeader{
		typ:       (data[0] & 0x78) >> 3,
		headerLen: 1,
		hasSize:   data[0]&0x02 != 0,
	}
	if data[0]&0x04 != 0 {
		if len(data) < 2 {
			return av1OBUHeader{}, errAV1OBUHeader
		}
		h.headerLen = 2
	}
	return h, nil
}

// readAV1LEB128 decode le meme format que obu.ReadLeb128 sans allouer.
func readAV1LEB128(in []byte) (uint, int, error) {
	var encoded uint
	for i := range in {
		encoded |= uint(in[i])
		if in[i]&0x80 == 0 {
			var out uint
			for {
				out |= encoded & 0x7f
				encoded >>= 8
				if encoded == 0 {
					return out, i + 1, nil
				}
				out <<= 7
			}
		}
		encoded <<= 8
	}
	return 0, 0, errAV1LEB128
}

func appendAV1LEB128(dst []byte, v uint) []byte {
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v == 0 {
			return append(dst, b)
		}
		dst = append(dst, b|0x80)
	}
}

func (d *boundedAV1Depacketizer) appendCalculatedOBU(obuBuf []byte, hdr av1OBUHeader, payloadOffset int) error {
	if payloadOffset < 0 || payloadOffset > len(obuBuf) {
		return errAV1ShortPacket
	}
	payloadSize := len(obuBuf) - payloadOffset
	if len(d.out)+hdr.headerLen+10+payloadSize > maxRemoteFrameBytes {
		return errUnsafeRTPPayload
	}
	d.out = append(d.out, obuBuf[0]|0x02)
	if hdr.headerLen == 2 {
		d.out = append(d.out, obuBuf[1]) //nolint:gosec // headerLen == 2 garanti par parseAV1OBUHeader
	}
	d.out = appendAV1LEB128(d.out, uint(payloadSize))
	d.out = append(d.out, obuBuf[payloadOffset:]...)
	return nil
}

func (d *boundedAV1Depacketizer) appendOBU(obuBuf []byte, lengthField int) error {
	hdr, err := parseAV1OBUHeader(obuBuf)
	if err != nil {
		return err
	}
	if hdr.typ == 2 || hdr.typ == 8 { // temporal delimiter / tile list ignores
		return nil
	}
	if hdr.hasSize {
		size, n, err := readAV1LEB128(obuBuf[hdr.headerLen:])
		if err != nil {
			return err
		}
		if size > uint(maxRemoteFrameBytes) {
			return errUnsafeRTPPayload
		}
		sizeFromOBUSize := hdr.headerLen + int(size) + n
		if lengthField != sizeFromOBUSize {
			return d.appendCalculatedOBU(obuBuf, hdr, hdr.headerLen+n)
		}
		if len(d.out)+len(obuBuf) > maxRemoteFrameBytes {
			return errUnsafeRTPPayload
		}
		d.out = append(d.out, obuBuf...)
		return nil
	}
	return d.appendCalculatedOBU(obuBuf, hdr, hdr.headerLen)
}

func (d *boundedAV1Depacketizer) processPacket(payload []byte, z, y bool, obuCount int) error {
	obuOffset := 0
	for offset := 1; offset < len(payload); obuOffset++ {
		isFirst := obuOffset == 0
		isLast := obuCount != 0 && obuOffset == obuCount-1
		var lengthField int
		if obuCount == 0 || !isLast {
			size, n, err := readAV1LEB128(payload[offset:])
			if err != nil {
				return err
			}
			if size > uint(maxRemoteFrameBytes) {
				return errUnsafeRTPPayload
			}
			lengthField = int(size)
			offset += n
			if obuCount == 0 && offset+lengthField == len(payload) {
				isLast = true
			}
		} else {
			lengthField = len(payload) - offset
		}
		if lengthField < 0 || offset+lengthField > len(payload) {
			return errAV1ShortPacket
		}
		var obuBuf []byte
		bufferOwned := false
		if isFirst && z {
			if len(d.buffer) == 0 {
				if isLast {
					break
				}
				offset += lengthField
				continue
			}
			if len(d.buffer)+lengthField > maxRemoteFrameBytes {
				return errUnsafeRTPPayload
			}
			d.buffer = append(d.buffer, payload[offset:offset+lengthField]...)
			obuBuf = d.buffer
			bufferOwned = true
		} else {
			obuBuf = payload[offset : offset+lengthField]
		}
		offset += lengthField
		if isLast && y {
			if !bufferOwned {
				d.buffer = d.buffer[:0]
				if lengthField > maxRemoteFrameBytes {
					return errUnsafeRTPPayload
				}
				d.buffer = append(d.buffer, obuBuf...)
			}
			break
		}
		if len(obuBuf) == 0 {
			continue
		}
		if err := d.appendOBU(obuBuf, lengthField); err != nil {
			return err
		}
		if bufferOwned {
			d.buffer = d.buffer[:0]
		}
		if isLast {
			break
		}
	}
	if obuCount != 0 && obuOffset != obuCount-1 {
		return errAV1ShortPacket
	}
	return nil
}

func (d *boundedAV1Depacketizer) Unmarshal(payload []byte) ([]byte, error) {
	if len(payload) <= 1 || len(payload) > maxRTPPayloadBytes {
		d.reset()
		return nil, errUnsafeRTPPayload
	}
	z := payload[0]&0x80 != 0
	y := payload[0]&0x40 != 0
	obuCount := int((payload[0] & 0x30) >> 4)
	n := payload[0]&0x08 != 0
	if n || !z {
		d.buffered = 0
	}
	projected := d.buffered
	if y || (z && d.buffered > 0) {
		projected += len(payload)
	}
	if projected > maxRemoteFrameBytes {
		d.reset()
		return nil, errUnsafeRTPPayload
	}
	if n || !z {
		d.buffer = d.buffer[:0]
	}
	if cap(d.out) > av1RetainedBufferMax {
		d.out = nil
	} else {
		d.out = d.out[:0]
	}
	if err := d.processPacket(payload, z, y, obuCount); err != nil {
		d.reset()
		return nil, err
	}
	if len(d.out) > maxRemoteFrameBytes {
		d.reset()
		return nil, errUnsafeRTPPayload
	}
	if y {
		d.buffered = projected
	} else {
		d.buffered = 0
		d.releaseLarge()
	}
	return d.out, nil
}
