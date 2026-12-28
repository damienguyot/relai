// Package media implements native screen share media: FFmpeg encode/decode,
// Opus over Ogg, Pion WebRTC peers and audio playback.
package media

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
)

var oggCRC [256]uint32

func init() {
	for i := range 256 {
		r := uint32(i) << 24
		for range 8 {
			if r&0x80000000 != 0 {
				r = (r << 1) ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		oggCRC[i] = r
	}
}

func oggCRCUpdate(crc uint32, data []byte) uint32 {
	for _, b := range data {
		crc = (crc << 8) ^ oggCRC[byte(crc>>24)^b]
	}
	return crc
}

// oggWriter ecrit un flux Ogg Opus minimal (une page par paquet).
type oggWriter struct {
	w      io.Writer
	serial uint32
	seq    uint32
}

func newOggWriter(w io.Writer) *oggWriter {
	return &oggWriter{w: w, serial: 0x54533653}
}

// writePage ecrit une page Ogg contenant un seul paquet.
func (o *oggWriter) writePage(headerType byte, granule uint64, packet []byte) error {
	if len(packet) == 0 {
		packet = []byte{0}
	}
	segs := make([]byte, 0, len(packet)/255+1)
	rem := len(packet)
	for rem >= 255 {
		segs = append(segs, 255)
		rem -= 255
	}
	segs = append(segs, byte(rem)) //nolint:gosec // reste de division par 255 donc < 255
	if len(segs) > 255 {
		return errors.New("paquet Ogg trop grand")
	}
	page := make([]byte, 27+len(segs)+len(packet))
	copy(page[0:4], "OggS")
	page[4] = 0
	page[5] = headerType
	binary.LittleEndian.PutUint64(page[6:14], granule)
	binary.LittleEndian.PutUint32(page[14:18], o.serial)
	binary.LittleEndian.PutUint32(page[18:22], o.seq)
	page[26] = byte(len(segs)) //nolint:gosec // len(segs) <= 255 verifie avant l ecriture
	copy(page[27:], segs)
	copy(page[27+len(segs):], packet)
	crc := oggCRCUpdate(0, page)
	binary.LittleEndian.PutUint32(page[22:26], crc)
	o.seq++
	_, err := o.w.Write(page)
	return err
}

func opusHead(channels int) []byte {
	b := make([]byte, 19)
	copy(b, "OpusHead")
	b[8] = 1
	b[9] = byte(channels)                         //nolint:gosec // canaux Opus 1 ou 2 par contrat
	binary.LittleEndian.PutUint16(b[10:12], 3840) // pre-skip (80 ms)
	binary.LittleEndian.PutUint32(b[12:16], 48000)
	return b
}

func opusTags() []byte {
	vendor := []byte("relai")
	b := make([]byte, 0, 32)
	b = append(b, "OpusTags"...)
	var l [4]byte
	binary.LittleEndian.PutUint32(l[:], uint32(len(vendor))) //nolint:gosec // vendor constant de 5 octets
	b = append(b, l[:]...)
	b = append(b, vendor...)
	binary.LittleEndian.PutUint32(l[:], 0)
	b = append(b, l[:]...)
	return b
}

// writeOpusHeader ecrit les pages OpusHead et OpusTags.
func (o *oggWriter) writeOpusHeader() error {
	h := opusHead(2)
	if err := o.writePage(0x02, 0, h); err != nil {
		return err
	}
	h = opusTags()
	return o.writePage(0, 0, h)
}

// oggReader extrait les paquets d'un flux Ogg (sortie ffmpeg).
type oggReader struct {
	r       *bufio.Reader
	partial []byte
	packets [][]byte
	skipped int
}

func newOggReader(r io.Reader, skipHeaderPackets int) *oggReader {
	return &oggReader{r: bufio.NewReaderSize(r, 1<<16), skipped: skipHeaderPackets}
}

func (o *oggReader) nextPacket() ([]byte, error) {
	for len(o.packets) == 0 {
		var hdr [27]byte
		if _, err := io.ReadFull(o.r, hdr[:]); err != nil {
			return nil, err
		}
		if string(hdr[0:4]) != "OggS" {
			return nil, errors.New("ogg: mauvais magic")
		}
		segs := int(hdr[26])
		segTable := make([]byte, segs)
		if _, err := io.ReadFull(o.r, segTable); err != nil {
			return nil, err
		}
		total := 0
		for _, s := range segTable {
			total += int(s)
		}
		body := make([]byte, total)
		if _, err := io.ReadFull(o.r, body); err != nil {
			return nil, err
		}
		pos := 0
		for _, s := range segTable {
			n := int(s)
			o.partial = append(o.partial, body[pos:pos+n]...)
			pos += n
			if n < 255 {
				pkt := o.partial
				o.partial = nil
				if o.skipped > 0 {
					o.skipped--
				} else if len(pkt) > 0 {
					o.packets = append(o.packets, pkt)
				}
			}
		}
	}
	pkt := o.packets[0]
	o.packets = o.packets[1:]
	return pkt, nil
}
