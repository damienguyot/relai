package media

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/pion/interceptor"
	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"

	"relai/helper/internal/protocol"
)

type fakeTimeoutErr struct{}

func (fakeTimeoutErr) Error() string   { return "timeout" }
func (fakeTimeoutErr) Timeout() bool   { return true }
func (fakeTimeoutErr) Temporary() bool { return true }

var _ net.Error = fakeTimeoutErr{}

type fakeRTPTrack struct {
	codec       webrtc.RTPCodecParameters
	ssrc        webrtc.SSRC
	steps       []func() (*rtp.Packet, interceptor.Attributes, error)
	deadlineErr error
	mu          sync.Mutex
	idx         int
}

func (f *fakeRTPTrack) SetReadDeadline(time.Time) error { return f.deadlineErr }
func (f *fakeRTPTrack) Codec() webrtc.RTPCodecParameters {
	return f.codec
}
func (f *fakeRTPTrack) SSRC() webrtc.SSRC { return f.ssrc }
func (f *fakeRTPTrack) ReadRTP() (*rtp.Packet, interceptor.Attributes, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.idx >= len(f.steps) {
		return nil, nil, io.EOF
	}
	step := f.steps[f.idx]
	f.idx++
	return step()
}

func pktStep(seq uint16, ts uint32, marker bool, payload []byte) func() (*rtp.Packet, interceptor.Attributes, error) {
	return func() (*rtp.Packet, interceptor.Attributes, error) {
		return &rtp.Packet{
			Header:  rtp.Header{Version: 2, SequenceNumber: seq, Timestamp: ts, Marker: marker},
			Payload: payload,
		}, nil, nil
	}
}

func vp8Payload(frame []byte) [][]byte {
	p := &codecs.VP8Payloader{}
	return p.Payload(1200, frame)
}

func TestCoverRTPReadOrderedAndPLI(t *testing.T) {
	oldReorderDelay := viewRTPReorderDelay
	viewRTPReorderDelay = 20 * time.Millisecond
	t.Cleanup(func() { viewRTPReorderDelay = oldReorderDelay })
	pc, err := New(Options{Logger: discardLogger(), NoNetwork: true}).newViewPC()
	if err != nil {
		t.Fatal(err)
	}
	pli := newViewPLI(pc, 77, discardLogger())
	pli.metrics = newViewMetrics()
	now := time.Now()
	pli.request(now)
	pli.request(now.Add(10 * time.Millisecond)) // limite
	pli.request(now.Add(time.Second))
	_ = pc.Close()
	pli.last = time.Time{}
	pli.request(now.Add(2 * time.Second)) // erreur WriteRTCP loggee
	pliNoLog := newViewPLI(pc, 77, nil)
	pliNoLog.request(now)
	pliNoSSRC := newViewPLI(pc, 0, discardLogger())
	pliNoSSRC.request(now)

	// Lecture ordonnee nominale.
	tr := &fakeRTPTrack{steps: []func() (*rtp.Packet, interceptor.Attributes, error){
		pktStep(1, 10, false, []byte("a")),
		pktStep(2, 10, true, []byte("b")),
	}}
	var got []uint16
	if err := readOrderedVideoRTP(tr, nil, nil, newViewMetrics(), func(d orderedVideoPacket) error {
		got = append(got, d.Packet.SequenceNumber)
		return nil
	}); err != nil && !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("paquets ordonnes = %v", got)
	}
	// Erreur de callback en mode normal.
	errStop := errors.New("stop")
	tr2 := &fakeRTPTrack{steps: []func() (*rtp.Packet, interceptor.Attributes, error){pktStep(1, 1, false, []byte("a"))}}
	if err := readOrderedVideoRTP(tr2, nil, nil, newViewMetrics(), func(orderedVideoPacket) error { return errStop }); !errors.Is(err, errStop) {
		t.Fatalf("erreur callback = %v", err)
	}
	// Metriques nil et echeance en erreur.
	tr3 := &fakeRTPTrack{deadlineErr: errors.New("dl"), steps: []func() (*rtp.Packet, interceptor.Attributes, error){pktStep(1, 1, true, []byte("x"))}}
	count := 0
	if err := readOrderedVideoRTP(tr3, nil, func() bool { return true }, nil, func(orderedVideoPacket) error { count++; return nil }); err != nil && !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count = %d", count)
	}
	// Timeout avec trou : Poll, pertes, PLI, reprise.
	pc2, err := New(Options{Logger: discardLogger(), NoNetwork: true}).newViewPC()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pc2.Close() }()
	pli2 := newViewPLI(pc2, 55, discardLogger())
	pli2.metrics = newViewMetrics()
	metrics := newViewMetrics()
	tr4 := &fakeRTPTrack{steps: []func() (*rtp.Packet, interceptor.Attributes, error){
		pktStep(1, 1, false, []byte("a")),
		pktStep(3, 1, false, []byte("c")),
		func() (*rtp.Packet, interceptor.Attributes, error) {
			time.Sleep(viewRTPReorderDelay + 80*time.Millisecond)
			return nil, nil, fakeTimeoutErr{}
		},
		pktStep(4, 1, true, []byte("d")),
	}}
	var seqs []uint16
	var gaps []bool
	if err := readOrderedVideoRTP(tr4, pli2, func() bool { return true }, metrics, func(d orderedVideoPacket) error {
		seqs = append(seqs, d.Packet.SequenceNumber)
		gaps = append(gaps, d.GapBefore)
		return nil
	}); err != nil && !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if len(seqs) < 3 {
		t.Fatalf("paquets apres timeout = %v", seqs)
	}
	// Erreur de callback dans la branche timeout.
	tr5 := &fakeRTPTrack{steps: []func() (*rtp.Packet, interceptor.Attributes, error){
		pktStep(1, 1, false, []byte("a")),
		pktStep(3, 1, false, []byte("c")),
		func() (*rtp.Packet, interceptor.Attributes, error) {
			time.Sleep(viewRTPReorderDelay + 80*time.Millisecond)
			return nil, nil, fakeTimeoutErr{}
		},
	}}
	if err := readOrderedVideoRTP(tr5, nil, nil, metrics, func(orderedVideoPacket) error { return errStop }); !errors.Is(err, errStop) {
		t.Fatalf("erreur timeout callback = %v", err)
	}
}

