package media

import (
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/pion/webrtc/v4"

	"relai/helper/internal/protocol"
)

type noticeHandler struct{ ch chan string }

func (h noticeHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h noticeHandler) Handle(_ context.Context, r slog.Record) error {
	select {
	case h.ch <- r.Message:
	default:
	}
	return nil
}
func (h noticeHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h noticeHandler) WithGroup(string) slog.Handler      { return h }

func newNoticeLogger() (*slog.Logger, chan string) {
	ch := make(chan string, 64)
	return slog.New(noticeHandler{ch: ch}), ch
}

func waitLog(ch <-chan string, want string) bool {
	deadline := time.After(2 * time.Second)
	for {
		select {
		case msg := <-ch:
			if strings.Contains(msg, want) {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

func newTestPubSession(t *testing.T, codec string) *pubSession {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	info := videoCodecInfoFor(codec)
	vt, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: info.Mime, ClockRate: 90000, SDPFmtpLine: info.Fmtp}, "video", "relai")
	if err != nil {
		t.Fatal(err)
	}
	at, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: opusFmtp}, "audio", "relai")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cancel)
	return &pubSession{
		ctx: ctx, cancel: cancel, name: "test", codec: codec,
		encoder:    encoderPlan{Codec: codec, Encoder: info.SoftwareEncoder},
		videoTrack: vt, audioTrack: at,
		peers: map[string]*pubPeer{}, pending: map[string]*pubPeer{},
	}
}

func TestPublishPeerConnectionRefreshesOnConnected(t *testing.T) {
	changes := 0
	m := New(Options{Logger: discardLogger(), NoNetwork: true, OnChange: func() { changes++ }})
	t.Cleanup(m.Close)
	m.onPublishPeerConnectionState("r1", webrtc.PeerConnectionStateConnecting)
	if changes != 0 {
		t.Fatalf("OnChange appele avant connexion : %d", changes)
	}
	m.onPublishPeerConnectionState("r1", webrtc.PeerConnectionStateConnected)
	if changes != 1 {
		t.Fatalf("OnChange attendu une fois sur connexion WebRTC : %d", changes)
	}
}

