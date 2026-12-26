package media

import "testing"

func TestPublishPauseState(t *testing.T) {
	m := New(Options{Logger: discardLogger()})
	m.SetPublishPaused(true)
	if m.Snapshot().PublishPaused {
		t.Fatalf("pause acceptee sans publication active")
	}
	m.mu.Lock()
	m.pub = &pubSession{}
	m.pubActive = true
	m.mu.Unlock()
	m.TogglePublishPause()
	if !m.Snapshot().PublishPaused {
		t.Fatalf("publication non marquee en pause")
	}
	m.SetPublishPaused(false)
	if m.Snapshot().PublishPaused {
		t.Fatalf("publication toujours en pause apres reprise")
	}
	m.mu.Lock()
	m.pub = nil
	m.pubActive = false
	m.mu.Unlock()
	m.SetPublishPaused(true)
	if m.Snapshot().PublishPaused {
		t.Fatalf("pause acceptee apres arret")
	}
}