func TestCoverViewMediaDecodeAndAudio(t *testing.T) {
	bmp := buildTestBMP32(2, 2, false, [][][4]byte{
		{{1, 2, 3, 0}, {4, 5, 6, 0}},
		{{7, 8, 9, 0}, {10, 11, 12, 0}},
	})
	two := append(append([]byte(nil), bmp...), bmp...)
	var frames int
	decodeViewFrames(strings.NewReader(string(two)), nil, func(f *Frame) {
		if f.W != 2 || f.H != 2 {
			t.Fatalf("frame = %dx%d", f.W, f.H)
		}
		frames++
	})
	if frames != 2 {
		t.Fatalf("frames decodees = %d", frames)
	}
	decodedHook := 0
	closedCalls := 0
	frames = 0
	decodeViewFramesWithHook(strings.NewReader(string(two)), func() bool {
		closedCalls++
		return closedCalls > 1
	}, func(*Frame) { frames++ }, func(time.Time) { decodedHook++ })
	if frames != 1 || decodedHook != 1 {
		t.Fatalf("hook frames=%d decoded=%d", frames, decodedHook)
	}

	// clearFrameIfView.
	m := New(Options{Logger: discardLogger(), NoNetwork: true, OnFrame: func() { decodedHook++ }})
	t.Cleanup(m.Close)
	s := &viewSession{ctx: context.Background(), cancel: func() {}}
	m.mu.Lock()
	m.view = s
	m.mu.Unlock()
	m.frameMu.Lock()
	m.frame = &Frame{W: 1, H: 1, Pix: []byte{1, 2, 3, 4}}
	m.frameMu.Unlock()
	before := decodedHook
	m.clearFrameIfView(&viewSession{})
	if decodedHook != before {
		t.Fatal("clearFrameIfView ne doit rien faire pour une autre vue")
	}
	m.clearFrameIfView(s)
	if m.frame != nil || decodedHook != before+1 {
		t.Fatal("frame non effacee")
	}

	// startViewDecoder : session fermee.
	closed := newTestViewSession("closed")
	closed.closed.Store(true)
	fakeProc := &childProc{cmd: &exec.Cmd{}}
	if m.startViewDecoder(closed, fakeProc) {
		t.Fatal("startViewDecoder doit refuser une session fermee")
	}
	// startViewDecoder succes avec faux decodeur.
	helperExe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-decode")
	open := newTestViewSession("open")
	m.mu.Lock()
	m.view = open
	m.mu.Unlock()
	proc, err := startIVFDecode(open.ctx, helperExe)
	if err != nil {
		t.Fatal(err)
	}
	beforeFrames := m.framesIn.Load()
	if !m.startViewDecoder(open, proc) {
		t.Fatal("startViewDecoder doit accepter une session ouverte")
	}
	deadline := time.Now().Add(2 * time.Second)
	for m.framesIn.Load() == beforeFrames && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if m.framesIn.Load() == beforeFrames {
		t.Fatal("aucune frame publiee par le decodeur")
	}
	m.closeViewSession(open, false)
	deadline = time.Now().Add(time.Second)
	for {
		m.frameMu.Lock()
		frameCleared := m.frame == nil
		m.frameMu.Unlock()
		if frameCleared || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// handleViewTrack : mime inconnu et opus muet.
	m.handleViewTrack(open, &fakeRTPTrack{codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: "video/inconnu"}}})
	muted := &fakeRTPTrack{
		codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus}},
		steps: []func() (*rtp.Packet, interceptor.Attributes, error){
			pktStep(1, 1, false, []byte{1, 2, 3}),
		},
	}
	m.handleViewTrack(open, muted)

	// handleViewAudio : non muet, paquets ignores, fermeture.
	origOpenPlayer := openAudioPlayer
	t.Cleanup(func() { openAudioPlayer = origOpenPlayer })
	openAudioPlayer = func() (*Player, error) { return &Player{}, nil }
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-pcm")
	m2 := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m2.Close)
	setManagerFFmpeg(m2, helperExe)
	m2.audioMuted.Store(false)
	as := newTestViewSession("audio")
	audTrack := &fakeRTPTrack{
		codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus}},
		steps: []func() (*rtp.Packet, interceptor.Attributes, error){
			pktStep(1, 1, false, nil),
			pktStep(2, 1, false, make([]byte, maxOpusPayloadBytes+1)),
			pktStep(3, 1, false, []byte{1, 2, 3}),
			func() (*rtp.Packet, interceptor.Attributes, error) {
				as.closed.Store(true)
				return &rtp.Packet{Header: rtp.Header{Version: 2, SequenceNumber: 4}, Payload: []byte{4}}, nil, nil
			},
		},
	}
	m2.handleViewAudio(as, audTrack)
	as.mu.Lock()
	aud := as.audio
	as.mu.Unlock()
	if aud != nil {
		aud.close()
	}
	// ffmpeg absent : les paquets sont ignores.
	m3 := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m3.Close)
	setManagerFFmpeg(m3, "")
	m3.audioMuted.Store(false)
	as2 := newTestViewSession("audio2")
	m3.handleViewAudio(as2, &fakeRTPTrack{
		codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus}},
		steps: []func() (*rtp.Packet, interceptor.Attributes, error){pktStep(1, 1, false, []byte{1})},
	})
}