func TestCoverAcceptRequestAndPublishPeers(t *testing.T) {
	var actions []string
	var mu sync.Mutex
	host := &testHost{mu: &mu, actions: &actions}
	logger, logs := newNoticeLogger()
	m := New(Options{Logger: logger, NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	// AcceptRequest sans publication : refus asynchrone.
	m.AcceptRequest(protocol.JoinRequest{RequestID: "r0"})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		found := false
		for _, a := range actions {
			if a == "denyRequest" {
				found = true
			}
		}
		mu.Unlock()
		if found {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	// acceptRequest nominal avec PeerConnection locale (sans reseau).
	oldTimeout := peerGatherTimeout
	peerGatherTimeout = 25 * time.Millisecond
	t.Cleanup(func() { peerGatherTimeout = oldTimeout })
	pub := newTestPubSession(t, "vp8")
	m.mu.Lock()
	m.pub = pub
	m.mu.Unlock()
	m.acceptRequest(pub, protocol.JoinRequest{RequestID: "r1", Viewer: protocol.Viewer{ClientID: 7}})
	pub.mu.Lock()
	_, hasPending := pub.pending["r1"]
	peer := pub.peers["c7"]
	pub.mu.Unlock()
	if hasPending || peer == nil || peer.peerID != "c7" {
		t.Fatalf("peer non ajoute: pending=%v peer=%+v", hasPending, peer)
	}
	if peer.pc != nil {
		_ = peer.pc.Close()
	}
	// Erreur de l'appel acceptRequest.
	mErr := New(Options{Logger: discardLogger(), NoNetwork: true, Host: &testHost{
		acceptRequestFn: func(protocol.AcceptPayload) (protocol.AcceptData, error) {
			return protocol.AcceptData{}, errors.New("refus")
		},
	}})
	t.Cleanup(mErr.Close)
	pub2 := newTestPubSession(t, "vp8")
	mErr.mu.Lock()
	mErr.pub = pub2
	mErr.mu.Unlock()
	mErr.acceptRequest(pub2, protocol.JoinRequest{RequestID: "r2"})
	pub2.mu.Lock()
	if len(pub2.pending) != 0 || len(pub2.peers) != 0 {
		pub2.mu.Unlock()
		t.Fatal("peer conserve apres erreur acceptRequest")
	}
	pub2.mu.Unlock()
	// Reponse invalide (sans peerId) : denyRequest.
	denied := false
	mBad := New(Options{Logger: discardLogger(), NoNetwork: true, Host: &testHost{
		acceptRequestFn: func(protocol.AcceptPayload) (protocol.AcceptData, error) {
			return protocol.AcceptData{}, nil
		},
		denyRequestFn: func(protocol.DenyPayload) error {
			mu.Lock()
			denied = true
			mu.Unlock()
			return nil
		},
	}})
	t.Cleanup(mBad.Close)
	pub3 := newTestPubSession(t, "vp8")
	mBad.mu.Lock()
	mBad.pub = pub3
	mBad.mu.Unlock()
	mBad.acceptRequest(pub3, protocol.JoinRequest{RequestID: "r3"})
	mu.Lock()
	gotDenied := denied
	mu.Unlock()
	if !gotDenied {
		t.Fatal("denyRequest attendu sur reponse invalide")
	}

	// drainRTCP et addSendOnlyTrack.
	pc, err := m.newPublishPC("vp8")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := pc.AddTransceiverFromTrack(pub.videoTrack, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionSendonly})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		drainRTCP(tr.Sender())
		close(done)
	}()
	_ = pc.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("drainRTCP ne s'arrete pas apres fermeture")
	}
	pc2, err := m.newViewPC()
	if err != nil {
		t.Fatal(err)
	}
	tr2, err := addSendOnlyTrack(pc2, pub.videoTrack)
	if err != nil || tr2 == nil {
		t.Fatalf("addSendOnlyTrack = %v %v", tr2, err)
	}
	_ = pc2.Close()

	// findPubPeer.
	if m.findPubPeer("absent") != nil {
		t.Fatal("findPubPeer sans pub doit renvoyer nil")
	}
	pub.mu.Lock()
	peerPc, err := m.newPublishPC("vp8")
	if err != nil {
		t.Fatal(err)
	}
	p := &pubPeer{peerID: "c9", pc: peerPc}
	pub.peers["c9"] = p
	pub.mu.Unlock()
	if m.findPubPeer("c9") != p {
		t.Fatal("findPubPeer doit trouver le pair")
	}
	// OnPublishAnswer : pair absent (stockage precoce) puis pair present.
	m.OnPublishAnswer("early", "v=0")
	m.mu.Lock()
	if m.earlyAnswers["early"] != "v=0" {
		m.mu.Unlock()
		t.Fatal("early answer non stockee")
	}
	m.mu.Unlock()
	m.OnPublishAnswer("c9", "sdp invalide")
	if !waitLog(logs, "reponse SDP editeur") {
		t.Fatal("echec SetRemoteDescription non journalise")
	}
	// OnPublishCandidate : pair absent, puis present non pret, puis pret.
	m.OnPublishCandidate("early", stream.IceCandidate{Candidate: "c"})
	m.mu.Lock()
	if len(m.earlyCands["early"]) != 1 {
		m.mu.Unlock()
		t.Fatal("early candidate non stockee")
	}
	m.mu.Unlock()
	m.OnPublishCandidate("c9", stream.IceCandidate{Candidate: "c"})
	p.mu.Lock()
	if len(p.remoteQ) != 1 {
		p.mu.Unlock()
		t.Fatal("candidat distant non mis en attente")
	}
	p.remoteSet = true
	p.pc = nil
	p.mu.Unlock()
	m.OnPublishCandidate("c9", stream.IceCandidate{Candidate: "d"})

	// OnPublishViewerClosed : retire le pair.
	m.OnPublishViewerClosed("c9")
	if m.findPubPeer("c9") != nil {
		t.Fatal("pair non retire")
	}
	// OnPublishEnded : libere l'etat.
	pub.audioEnc = &childProc{cmd: &exec.Cmd{}}
	m.OnPublishEnded()
	if m.Snapshot().PublishActive {
		t.Fatal("publication non terminee")
	}
	// OnPublishEnded sans publication.
	m.OnPublishEnded()
	_ = peerPc.Close()
}

