package media

// publishCounterValues regroupe les totaux ou les deltas des compteurs de
// publication. Les champs propres a la tentative de capture (captured,
// nativeDropped, nativeBnw, nativeSkipped) sont remis a zero quand le backend
// change ; les totaux de session (encoded, sent, bytes, etc.) restent
// cumulatifs.
type publishCounterValues struct {
	captured      uint64
	encoded       uint64
	sent          uint64
	bytes         uint64
	frameUs       uint64
	paused        uint64
	dropped       uint64
	nativeDropped uint64
	nativeBnw     uint64
	nativeSkipped uint64
	audio         uint64
	viewed        uint64
}

// publishCounterTracker centralise la lecture des compteurs de publication et
// le calcul des deltas par intervalle pour le journal debug et les
// statistiques. Chaque consommateur possede son propre tracker (les boucles
// sont independantes).
type publishCounterTracker struct {
	lastAttempt *captureAttempt
	last        publishCounterValues
}

func (t *publishCounterTracker) read(m *Manager, p *pubSession) (*captureAttempt, publishCounterValues, publishCounterValues) {
	p.videoMu.Lock()
	attempt := p.videoAttempt
	p.videoMu.Unlock()
	if attempt != t.lastAttempt {
		t.lastAttempt = attempt
		t.last.captured = 0
		t.last.nativeDropped = 0
		t.last.nativeBnw = 0
		t.last.nativeSkipped = 0
	}
	totals := publishCounterValues{
		encoded: p.encodedFrames.Load(),
		sent:    p.sentFrames.Load(),
		bytes:   p.sentBytes.Load(),
		frameUs: p.frameTimeUs.Load(),
		paused:  p.pausedFrames.Load(),
		dropped: p.droppedFrames.Load(),
		audio:   p.audioPackets.Load(),
		viewed:  m.framesIn.Load(),
	}
	if attempt != nil {
		if attempt.native != nil {
			st := attempt.native.stats()
			totals.captured = st.Captured
			totals.nativeDropped = st.Dropped
			totals.nativeBnw = st.BufferNotWritable
			totals.nativeSkipped = st.CaptureSkipped
		} else if attempt.enc != nil {
			totals.captured = attempt.enc.capturedFrames.Load()
		}
	}
	deltas := publishCounterValues{
		captured:      deltaUint64(totals.captured, t.last.captured),
		encoded:       deltaUint64(totals.encoded, t.last.encoded),
		sent:          deltaUint64(totals.sent, t.last.sent),
		bytes:         deltaUint64(totals.bytes, t.last.bytes),
		frameUs:       deltaUint64(totals.frameUs, t.last.frameUs),
		paused:        deltaUint64(totals.paused, t.last.paused),
		dropped:       deltaUint64(totals.dropped, t.last.dropped),
		nativeDropped: deltaUint64(totals.nativeDropped, t.last.nativeDropped),
		nativeBnw:     deltaUint64(totals.nativeBnw, t.last.nativeBnw),
		nativeSkipped: deltaUint64(totals.nativeSkipped, t.last.nativeSkipped),
		audio:         deltaUint64(totals.audio, t.last.audio),
		viewed:        deltaUint64(totals.viewed, t.last.viewed),
	}
	t.last = totals
	return attempt, totals, deltas
}