func newTestViewSession(id string) *viewSession {
	ctx, cancel := context.WithCancel(context.Background())
	return &viewSession{id: id, ctx: ctx, cancel: cancel, metrics: newViewMetrics()}
}

func TestCoverViewMediaIVFAndH264(t *testing.T) {
	oldReorderDelay := viewRTPReorderDelay
	viewRTPReorderDelay = 20 * time.Millisecond
	t.Cleanup(func() { viewRTPReorderDelay = oldReorderDelay })
	helperExe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-decode")
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, helperExe)
	vp8 := vp8Payload([]byte("frame"))
	if len(vp8) == 0 {
		t.Fatal("payload VP8 vide")
	}
	// Flux VP8 complet (ecriture IVF vers le faux decodeur).
	s := newTestViewSession("vp8")
	track := &fakeRTPTrack{
		codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8}},
		ssrc:  42,
		steps: []func() (*rtp.Packet, interceptor.Attributes, error){
			pktStep(1, 100, true, vp8[0]),
			pktStep(2, 100, true, vp8[0]),
		},
	}
	m.handleViewIVFVideo(s, track)
	s.cancel()
	_ = s

	// Discontinuite : GapBefore + rejet jusqu'au marqueur.
	sGap := newTestViewSession("gap")
	trackGap := &fakeRTPTrack{
		codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8}},
		ssrc:  43,
		steps: []func() (*rtp.Packet, interceptor.Attributes, error){
			pktStep(1, 200, false, vp8[0]),
			pktStep(3, 200, false, vp8[0]),
			func() (*rtp.Packet, interceptor.Attributes, error) {
				time.Sleep(viewRTPReorderDelay + 80*time.Millisecond)
				return nil, nil, fakeTimeoutErr{}
			},
			pktStep(4, 200, true, vp8[0]),
		},
	}
	m.handleViewIVFVideo(sGap, trackGap)
	sGap.cancel()
	// VP9 et AV1 : selection depacketizer puis EOF.
	for _, mime := range []string{webrtc.MimeTypeVP9, webrtc.MimeTypeAV1} {
		sv := newTestViewSession("codec")
		tr := &fakeRTPTrack{codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: mime}}}
		m.handleViewIVFVideo(sv, tr)
		sv.cancel()
	}
	// Decodeur absent.
	mBad := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(mBad.Close)
	setManagerFFmpeg(mBad, helperExe+".absent")
	mBad.handleViewIVFVideo(newTestViewSession("bad"), &fakeRTPTrack{
		codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8}},
	})

	// startH264Decode erreur puis fermeture reelle du stdin : le paquet
	// marqueur suivant echoue au flush de fin d'image et termine la piste.
	sH := newTestViewSession("h264")
	trH := &fakeRTPTrack{
		codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264}},
		ssrc:  44,
		steps: []func() (*rtp.Packet, interceptor.Attributes, error){
			pktStep(1, 300, true, []byte{0x65, 0xaa, 0xbb}),
			pktStep(2, 300, false, []byte{0x0c, 0xff}),
			pktStep(3, 300, false, []byte{0x80}),
			pktStep(4, 300, false, []byte{0x0c, 0xff}),
			pktStep(5, 300, true, []byte{0x0c, 0xff}),
			pktStep(6, 300, true, []byte{0x65, 0xaa}),
			func() (*rtp.Packet, interceptor.Attributes, error) {
				sH.mu.Lock()
				vin := sH.videoIn
				sH.mu.Unlock()
				if vin != nil {
					_ = vin.Close()
				}
				return &rtp.Packet{Header: rtp.Header{Version: 2, SequenceNumber: 7, Timestamp: 300, Marker: true},
					Payload: []byte{0x65, 0x01}}, nil, nil
			},
		},
	}
	// Le paquet 4 (marqueur apres rejet) est avale par la garde ; le paquet 5
	// redemarre une IDR, le paquet 6 est mis en tampon et le paquet 7 (marqueur)
	// echoue au flush sur le stdin ferme.
	m.handleViewVideo(sH, trH)
	sH.cancel()
	// startH264Decode erreur.
	mBad.handleViewVideo(newTestViewSession("badh264"), &fakeRTPTrack{
		codec: webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264}},
	})

	// ivfFrameAssembler : reset AV1, rejet depacketizer, trame trop grande, erreur writer.
	av1Asm := newIVFFrameAssembler(&boundedAV1Depacketizer{}, &strings.Builder{}, "AV01")
	av1Asm.Reset()
	if err := av1Asm.Push(nil, true); err != nil {
		t.Fatalf("Push nil = %v", err)
	}
	small := newIVFFrameAssembler(&codecs.VP8Packet{}, &strings.Builder{}, "VP80")
	small.maxFrame = 1
	if err := small.Push(vp8[0], true); err != nil {
		t.Fatalf("Push oversized = %v", err)
	}
	errWrite := errors.New("write")
	badOut := newIVFFrameAssembler(&codecs.VP8Packet{}, errWriter{err: errWrite}, "VP80")
	if err := badOut.Push(vp8[0], true); !errors.Is(err, errWrite) {
		t.Fatalf("Push writer = %v", err)
	}
}