func TestCoverPublishLifecycleAndUpdate(t *testing.T) {
	helperExe := testHelperExe(t)
	var mu sync.Mutex
	var actions []string
	m := New(Options{
		Logger: discardLogger(), NoNetwork: true,
		Host: &testHost{
			mu: &mu, actions: &actions,
			publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
				return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
			},
		},
	})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, helperExe)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ivf")
	// StartPublish deja actif : ignore.
	m.mu.Lock()
	m.pubActive = true
	m.mu.Unlock()
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}})
	m.mu.Lock()
	m.pubActive = false
	m.mu.Unlock()
	// Demarrage avec valeurs par defaut et materiel demande indisponible.
	startBefore := time.Now().UnixMilli()
	m.StartPublish(PublishOptions{
		Name: "Nom", Source: CaptureSource{Kind: "test"}, Hardware: true,
		Accessibility: 0, ViewerLimit: -1, FPS: 0, Bitrate: 0, MasterVolume: 0, AudioMode: "",
	})
	deadline := time.Now().Add(4 * time.Second)
	for !m.Snapshot().PublishActive && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	snap := m.Snapshot()
	if !snap.PublishActive || snap.PublishBitrate != 2500000 || snap.PublishFPS != 30 ||
		snap.PublishAccessibility != 1 || snap.PublishViewerLimit != 0 {
		t.Fatalf("snapshot publication = %+v", snap)
	}
	if snap.PublishStartedAt < startBefore || snap.PublishStartedAt > time.Now().UnixMilli() {
		t.Fatalf("publishStartedAt = %d (debut attendu >= %d)", snap.PublishStartedAt, startBefore)
	}
	startedAt := snap.PublishStartedAt
	// Attendre au moins une frame encodee.
	deadline = time.Now().Add(2 * time.Second)
	for m.framesOut.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if m.framesOut.Load() == 0 {
		t.Fatal("aucune trame encodee")
	}
	// UpdatePublish : valeurs invalides ignorees puis changement d'encodeur.
	if err := m.UpdatePublish(PublishUpdate{Name: "  ", Accessibility: 0, ViewerLimit: 0, Bitrate: 0, FPS: 121, Resolution: ""}); err != nil {
		t.Fatal(err)
	}
	if err := m.UpdatePublish(PublishUpdate{Name: "Nouveau", Accessibility: 2, ViewerLimit: 3, Bitrate: 900000, FPS: 15, Resolution: "480p"}); err != nil {
		t.Fatal(err)
	}
	snap = m.Snapshot()
	if snap.PublishName != "Nouveau" || snap.PublishAccessibility != 2 || snap.PublishViewerLimit != 3 ||
		snap.PublishBitrate != 900000 || snap.PublishFPS != 15 || snap.PublishResolution != "480p" {
		t.Fatalf("snapshot apres update = %+v", snap)
	}
	if snap.PublishStartedAt != startedAt {
		t.Fatalf("publishStartedAt modifie par update: %d != %d", snap.PublishStartedAt, startedAt)
	}
	// Pause et reprise.
	m.SetPublishPaused(true)
	if !m.Snapshot().PublishPaused {
		t.Fatal("pause non appliquee")
	}
	m.SetPublishPaused(false)
	// Arret avec publication active : envoie publishStop.
	m.StopPublish()
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		found := false
		for _, a := range actions {
			if a == "publishStop" {
				found = true
			}
		}
		mu.Unlock()
		if found {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if snap := m.Snapshot(); snap.PublishActive || snap.PublishStartedAt != 0 {
		t.Fatalf("publication encore active apres StopPublish: %+v", snap)
	}
}

