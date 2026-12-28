package media

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"math/rand"
	"reflect"
	"testing"
)

// reference eachH264NALU (implementation d'origine, octet par octet) pour le
// test differentiel.
func refEachH264NALU(br *bufio.Reader, emit func([]byte) error) error {
	var nalu []byte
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
		b, err := br.ReadByte()
		if err != nil {
			if err == io.EOF {
				if started {
					return flush()
				}
				return nil
			}
			return err
		}
		if b == 0 {
			zeros++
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
			continue
		}
		if !started {
			zeros = 0
			continue
		}
		if zeros > 0 {
			for range zeros {
				nalu = append(nalu, 0)
			}
			zeros = 0
		}
		nalu = append(nalu, b)
	}
}

func collectNALUs(fn func(*bufio.Reader, func([]byte) error) error, data []byte, bufSize int) [][]byte {
	var got [][]byte
	br := bufio.NewReaderSize(bytesReader(data), bufSize)
	err := fn(br, func(nal []byte) error {
		got = append(got, append([]byte(nil), nal...))
		return nil
	})
	if err != nil && !errors.Is(err, io.EOF) {
		panic(err)
	}
	return got
}

type sliceReader struct {
	data []byte
	off  int
}

func bytesReader(data []byte) *sliceReader { return &sliceReader{data: data} }

func (r *sliceReader) Read(p []byte) (int, error) {
	if r.off >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.off:])
	r.off += n
	return n, nil
}

func TestEachH264NALUPropagatesReaderError(t *testing.T) {
	boom := io.ErrUnexpectedEOF
	err := readH264AccessUnits(&errAfterReader{data: []byte{0, 0, 0, 1, 0x65, 1, 2}, err: boom}, func([]byte) error { return nil })
	if !errors.Is(err, boom) {
		t.Fatalf("erreur lecteur = %v, attendu %v", err, boom)
	}
	stop := &sliceStopError{}
	err = readH264AccessUnits(bytes.NewReader([]byte{0, 0, 0, 1, 0x09, 0xf0, 0, 0, 1, 0x65, 1}), func([]byte) error { return stop })
	if !errors.Is(err, stop) {
		t.Fatalf("erreur callback = %v, attendu %v", err, stop)
	}
}

type sliceStopError struct{}

func (*sliceStopError) Error() string { return "stop" }

type errAfterReader struct {
	data []byte
	off  int
	err  error
}

func (r *errAfterReader) Read(p []byte) (int, error) {
	if r.off >= len(r.data) {
		return 0, r.err
	}
	n := copy(p, r.data[r.off:])
	r.off += n
	return n, nil
}

func TestEachH264NALUMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(7)) //nolint:gosec // RNG deterministe de test, pas un usage cryptographique
	weights := []byte{0, 0, 0, 1, 1, 2, 0x65, 0xff}
	for iter := range 500 {
		data := make([]byte, rng.Intn(300))
		for i := range data {
			data[i] = weights[rng.Intn(len(weights))]
		}
		for _, bufSize := range []int{16, 64, 256} {
			want := collectNALUs(refEachH264NALU, data, bufSize)
			got := collectNALUs(eachH264NALU, data, bufSize)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("iter=%d buf=%d data=%x\ngot=%x\nwant=%x", iter, bufSize, data, got, want)
			}
		}
	}
}
