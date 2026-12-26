package media

import (
	"bytes"
	"testing"
)

func uniformBMP32(value byte) []byte {
	px := [4]byte{value, value, value, 0}
	return buildTestBMP32(2, 2, false, [][][4]byte{{px, px}, {px, px}})
}

func TestDecodeViewFramesAlternatesSlotsAndKeepsPublishedFrame(t *testing.T) {
	values := []byte{10, 40, 90, 200}
	var stream bytes.Buffer
	for _, v := range values {
		stream.Write(uniformBMP32(v))
	}
	var ptrs []*Frame
	var got [][]byte
	decodeViewFrames(&stream, nil, func(f *Frame) {
		// La trame publiee precedemment doit rester intacte pendant que la
		// suivante a ete decodee dans l'autre emplacement.
		if n := len(ptrs); n > 0 {
			prev := ptrs[n-1]
			wantPrev := values[n-1]
			if len(prev.Pix) != 16 || prev.Pix[0] != wantPrev || prev.Pix[15] != 0xff {
				t.Errorf("trame precedente modifiee: %x", prev.Pix)
			}
		}
		ptrs = append(ptrs, f)
		got = append(got, append([]byte(nil), f.Pix...))
	})
	if len(ptrs) != len(values) {
		t.Fatalf("trames publiees = %d, attendu %d", len(ptrs), len(values))
	}
	for i, f := range ptrs {
		if f.W != 2 || f.H != 2 || len(got[i]) != 16 {
			t.Fatalf("trame %d: %dx%d len=%d", i, f.W, f.H, len(got[i]))
		}
		for p := range 4 {
			if got[i][p*4] != values[i] || got[i][p*4+3] != 0xff {
				t.Fatalf("trame %d pixel %d = %x", i, p, got[i][p*4:p*4+4])
			}
		}
	}
	if ptrs[0] != ptrs[2] || ptrs[1] != ptrs[3] || ptrs[0] == ptrs[1] {
		t.Fatalf("les emplacements ne sont pas alternes: %p %p %p %p", ptrs[0], ptrs[1], ptrs[2], ptrs[3])
	}
}

func TestDecodeViewFramesStopsOnMalformedBMP(t *testing.T) {
	var stream bytes.Buffer
	stream.Write(uniformBMP32(7))
	stream.Write([]byte("BM\x00\x00\x00\x00garbage-not-a-bmp"))
	stream.Write(uniformBMP32(8))
	published := 0
	decodeViewFrames(&stream, nil, func(f *Frame) {
		published++
		if f.W != 2 || f.H != 2 {
			t.Errorf("trame invalide publiee: %+v", f)
		}
	})
	if published != 1 {
		t.Fatalf("trames publiees avant corruption = %d, attendu 1", published)
	}
}

func TestManagerSetFrameRejectsInvalid(t *testing.T) {
	calls := 0
	m := &Manager{}
	m.opt.OnFrame = func() { calls++ }
	good := Frame{W: 2, H: 2, Pix: make([]byte, 16)}
	m.setFrame(&good)
	if m.frame != &good || calls != 1 {
		t.Fatalf("trame valide non publiee: frame=%v calls=%d", m.frame, calls)
	}
	m.setFrame(&Frame{W: 0, H: 2, Pix: make([]byte, 16)})
	m.setFrame(&Frame{W: 2, H: 2, Pix: make([]byte, 15)})
	m.setFrame(&Frame{W: 8193, H: 1, Pix: make([]byte, 8193*4)})
	m.setFrame(nil)
	if m.frame != &good || calls != 1 {
		t.Fatalf("trame invalide acceptee: frame=%v calls=%d", m.frame, calls)
	}
}

func TestDecodeViewFramesStopsWhenClosed(t *testing.T) {
	var stream bytes.Buffer
	stream.Write(uniformBMP32(1))
	stream.Write(uniformBMP32(2))
	count := 0
	stop := false
	decodeViewFrames(&stream, func() bool { return stop }, func(*Frame) {
		count++
		stop = true
	})
	if count != 1 {
		t.Fatalf("trames publiees apres fermeture = %d, attendu 1", count)
	}
}

func TestManagerWithFrameConcurrentStable(t *testing.T) {
	var empty Manager
	called := false
	empty.WithFrame(func(*Frame) { called = true })
	if called {
		t.Fatal("callback appele sans trame")
	}

	m := &Manager{}
	var slots [2]Frame
	for i := range slots {
		slots[i] = Frame{W: 32, H: 32, Pix: make([]byte, 32*32*4)}
	}
	fill := func(f *Frame, b byte) {
		for i := range f.Pix {
			f.Pix[i] = b
		}
	}
	fill(&slots[0], 1)
	m.setFrame(&slots[0])

	done := make(chan struct{})
	go func() {
		defer close(done)
		for n := 1; n <= 120; n++ {
			slot := n & 1
			fill(&slots[slot], byte(n+1))
			m.setFrame(&slots[slot])
		}
	}()
	reads := 0
	for {
		select {
		case <-done:
			if reads == 0 {
				t.Fatal("aucune lecture WithFrame")
			}
			return
		default:
		}
		m.WithFrame(func(f *Frame) {
			if f.W != 32 || f.H != 32 || len(f.Pix) != 32*32*4 {
				t.Errorf("trame invalide: %dx%d len=%d", f.W, f.H, len(f.Pix))
				return
			}
			b := f.Pix[0]
			for _, v := range f.Pix {
				if v != b {
					t.Errorf("trame partiellement ecrasee: %x/%x", b, v)
					return
				}
			}
		})
		reads++
	}
}
