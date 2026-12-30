package media

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/pion/webrtc/v4"
)

func TestCandidateUfragExtraction(t *testing.T) {
	cases := []struct {
		name      string
		candidate string
		want      string
	}{
		{
			name:      "extension ufrag",
			candidate: "candidate:1 1 UDP 2122260223 192.0.2.1 50000 typ host ufrag Ytfa",
			want:      "Ytfa",
		},
		{
			name:      "sans extension",
			candidate: "candidate:1 1 UDP 2122260223 192.0.2.1 50000 typ host",
			want:      "",
		},
		{
			name:      "ufrag en fin de ligne",
			candidate: "candidate:1 1 udp 2122260223 192.0.2.1 50000 typ srflx raddr 10.0.0.1 rport 50000 generation 0 ufrag Ab12",
			want:      "Ab12",
		},
	}
	for _, tc := range cases {
		if got := candidateUfrag(tc.candidate); got != tc.want {
			t.Errorf("%s: candidateUfrag = %q, attendu %q", tc.name, got, tc.want)
		}
	}
}

func TestSDPUfragsDeduplicatesSessionAndMedia(t *testing.T) {
	sdp := "v=0\r\na=ice-ufrag:Main\r\nm=video 9 UDP/TLS/RTP/SAVPF 96\r\na=ice-ufrag:Main\r\n" +
		"m=audio 9 UDP/TLS/RTP/SAVPF 111\r\na=ice-ufrag:Audio\r\n"
	got := sdpUfrags(sdp)
	want := []string{"Main", "Audio"}
	if len(got) != len(want) {
		t.Fatalf("sdpUfrags = %v, attendu %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sdpUfrags = %v, attendu %v", got, want)
		}
	}
}

func TestStaleCandidateReportsExplicitUfragMismatch(t *testing.T) {
	offerBytes, err := os.ReadFile("testdata/official_offer.sdp")
	if err != nil {
		t.Fatal(err)
	}
	offer := string(offerBytes)
	active := sdpUfrags(offer)
	if len(active) == 0 {
		t.Fatal("offre de test sans ice-ufrag")
	}

	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	pc, err := m.newViewPC()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		t.Fatal(err)
	}

	if err := staleIceCandidateError(pc, "candidate:1 1 UDP 1 192.0.2.1 50000 typ host ufrag "+active[0]); err != nil {
		t.Fatalf("candidat de la session active rejete: %v", err)
	}
	err = staleIceCandidateError(pc, "candidate:1 1 UDP 1 192.0.2.1 50000 typ host ufrag Ytfa")
	if err == nil {
		t.Fatal("candidat avec ufrag perime accepte")
	}
	msg := err.Error()
	for _, want := range []string{"Ytfa", active[0], "session precedente"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message explicite sans %q: %s", want, msg)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := &viewSession{id: "st", pc: pc, ctx: ctx, cancel: cancel, remote: true}
	m.mu.Lock()
	m.view = s
	m.viewID = "st"
	m.mu.Unlock()
	m.addViewCandidate(s, stream.IceCandidate{
		Candidate: "candidate:1 1 UDP 1 192.0.2.1 50000 typ host ufrag Ytfa",
	})
	m.mu.Lock()
	got := m.viewStatus
	m.mu.Unlock()
	if !strings.HasPrefix(got, p2pConnectionErrorStatus+" (err: ") || !strings.Contains(got, "Ytfa") {
		t.Fatalf("statut lecteur = %q, attendu libelle P2P avec err", got)
	}
}