func TestCoverPublishFailurePaths(t *testing.T) {
	helperExe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ivf")
	// Echec ffmpeg introuvable.
	mNoFF := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(mNoFF.Close)
	setManagerFFmpeg(mNoFF, "")
	mNoFF.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && !strings.HasPrefix(mNoFF.Snapshot().PublishStatus, "Echec") {
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.Contains(mNoFF.Snapshot().PublishStatus, "introuvable") {
		t.Fatalf("statut sans ffmpeg = %q", mNoFF.Snapshot().PublishStatus)
	}
	if mNoFF.Snapshot().PublishStartedAt != 0 {
		t.Fatalf("publishStartedAt non efface apres echec: %+v", mNoFF.Snapshot())
	}

	// Echec publishStart cote TS6 : libere l'encodeur.
	mCallErr := New(Options{Logger: discardLogger(), NoNetwork: true, Host: &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			return protocol.PublishData{}, errors.New("serveur refuse")
		},
	}})
	t.Cleanup(mCallErr.Close)
	setManagerFFmpeg(mCallErr, helperExe)
	mCallErr.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !strings.HasPrefix(mCallErr.Snapshot().PublishStatus, "Echec") {
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.Contains(mCallErr.Snapshot().PublishStatus, "serveur refuse") {
		t.Fatalf("statut erreur publishStart = %q", mCallErr.Snapshot().PublishStatus)
	}
	if mCallErr.Snapshot().PublishStartedAt != 0 {
		t.Fatalf("publishStartedAt conserve apres refus serveur: %+v", mCallErr.Snapshot())
	}

	// Audio demande en mode selected sans application : partage continue sans audio.
	mAudioWarn := New(Options{Logger: discardLogger(), NoNetwork: true, Host: &testHost{}})
	t.Cleanup(mAudioWarn.Close)
	setManagerFFmpeg(mAudioWarn, helperExe)
	mAudioWarn.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, Audio: true, AudioMode: "selected"})
	deadline = time.Now().Add(2 * time.Second)
	for !mAudioWarn.Snapshot().PublishActive && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !mAudioWarn.Snapshot().PublishActive {
		t.Fatalf("publication audio degradee inactive: %+v", mAudioWarn.Snapshot())
	}
	mAudioWarn.StopPublish()

	// UpdatePublish echec de redemarrage encodeur.
	mUpdErr := New(Options{Logger: discardLogger(), NoNetwork: true, Host: &testHost{}})
	t.Cleanup(mUpdErr.Close)
	pub := newTestPubSession(t, "vp8")
	setManagerFFmpeg(mUpdErr, helperExe+".absent")
	mUpdErr.mu.Lock()
	mUpdErr.pub = pub
	mUpdErr.pubActive = true
	mUpdErr.pubOpts = PublishOptions{Name: "x", Source: CaptureSource{Kind: "test"}, Bitrate: 100, FPS: 30}
	mUpdErr.mu.Unlock()
	if err := mUpdErr.UpdatePublish(PublishUpdate{Bitrate: 200}); err == nil || !strings.Contains(err.Error(), "capture video") {
		t.Fatalf("UpdatePublish erreur encodeur = %v", err)
	}
	// StopPublish d'une session non active.
	mUpdErr.StopPublish()

	// startPubVideo avec ancien encodeur a remplacer et pause.
	mSV := New(Options{
		Logger: discardLogger(), NoNetwork: true,
		Host: &testHost{},
	})
	t.Cleanup(mSV.Close)
	setManagerFFmpeg(mSV, helperExe)
	p := &pubSession{
		ctx: context.Background(), cancel: func() {}, codec: "vp8",
		encoder: encoderPlan{Codec: "vp8", Encoder: "libvpx"}, videoTrack: pub.videoTrack,
		videoAttempt: &captureAttempt{cancel: func() {}, enc: &childProc{cmd: &exec.Cmd{}}, backend: captureBackendGDIGrab},
		peers:        map[string]*pubPeer{}, pending: map[string]*pubPeer{},
	}
	mSV.pubPaused.Store(true)
	if err := mSV.startPubVideo(p, PublishOptions{Source: CaptureSource{Kind: "test"}, FPS: 0}); err != nil {
		t.Fatalf("startPubVideo pause: %v", err)
	}
	time.Sleep(40 * time.Millisecond)
	p.stopVideo()
	// startPubVideo encodeur introuvable.
	pBad := &pubSession{ctx: context.Background(), cancel: func() {}, codec: "vp8", encoder: encoderPlan{Codec: "vp8", Encoder: "libvpx"}, videoTrack: pub.videoTrack}
	mBadSV := New(Options{Logger: discardLogger(), NoNetwork: true})
	setManagerFFmpeg(mBadSV, helperExe+".absent")
	if err := mBadSV.startPubVideo(pBad, PublishOptions{Source: CaptureSource{Kind: "test"}}); err == nil {
		t.Fatal("startPubVideo sans ffmpeg doit echouer")
	}
	// startPubVideo avec sortie invalide : log erreur de lecture.
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-pcm")
	mSV.pubPaused.Store(false)
	pErr := &pubSession{ctx: context.Background(), cancel: func() {}, codec: "vp8", encoder: encoderPlan{Codec: "vp8", Encoder: "libvpx"}, videoTrack: pub.videoTrack}
	if err := mSV.startPubVideo(pErr, PublishOptions{Source: CaptureSource{Kind: "test"}}); err != nil {
		t.Fatalf("startPubVideo mauvais flux: %v", err)
	}
	time.Sleep(40 * time.Millisecond)
	pErr.stopVideo()
	_ = pErr
	// stopAudio avec sous-processus.
	pa := &pubSession{audioPCMs: []*childProc{{cmd: &exec.Cmd{}}, {cmd: &exec.Cmd{}}}, audioEnc: &childProc{cmd: &exec.Cmd{}}}
	pa.stopAudio()
	if pa.audioPCMs != nil || pa.audioEnc != nil {
		t.Fatal("stopAudio incomplet")
	}
	_ = p
	if publishSource(CaptureSource{Kind: "window"}) != protocol.PublishSourceWindow ||
		publishSource(CaptureSource{Kind: "camera"}) != protocol.PublishSourceCamera ||
		publishSource(CaptureSource{Kind: "monitor"}) != protocol.PublishSourceScreen ||
		publishSource(CaptureSource{Kind: "inconnu"}) != protocol.PublishSourceScreen {
		t.Fatal("publishSource incorrect")
	}
}

