package media

import (
	"os"
	"runtime"
	"sync"
	"testing"
	"time"

	"relai/helper/internal/protocol"
)

func TestViewOfferFloodKeepsOneSessionAndReleasesOnLeave(t *testing.T) {
	offerBytes, err := os.ReadFile("testdata/official_offer.sdp")
	if err != nil {
		t.Fatal(err)
	}
	offer := string(offerBytes)
	oldGather := viewAnswerGatherTimeout
	viewAnswerGatherTimeout = 50 * time.Millisecond
	t.Cleanup(func() { viewAnswerGatherTimeout = oldGather })

	var mu sync.Mutex
	answers := 0
	host := &testHost{
		mu: &mu,
		answerFn: func(protocol.AnswerPayload) error {
			mu.Lock()
			answers++
			mu.Unlock()
			return nil
		},
	}
	m := New(Options{Logger: discardLogger(), NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	baseline := runtime.NumGoroutine()
	m.mu.Lock()
	m.viewID = "st"
	m.viewName = "Nom"
	m.mu.Unlock()

	const offers = 16
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range offers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			m.OnViewOffer("st", offer)
		}()
	}
	close(start)
	wg.Wait()
	time.Sleep(500 * time.Millisecond)
	mu.Lock()
	got := answers
	mu.Unlock()
	if got > 1 {
		t.Fatalf("renegociations simultanees acceptees = %d, attendu au plus 1", got)
	}

	m.Leave()
	deadline := time.Now().Add(3 * time.Second)
	for runtime.NumGoroutine() > baseline+12 {
		if time.Now().After(deadline) {
			t.Fatalf("sessions de visionnage non liberees: goroutines baseline=%d apres=%d", baseline, runtime.NumGoroutine())
		}
		time.Sleep(20 * time.Millisecond)
	}
}
