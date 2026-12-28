package media

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pion/turn/v5"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

func startLocalTURNRelay(t *testing.T) (string, string, string) {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ecoute TURN: %v", err)
	}
	const user, pass, realm = "relai-net", "secret-net", "relai.local"
	server, err := turn.NewServer(turn.ServerConfig{
		Realm: realm,
		AuthHandler: func(ra *turn.RequestAttributes) (string, []byte, bool) {
			if ra.Username != user {
				return "", nil, false
			}
			return ra.Username, turn.GenerateAuthKey(ra.Username, realm, pass), true
		},
		PacketConnConfigs: []turn.PacketConnConfig{{
			PacketConn: conn,
			RelayAddressGenerator: &turn.RelayAddressGeneratorStatic{
				RelayAddress: net.ParseIP("127.0.0.1"),
				Address:      "127.0.0.1",
			},
		}},
	})
	if err != nil {
		_ = conn.Close()
		t.Fatalf("serveur TURN local: %v", err)
	}
	t.Cleanup(func() {
		_ = server.Close()
		_ = conn.Close()
	})
	return conn.LocalAddr().String(), user, pass
}

func waitPeerState(t *testing.T, pc *webrtc.PeerConnection, want webrtc.PeerConnectionState, timeout time.Duration) {
	t.Helper()
	state := make(chan webrtc.PeerConnectionState, 8)
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		select {
		case state <- st:
		default:
		}
	})
	if pc.ConnectionState() == want {
		return
	}
	deadline := time.After(timeout)
	for {
		select {
		case st := <-state:
			if st == want {
				return
			}
			if st == webrtc.PeerConnectionStateFailed {
				t.Fatalf("PeerConnection en echec vers %s", want)
			}
		case <-deadline:
			t.Fatalf("PeerConnection etat %s non atteint (actuel=%s)", want, pc.ConnectionState())
		}
	}
}

func waitNominatedCandidateTypes(t *testing.T, pc *webrtc.PeerConnection) (localType, remoteType string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		stats := pc.GetStats()
		candidates := map[string]webrtc.ICECandidateStats{}
		for _, report := range stats {
			if c, ok := report.(webrtc.ICECandidateStats); ok {
				candidates[c.ID] = c
			}
		}
		for _, report := range stats {
			pair, ok := report.(webrtc.ICECandidatePairStats)
			if !ok || !pair.Nominated {
				continue
			}
			local, okL := candidates[pair.LocalCandidateID]
			remote, okR := candidates[pair.RemoteCandidateID]
			if okL && okR {
				return local.CandidateType.String(), remote.CandidateType.String()
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("paire ICE nominee introuvable dans les statistiques")
		}
		time.Sleep(30 * time.Millisecond)
	}
}

func TestLocalTURNRelayCarriesPublishMedia(t *testing.T) {
	turnAddr, user, pass := startLocalTURNRelay(t)
	iceServers := func() []ICEServer {
		return []ICEServer{{
			URLs:       []string{"turn:" + turnAddr + "?transport=udp"},
			Username:   user,
			Credential: pass,
		}}
	}
	pubM := New(Options{Logger: discardLogger(), ForceRelay: true, ICEServers: iceServers})
	t.Cleanup(pubM.Close)
	viewM := New(Options{Logger: discardLogger(), ForceRelay: true, ICEServers: iceServers})
	t.Cleanup(viewM.Close)

	pubPC, err := pubM.newPublishPC("vp8")
	if err != nil {
		t.Fatalf("newPublishPC: %v", err)
	}
	t.Cleanup(func() { _ = pubPC.Close() })
	info := videoCodecInfoFor("vp8")
	vt, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{
		MimeType: info.Mime, ClockRate: 90000, SDPFmtpLine: info.Fmtp,
	}, "video", "relai")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := addSendOnlyTrack(pubPC, vt); err != nil {
		t.Fatal(err)
	}
	offer, err := pubPC.CreateOffer(&webrtc.OfferOptions{OfferAnswerOptions: webrtc.OfferAnswerOptions{ICETricklingSupported: true}})
	if err != nil {
		t.Fatal(err)
	}
	gatherPub := webrtc.GatheringCompletePromise(pubPC)
	if err := pubPC.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-gatherPub:
	case <-time.After(5 * time.Second):
		t.Fatal("collecte ICE publieur trop lente")
	}
	pubSDP := pubPC.LocalDescription().SDP
	if !strings.Contains(pubSDP, "typ relay") || strings.Contains(pubSDP, "typ host") {
		t.Fatalf("offre publieur non relay-only:\n%s", pubSDP)
	}

	viewPC, err := viewM.newViewPC()
	if err != nil {
		t.Fatalf("newViewPC: %v", err)
	}
	t.Cleanup(func() { _ = viewPC.Close() })
	received := make(chan struct{}, 1)
	viewPC.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if track.Kind() != webrtc.RTPCodecTypeVideo {
			return
		}
		if _, _, err := track.ReadRTP(); err == nil {
			select {
			case received <- struct{}{}:
			default:
			}
		}
	})
	if err := viewPC.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: pubSDP}); err != nil {
		t.Fatalf("offre appliquee: %v", err)
	}
	answer, err := viewPC.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gatherView := webrtc.GatheringCompletePromise(viewPC)
	if err := viewPC.SetLocalDescription(answer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-gatherView:
	case <-time.After(5 * time.Second):
		t.Fatal("collecte ICE spectateur trop lente")
	}
	answerSDP := viewPC.LocalDescription().SDP
	if strings.Contains(answerSDP, "typ host") {
		t.Fatalf("reponse spectateur avec candidat host:\n%s", answerSDP)
	}
	if err := pubPC.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answerSDP}); err != nil {
		t.Fatalf("reponse appliquee: %v", err)
	}
	waitPeerState(t, pubPC, webrtc.PeerConnectionStateConnected, 10*time.Second)
	waitPeerState(t, viewPC, webrtc.PeerConnectionStateConnected, 10*time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		select {
		case <-received:
			localType, remoteType := waitNominatedCandidateTypes(t, pubPC)
			if localType != "relay" || remoteType != "relay" {
				t.Fatalf("paire ICE nominee non relay: local=%s distant=%s", localType, remoteType)
			}
			t.Logf("TURN local valide: media VP8 recue via relay (%s -> %s)", localType, remoteType)
			return
		case <-ctx.Done():
			t.Fatal("aucune trame VP8 recue via le relais TURN local")
		default:
			if err := vt.WriteSample(media.Sample{Data: []byte{0x10, 0x00, 0x00}, Duration: 33 * time.Millisecond}); err != nil {
				t.Fatalf("envoi trame VP8: %v", err)
			}
			time.Sleep(33 * time.Millisecond)
		}
	}
}
