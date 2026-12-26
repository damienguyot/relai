package media

import "sync"

// videoSendQueue borne la file entre la lecture stdout ffmpeg et
// TrackLocalStaticSample.WriteSample. Si l'ecriture WebRTC ralentit ou bloque,
// la file conserve les dernieres trames (drop-oldest) au lieu de remplir le
// tube stdout et de figer ffmpeg, la capture et l'encodeur.
type videoSendQueue struct {
	mu      sync.Mutex
	cond    *sync.Cond
	frames  [][]byte
	max     int
	closed  bool
	dropped uint64
}

func newVideoSendQueue(max int) *videoSendQueue {
	if max < 1 {
		max = 1
	}
	q := &videoSendQueue{max: max}
	q.cond = sync.NewCond(&q.mu)
	return q
}

// pushCopy copie la trame (les lecteurs IVF/H264 reutilisent leur buffer) et
// l'ajoute a la file. Si la file est pleine, la trame la plus ancienne est
// abandonnee. Retourne vrai si une trame a ete abandonnee.
func (q *videoSendQueue) pushCopy(frame []byte) bool {
	cp := append([]byte(nil), frame...)
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return true
	}
	dropped := false
	if len(q.frames) >= q.max {
		q.frames = q.frames[1:]
		q.dropped++
		dropped = true
	}
	q.frames = append(q.frames, cp)
	q.cond.Signal()
	return dropped
}

func (q *videoSendQueue) pop() ([]byte, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.frames) == 0 && !q.closed {
		q.cond.Wait()
	}
	if len(q.frames) == 0 {
		return nil, false
	}
	frame := q.frames[0]
	q.frames = q.frames[1:]
	return frame, true
}

func (q *videoSendQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.cond.Broadcast()
	q.mu.Unlock()
}

func (q *videoSendQueue) droppedCount() uint64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.dropped
}
