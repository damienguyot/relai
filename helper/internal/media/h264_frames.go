package media

import (
	"bufio"
	"bytes"
	"io"
)

// readH264AccessUnits lit un flux H264 Annex-B (sortie ffmpeg) et emet chaque
// access unit (une image) sans le NAL AUD, en conservant les start codes.
func readH264AccessUnits(r io.Reader, emit func(au []byte) error) error {
	br := bufio.NewReaderSize(r, 256<<10)
	au := make([]byte, 0, 64<<10)
	emitAU := func() error {
		if len(au) == 0 {
			return nil
		}
		if err := emit(au); err != nil {
			return err
		}
		au = au[:0]
		return nil
	}
	if err := eachH264NALU(br, func(nal []byte) error {
		if len(nal) == 0 {
			return nil
		}
		if nal[0]&0x1f == 9 { // access unit delimiter
			return emitAU()
		}
		au = append(au, 0, 0, 0, 1)
		au = append(au, nal...)
		return nil
	}); err != nil {
		return err
	}
	return emitAU()
}

// eachH264NALU decoupe un flux Annex-B en NAL units. Il traite les donnees
// bufferisees par blocs (Peek/IndexByte) au lieu d'un ReadByte par octet ;
// les NAL sont reutilises entre callbacks (consommation synchrone requise).
func eachH264NALU(br *bufio.Reader, emit func([]byte) error) error {
	nalu := make([]byte, 0, 64<<10)
	zeros := 0
	started := false
	flush := func() error {
		if len(nalu) == 0 {
			return nil
		}
		if err := emit(nalu); err != nil {
			return err
		}
		nalu = nalu[:0]
		return nil
	}
	for {
		if br.Buffered() == 0 {
			if _, err := br.Peek(1); err != nil {
				if err == io.EOF {
					if started {
						return flush()
					}
					return nil
				}
				return err
			}
		}
		n := br.Buffered()
		data, err := br.Peek(n)
		if err != nil {
			return err
		}
		for i := 0; i < n; {
			b := data[i]
			if b == 0 {
				zeros++
				i++
				continue
			}
			if b == 1 && zeros >= 2 {
				if started {
					if err := flush(); err != nil {
						return err
					}
				}
				started = true
				zeros = 0
				i++
				continue
			}
			if !started {
				zeros = 0
				i++
				continue
			}
			if zeros > 0 {
				for range zeros {
					nalu = append(nalu, 0)
				}
				zeros = 0
			}
			j := n
			if k := bytes.IndexByte(data[i:], 0); k >= 0 {
				j = i + k
			}
			nalu = append(nalu, data[i:j]...)
			i = j
		}
		if _, err := br.Discard(n); err != nil {
			return err
		}
	}
}
