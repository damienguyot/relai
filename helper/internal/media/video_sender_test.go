package media

import (
	"bytes"
	"sync"
	"testing"
)

func TestVideoSendQueueCopiesAndPreservesOrder(t *testing.T) {
	q := newVideoSendQueue(4)
	src := []byte{1, 2, 3}
	if q.pushCopy(src) {
		t.Fatal("file vide ne doit rien abandonner")
	}
	src[0] = 9
	q.pushCopy([]byte{4, 5})
	q.close()
	first, ok := q.pop()
	if !ok || !bytes.Equal(first, []byte{1, 2, 3}) {
		t.Fatalf("premiere trame = %v ok=%v", first, ok)
	}
	second, ok := q.pop()
	if !ok || !bytes.Equal(second, []byte{4, 5}) {
		t.Fatalf("seconde trame = %v ok=%v", second, ok)
	}
	if _, ok := q.pop(); ok {
		t.Fatal("pop apres fermeture doit echouer")
	}
}

func TestVideoSendQueueDropsOldestWhenFull(t *testing.T) {
	q := newVideoSendQueue(2)
	if q.pushCopy([]byte{1}) || q.pushCopy([]byte{2}) {
		t.Fatal("file non pleine ne doit rien abandonner")
	}
	if !q.pushCopy([]byte{3}) {
		t.Fatal("file pleine doit abandonner la plus ancienne")
	}
	if got := q.droppedCount(); got != 1 {
		t.Fatalf("abandons = %d, attendu 1", got)
	}
	first, _ := q.pop()
	second, _ := q.pop()
	if !bytes.Equal(first, []byte{2}) || !bytes.Equal(second, []byte{3}) {
		t.Fatalf("trames restantes = %v, %v", first, second)
	}
}

func TestVideoSendQueueCloseWakesConsumer(t *testing.T) {
	q := newVideoSendQueue(1)
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, ok := q.pop(); ok {
			t.Error("pop doit echouer apres fermeture")
		}
		close(done)
	}()
	q.close()
	wg.Wait()
	<-done
}
