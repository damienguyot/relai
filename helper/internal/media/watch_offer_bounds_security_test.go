package media

import (
	"strings"
	"testing"
)

func TestStartViewRejectsOversizedOffer(t *testing.T) {
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	_, err := m.startView("st", "Nom", strings.Repeat("A", maxSignalingSDPBytes+1))
	if err == nil || !strings.Contains(err.Error(), "trop grande") {
		t.Fatalf("offre hors borne non rejetee avant creation: %v", err)
	}
}