func TestCoverStartPublishAudioPaths(t *testing.T) {
	helperExe := testHelperExe(t)
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, helperExe)
	pub := newTestPubSession(t, "vp8")

	// Mode selected sans application.
	sig := make(chan error, 1)
	m.startPublishAudio(pub, PublishOptions{AudioMode: "selected"}, func(err error) { sig <- err })
	if err := <-sig; err == nil || !strings.Contains(err.Error(), "aucune application") {
		t.Fatalf("selected vide = %v", err)
	}
	// Mode selected : outil audio absent -> aucune application disponible.
	t.Setenv("RELAI_TOOL_RELAI-AUDIO", helperExe+".absent")
	m.startPublishAudio(pub, PublishOptions{AudioMode: "selected", AudioApps: []PublishAudioApp{{PID: 1, Name: "App"}}, MasterVolume: 100}, func(err error) { sig <- err })
	if err := <-sig; err == nil || !strings.Contains(err.Error(), "aucune application") {
		t.Fatalf("selected outil absent = %v", err)
	}
	// Mode all : outil audio absent -> erreur propagee.
	m.startPublishAudio(pub, PublishOptions{MasterVolume: 100}, func(err error) { sig <- err })
	if err := <-sig; err == nil {
		t.Fatal("all outil absent doit echouer")
	}

	// Mode all : succes avec faux outils audio et ffmpeg Opus.
	t.Setenv("RELAI_TOOL_RELAI-AUDIO", helperExe)
	t.Setenv("RELAI_TEST_AUDIO_MODE", "audio-ready")
	t.Setenv("RELAI_TEST_FFMPEG_MODE", "ffmpeg-opus-encode")
	pubSucc := newTestPubSession(t, "vp8")
	sig = make(chan error, 2)
	m.startPublishAudio(pubSucc, PublishOptions{MasterVolume: 70, AudioBitrateKbps: 64}, func(err error) { sig <- err })
	select {
	case err := <-sig:
		if err != nil {
			t.Fatalf("audio all = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("aucun premier paquet audio")
	}
	pubSucc.stopAudio()
	pubSucc.cancel()
	// Mode selected avec 2 applications (mixPCM) et volumes bornes.
	pubMix := newTestPubSession(t, "vp8")
	m.pubPaused.Store(true)
	m.startPublishAudio(pubMix, PublishOptions{
		AudioMode: "selected", MasterVolume: 50,
		AudioApps: []PublishAudioApp{{PID: 1, Name: "A", Volume: -5}, {PID: 2, Name: "B", Volume: 150}},
	}, func(err error) { sig <- err })
	select {
	case err := <-sig:
		if err != nil {
			t.Fatalf("audio mix = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("aucun premier paquet audio mix")
	}
	m.pubPaused.Store(false)
	pubMix.stopAudio()
	pubMix.cancel()
	// Echec du demarrage Opus : les processus audio sont arretes.
	t.Setenv("RELAI_TOOL_RELAI-AUDIO", helperExe)
	mBadFF := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(mBadFF.Close)
	setManagerFFmpeg(mBadFF, helperExe+".absent")
	pubBad := newTestPubSession(t, "vp8")
	sig2 := make(chan error, 1)
	mBadFF.startPublishAudio(pubBad, PublishOptions{MasterVolume: 100}, func(err error) { sig2 <- err })
	if err := <-sig2; err == nil {
		t.Fatal("echec Opus attendu")
	}
}
