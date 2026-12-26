package media

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestReadH264AccessUnitsSplitsOnAUDAndStripsIt(t *testing.T) {
	// Deux access units : AUD + SPS + PPS + IDR, puis AUD + P slice.
	stream := []byte{
		0, 0, 0, 1, 9, 0xf0,
		0, 0, 0, 1, 0x67, 0x64, 0x00, 0x1f,
		0, 0, 0, 1, 0x68, 0xee, 0x3c, 0x80,
		0, 0, 0, 1, 0x65, 0x88, 0x84,
		0, 0, 0, 1, 9, 0x10,
		0, 0, 1, 0x41, 0x9a, 0x00, 0x01,
	}
	var got [][]byte
	if err := readH264AccessUnits(bytes.NewReader(stream), func(au []byte) error {
		got = append(got, append([]byte(nil), au...))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("access units = %d, attendu 2", len(got))
	}
	if bytes.Contains(got[0], []byte{0, 0, 0, 1, 9}) || bytes.Contains(got[1], []byte{0, 0, 0, 1, 9}) {
		t.Fatalf("AUD conserve dans les access units")
	}
	if !bytes.Contains(got[0], []byte{0x67, 0x64, 0x00, 0x1f}) || !bytes.Contains(got[1], []byte{0x41, 0x9a, 0x00, 0x01}) {
		t.Fatalf("contenu des access units inattendu: %x / %x", got[0], got[1])
	}
}

func TestReadH264AccessUnitsEOFWithoutTrailingAUD(t *testing.T) {
	stream := []byte{0, 0, 1, 0x67, 0x64, 0x00, 0, 0, 1, 0x65, 0x88}
	var got [][]byte
	if err := readH264AccessUnits(bytes.NewReader(stream), func(au []byte) error {
		got = append(got, append([]byte(nil), au...))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !bytes.HasSuffix(got[0], []byte{0x65, 0x88}) {
		t.Fatalf("got = %x", got)
	}
	if err := readH264AccessUnits(bytes.NewReader(nil), func([]byte) error { return nil }); !errors.Is(err, io.EOF) && err != nil {
		t.Fatalf("flux vide: %v", err)
	}
}
