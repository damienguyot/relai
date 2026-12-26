//go:build real

package media

import (
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pion/turn/v5"
	"github.com/pion/webrtc/v4"
)

func startLocalTURNServer(t *testing.T) (string, string, string) {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ecoute TURN: %v", err)
	}
	const user, pass, realm = "relai-test", "secret-test", "relai.local"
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

func TestRealLocalTURNAllocationAndRelayPolicy(t *testing.T) {
	turnAddr, user, pass := startLocalTURNServer(t)
	echoConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echoConn.Close()
	go func() {
		buf := make([]byte, 1500)
		for {
			n, addr, rerr := echoConn.ReadFrom(buf)
			if rerr != nil {
				return
			}
			_, _ = echoConn.WriteTo(buf[:n], addr)
		}
	}()
	clientConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer clientConn.Close()
	client, err := turn.NewClient(&turn.ClientConfig{
		STUNServerAddr: turnAddr, TURNServerAddr: turnAddr,
		Username: user, Password: pass, Realm: "relai.local", Conn: clientConn,
	})
	if err != nil {
		t.Fatalf("client TURN: %v", err)
	}
	if err := client.Listen(); err != nil {
		t.Fatalf("client TURN listen: %v", err)
	}
	defer client.Close()
	relay, err := client.Allocate()
	if err != nil {
		t.Fatalf("allocation TURN: %v", err)
	}
	defer relay.Close()
	if err := client.CreatePermission(echoConn.LocalAddr()); err != nil {
		t.Fatalf("permission TURN: %v", err)
	}
	payload := []byte("relai-turn-relay")
	if _, err := relay.WriteTo(payload, echoConn.LocalAddr()); err != nil {
		t.Fatalf("envoi relaye: %v", err)
	}
	_ = relay.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 64)
	n, _, err := relay.ReadFrom(buf)
	if err != nil {
		t.Fatalf("lecture relayee: %v", err)
	}
	if string(buf[:n]) != string(payload) {
		t.Fatalf("echo relaye = %q, attendu %q", buf[:n], payload)
	}

	m := New(Options{
		Logger:     discardLogger(),
		ForceRelay: true,
		ICEServers: func() []ICEServer {
			return []ICEServer{{URLs: []string{"turn:" + turnAddr + "?transport=udp"}, Username: user, Credential: pass}}
		},
	})
	defer m.Close()
	pc, err := m.newPublishPC("vp8")
	if err != nil {
		t.Fatalf("PeerConnection avec TURN local: %v", err)
	}
	defer func() { _ = pc.Close() }()
	info := videoCodecInfoFor("vp8")
	vt, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{
		MimeType: info.Mime, ClockRate: 90000, SDPFmtpLine: info.Fmtp,
	}, "video", "relai")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := addSendOnlyTrack(pc, vt); err != nil {
		t.Fatal(err)
	}
	at, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: opusFmtp,
	}, "audio", "relai")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := addSendOnlyTrack(pc, at); err != nil {
		t.Fatal(err)
	}
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatalf("offre: %v", err)
	}
	gather := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		t.Fatalf("description locale: %v", err)
	}
	select {
	case <-gather:
	case <-time.After(5 * time.Second):
		t.Fatal("collecte ICE TURN locale trop lente")
	}
	sdp := pc.LocalDescription().SDP
	if !strings.Contains(sdp, "typ relay") {
		t.Fatalf("aucun candidat relay TURN dans l'offre:\n%s", sdp)
	}
	hostCount := strings.Count(sdp, "typ host")
	if hostCount != 0 {
		t.Fatalf("ForceRelay doit interdire les candidats host, obtenu %d:\n%s", hostCount, sdp)
	}
	t.Logf("TURN local valide: allocation UDP + candidat relay-only (%s)", turnAddr)
}
