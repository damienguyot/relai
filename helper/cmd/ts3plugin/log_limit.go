package main

import (
	"os"
	"sync"
)

// pluginLogMaxBytes borne plugin.log : des lignes rx/tx issues du reseau sont
// journalisees meme hors mode Logging (toute ligne contenant "stream"), donc
// un pair ou serveur distant peut sinon remplir le disque de l'utilisateur.
const pluginLogMaxBytes int64 = 4 << 20

type cappedLogWriter struct {
	mu      sync.Mutex
	f       *os.File
	limit   int64
	written int64
}

func newCappedLogWriter(f *os.File, limit int64) *cappedLogWriter {
	w := &cappedLogWriter{f: f, limit: limit}
	if f != nil {
		if st, err := f.Stat(); err == nil {
			w.written = st.Size()
		}
	}
	return w
}

func (w *cappedLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil || w.limit <= 0 {
		return len(p), nil
	}
	original := len(p)
	if w.written >= w.limit {
		return original, nil
	}
	if remaining := w.limit - w.written; int64(len(p)) > remaining {
		p = p[:remaining]
	}
	n, err := w.f.Write(p)
	w.written += int64(n)
	if err != nil {
		return n, err
	}
	return original, nil
}
