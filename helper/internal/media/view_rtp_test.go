package media

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"
)

func TestIsRTPReadTimeout(t *testing.T) {
	for _, err := range []error{os.ErrDeadlineExceeded, context.DeadlineExceeded} {
		if !isRTPReadTimeout(err) {
			t.Fatalf("%v doit etre reconnu comme timeout", err)
		}
	}
	if isRTPReadTimeout(io.EOF) || isRTPReadTimeout(errors.New("boom")) || isRTPReadTimeout(nil) {
		t.Fatal("erreur non-timeout classee comme timeout")
	}
}

func TestViewPLINilSafetyAndSchedule(t *testing.T) {
	now := time.Unix(1000, 0)
	var nilPLI *viewPLI
	nilPLI.request(now)
	if !nilPLI.nextAt().IsZero() {
		t.Fatal("nextAt doit etre zero sans PLI")
	}
	p := newViewPLI(nil, 0, discardLogger())
	p.request(now)
	if !p.nextAt().IsZero() || !p.last.IsZero() {
		t.Fatal("request sans PeerConnection ne doit rien programmer")
	}

	p = newViewPLI(nil, 1234, discardLogger())
	p.last = now
	if got := p.nextAt(); !got.Equal(now.Add(p.interval)) {
		t.Fatalf("nextAt=%v, attendu %v", got, now.Add(p.interval))
	}
}