func TestCoverViewLifecycle(t *testing.T) {
	offerBytes, err := os.ReadFile("testdata/official_offer.sdp")
	if err != nil {
		t.Fatal(err)
	}
	offer := string(offerBytes)
	oldGather := viewAnswerGatherTimeout
	viewAnswerGatherTimeout = 50 * time.Millisecond
	t.Cleanup(func() { viewAnswerGatherTimeout = oldGather })

	var mu sync.Mutex
	var calls []string
	answerCh := make(chan struct{}, 4)
	leaveCh := make(chan struct{}, 4)
	host := &testHost{
		mu: &mu, actions: &calls,
		answerFn: func(protocol.AnswerPayload) error {
			select {
			case answerCh <- struct{}{}:
			default:
			}
			return nil
		},
		leaveFn: func(protocol.IDPayload) error {
			select {
			case leaveCh <- struct{}{}:
			default:
			}
			return errors.New("leave erreur")
		},
	}
	m := New(Options{Logger: discardLogger(), NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	waitCh := func(ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(3 * time.Second):
			t.Fatal("timeout attente callback")
		}
	}

	// startView succes + answer.
	s, err := m.startView("st", "Nom", offer)
	if err != nil {
		t.Fatalf("startView: %v", err)
	}
	waitCh(answerCh)
	s.mu.Lock()
	s.videoIn = &mutexBuffer{}
	s.vproc = &childProc{cmd: &exec.Cmd{}}
	s.audio = &audioPlayback{volume: &atomic.Int32{}}
	s.mu.Unlock()
	m.closeViewSession(s, true)
	waitCh(leaveCh)
	m.closeViewSession(s, true) // deja fermee

	// Offre invalide.
	if _, err := m.startView("bad", "Nom", "pas un sdp"); err == nil {
		t.Fatal("offre invalide doit echouer")
	}

	// sendViewCandidate : normal, ferme, remplace.
	m.mu.Lock()
	m.view = nil
	m.mu.Unlock()
	cs := newTestViewSession("cand")
	m.sendViewCandidate(cs, stream.IceCandidate{Candidate: "c"})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		found := false
		for _, c := range calls {
			if c == "viewCandidate" {
				found = true
			}
		}
		mu.Unlock()
		if found {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cs.closed.Store(true)
	m.sendViewCandidate(cs, stream.IceCandidate{Candidate: "c"})
	cs.closed.Store(false)
	other := newTestViewSession("other")
	m.mu.Lock()
	m.view = other
	m.mu.Unlock()
	m.sendViewCandidate(cs, stream.IceCandidate{Candidate: "c"})

	// addViewCandidate / OnViewCandidate.
	vc := newTestViewSession("vc")
	vc.remote = false
	vc.pc = nil
	m.mu.Lock()
	m.view = vc
	m.mu.Unlock()
	m.OnViewCandidate("vc", stream.IceCandidate{Candidate: "1"})
	vc.mu.Lock()
	if len(vc.pending) != 1 {
		t.Fatalf("pending candidats = %d", len(vc.pending))
	}
	vc.mu.Unlock()
	m.OnViewCandidate("autre", stream.IceCandidate{Candidate: "2"})
	m.mu.Lock()
	if len(m.pendingCands["autre"]) != 1 {
		t.Fatal("candidat en attente non stocke")
	}
	m.mu.Unlock()
	vc.remote = true
	vc.pc = nil
	m.addViewCandidate(vc, stream.IceCandidate{Candidate: "3"})
	pc, err := m.newViewPC()
	if err != nil {
		t.Fatal(err)
	}
	vc.pc = pc
	m.addViewCandidate(vc, stream.IceCandidate{Candidate: "candidat invalide"})
	_ = pc.Close()
	m.mu.Lock()
	m.view = vc
	m.mu.Unlock()
	m.OnViewClosed("inconnu", "x")
	m.OnViewClosed("vc", "fin")
	if m.Snapshot().ViewID != "" {
		t.Fatal("vue non effacee par OnViewClosed")
	}

	// Leave avec vue active puis sans vue.
	lv := newTestViewSession("leave")
	m.mu.Lock()
	m.view = lv
	m.viewID = "leave"
	m.viewName = "Nom"
	m.mu.Unlock()
	m.Leave()
	waitCh(leaveCh)
	m.Leave()
	m.mu.Lock()
	m.view = nil
	m.viewID = "leave2"
	m.mu.Unlock()
	m.Leave()
	waitCh(leaveCh)

	// OnViewOffer : renegociation, candidats en attente, offre invalide.
	m.mu.Lock()
	m.viewID = "offer"
	m.viewName = "Nom"
	m.view = newTestViewSession("old")
	m.pendingCands["offer"] = []stream.IceCandidate{{Candidate: "cand"}}
	m.mu.Unlock()
	drainCh(answerCh)
	m.OnViewOffer("offer", offer)
	waitCh(answerCh)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		ok := m.view != nil && m.view.id == "offer"
		m.mu.Unlock()
		if ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	m.mu.Lock()
	if m.view == nil || m.view.id != "offer" {
		m.mu.Unlock()
		t.Fatal("renegociation non appliquee")
	}
	sessOffer := m.view
	m.mu.Unlock()
	m.closeViewSession(sessOffer, false)
	m.OnViewOffer("offer", "")
	m.OnViewOffer("autre", offer)
	m.mu.Lock()
	m.viewID = "offer-bad"
	m.view = nil
	m.mu.Unlock()
	m.OnViewOffer("offer-bad", "mauvais")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.HasPrefix(m.Snapshot().ViewStatus, "Erreur") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.HasPrefix(m.Snapshot().ViewStatus, "Erreur") {
		t.Fatalf("statut erreur attendu: %+v", m.Snapshot())
	}
}

func TestCoverWatchLifecycle(t *testing.T) {
	offerBytes, err := os.ReadFile("testdata/official_offer.sdp")
	if err != nil {
		t.Fatal(err)
	}
	offer := string(offerBytes)
	oldGather := viewAnswerGatherTimeout
	viewAnswerGatherTimeout = 50 * time.Millisecond
	t.Cleanup(func() { viewAnswerGatherTimeout = oldGather })

	// Watch : erreurs, course d'un ancien flux, succes.
	mNoFF := New(Options{Logger: discardLogger(), NoNetwork: true, Host: &testHost{}})
	t.Cleanup(mNoFF.Close)
	setManagerFFmpeg(mNoFF, "")
	mNoFF.mu.Lock()
	mNoFF.viewID = "st"
	mNoFF.mu.Unlock()
	mNoFF.Watch("st", "Nom")
	if !strings.Contains(mNoFF.Snapshot().ViewStatus, "ffmpeg.exe introuvable") {
		t.Fatalf("statut Watch sans ffmpeg = %q", mNoFF.Snapshot().ViewStatus)
	}

	wm := New(Options{Logger: discardLogger(), NoNetwork: true, Host: &testHost{
		watchFn: func(protocol.WatchPayload) (protocol.WatchData, error) {
			return protocol.WatchData{ID: "st", Offer: offer, Stream: protocol.Stream{ID: "st", Name: "Nom2"}}, nil
		},
	}})
	t.Cleanup(wm.Close)
	setManagerFFmpeg(wm, "fake-ffmpeg")
	old := newTestViewSession("old")
	wm.mu.Lock()
	wm.view = old
	wm.mu.Unlock()
	wm.Watch("st", "Nom")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		wm.mu.Lock()
		cur := wm.view
		wm.mu.Unlock()
		if cur != nil && cur.id == "st" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if snap := wm.Snapshot(); snap.ViewName != "Nom2" || snap.ViewID != "st" {
		t.Fatalf("watch snapshot = %+v", snap)
	}
	wm.mu.Lock()
	cur := wm.view
	wm.mu.Unlock()
	if cur != nil {
		wm.closeViewSession(cur, false)
	}
	// runWatch : erreur de l'appel et JSON invalide.
	werr := New(Options{Logger: discardLogger(), NoNetwork: true, Host: &testHost{
		watchFn: func(protocol.WatchPayload) (protocol.WatchData, error) {
			return protocol.WatchData{}, errors.New("watch refus")
		},
	}})
	t.Cleanup(werr.Close)
	setManagerFFmpeg(werr, "fake")
	werr.Watch("st", "Nom")
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) && !strings.HasPrefix(werr.Snapshot().ViewStatus, "Erreur") {
		time.Sleep(5 * time.Millisecond)
	}
	wjson := New(Options{Logger: discardLogger(), NoNetwork: true, Host: &testHost{
		watchFn: func(protocol.WatchPayload) (protocol.WatchData, error) {
			return protocol.WatchData{ID: "st"}, nil
		},
	}})
	t.Cleanup(wjson.Close)
	setManagerFFmpeg(wjson, "fake")
	wjson.Watch("st", "Nom")
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) && !strings.HasPrefix(wjson.Snapshot().ViewStatus, "Erreur") {
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.HasPrefix(wjson.Snapshot().ViewStatus, "Erreur") {
		t.Fatal("watch avec offre vide doit produire une erreur")
	}
}

func drainCh(ch <-chan struct{}) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}
