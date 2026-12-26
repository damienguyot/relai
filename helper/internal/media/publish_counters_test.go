package media

import (
	"testing"
)

func TestPublishCounterTrackerSamplesAndBackendSwitch(t *testing.T) {
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	p := &pubSession{}
	attemptA := &captureAttempt{enc: &childProc{}}
	attemptA.enc.capturedFrames.Store(5)
	p.videoAttempt = attemptA
	p.encodedFrames.Store(10)
	p.sentFrames.Store(4)
	p.sentBytes.Store(1000)
	p.frameTimeUs.Store(33000)
	p.pausedFrames.Store(1)
	p.droppedFrames.Store(2)
	p.audioPackets.Store(3)
	m.framesIn.Store(7)

	tracker := &publishCounterTracker{}
	gotAttempt, totals, deltas := tracker.read(m, p)
	if gotAttempt != attemptA {
		t.Fatal("tentative courante non retournee")
	}
	if totals.captured != 5 || totals.encoded != 10 || totals.sent != 4 || totals.bytes != 1000 ||
		totals.frameUs != 33000 || totals.paused != 1 || totals.dropped != 2 || totals.audio != 3 || totals.viewed != 7 {
		t.Fatalf("totaux initiaux = %+v", totals)
	}
	if deltas != totals {
		t.Fatalf("deltas initiaux = %+v, attendu %+v", deltas, totals)
	}

	attemptA.enc.capturedFrames.Store(8)
	p.encodedFrames.Store(15)
	p.sentFrames.Store(6)
	p.sentBytes.Store(1500)
	p.frameTimeUs.Store(50000)
	p.pausedFrames.Store(3)
	p.audioPackets.Store(5)
	m.framesIn.Store(9)
	_, totals, deltas = tracker.read(m, p)
	if deltas.captured != 3 || deltas.encoded != 5 || deltas.sent != 2 || deltas.bytes != 500 ||
		deltas.frameUs != 17000 || deltas.paused != 2 || deltas.dropped != 0 || deltas.audio != 2 || deltas.viewed != 2 {
		t.Fatalf("deltas apres progression = %+v", deltas)
	}
	if totals.captured != 8 || totals.encoded != 15 || totals.bytes != 1500 {
		t.Fatalf("totaux apres progression = %+v", totals)
	}

	attemptB := &captureAttempt{enc: &childProc{}}
	attemptB.enc.capturedFrames.Store(4)
	p.videoAttempt = attemptB
	p.encodedFrames.Store(18)
	_, totals, deltas = tracker.read(m, p)
	if deltas.captured != 4 {
		t.Fatalf("capture doit repartir a zero au changement de backend: delta=%d, attendu 4", deltas.captured)
	}
	if deltas.encoded != 3 {
		t.Fatalf("compteur de session doit rester cumulatif: delta=%d, attendu 3", deltas.encoded)
	}
	if totals.captured != 4 || totals.encoded != 18 {
		t.Fatalf("totaux apres changement de backend = %+v", totals)
	}

	p.videoAttempt = nil
	p.encodedFrames.Store(20)
	_, totals, deltas = tracker.read(m, p)
	if deltas.captured != 0 || totals.captured != 0 {
		t.Fatalf("tentative absente: totals.captured=%d delta.captured=%d", totals.captured, deltas.captured)
	}
	if deltas.encoded != 2 {
		t.Fatalf("delta encoded sans tentative = %d, attendu 2", deltas.encoded)
	}

	p.pausedFrames.Store(1)
	_, _, deltas = tracker.read(m, p)
	if deltas.paused != 1 {
		t.Fatalf("delta pause apres remise a zero = %d, attendu 1", deltas.paused)
	}
}
