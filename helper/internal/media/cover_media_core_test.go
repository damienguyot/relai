package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/pion/transport/v5"
)

func TestMain(m *testing.M) {
	helperExe, cleanup, err := buildMediaTestHelper()
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper de test media:", err)
		os.Exit(1)
	}
	mediaTestHelperExe = helperExe
	code := m.Run()
	cleanup()
	os.Exit(code)
}

func TestCoverNetworkGuardAndPionLogger(t *testing.T) {
	netw, err := newDenyNet()
	if err != nil {
		t.Fatal(err)
	}
	dn := netw.(*denyNet)
	if _, err := dn.ListenPacket("udp", "127.0.0.1:0"); !errors.Is(err, transport.ErrNotSupported) {
		t.Fatalf("ListenPacket = %v", err)
	}
	if _, err := dn.ListenUDP("udp", &net.UDPAddr{}); !errors.Is(err, transport.ErrNotSupported) {
		t.Fatalf("ListenUDP = %v", err)
	}
	if _, err := dn.ListenTCP("tcp", &net.TCPAddr{}); !errors.Is(err, transport.ErrNotSupported) {
		t.Fatalf("ListenTCP = %v", err)
	}
	if _, err := dn.Dial("udp", "127.0.0.1:1"); !errors.Is(err, transport.ErrNotSupported) {
		t.Fatalf("Dial = %v", err)
	}
	if _, err := dn.DialUDP("udp", nil, &net.UDPAddr{}); !errors.Is(err, transport.ErrNotSupported) {
		t.Fatalf("DialUDP = %v", err)
	}
	if _, err := dn.DialTCP("tcp", nil, &net.TCPAddr{}); !errors.Is(err, transport.ErrNotSupported) {
		t.Fatalf("DialTCP = %v", err)
	}

	for _, debug := range []bool{true, false} {
		f := newPionLoggerFactory(debug, discardLogger())
		for _, scope := range []string{"agent", "ice", "mux", "udp", "pc"} {
			l := f.NewLogger(scope).(*pionLogger)
			l.Trace("t")
			l.Tracef("t%d", 1)
			l.Debug("d")
			l.Debugf("d%d", 1)
			l.Info("i")
			l.Infof("i%d", 1)
			l.Warn("w")
			l.Warnf("w%d", 1)
			l.Error("e")
			l.Errorf("e%d", 1)
		}
	}
	nilLogger := (&pionLoggerFactory{debug: true}).NewLogger("x").(*pionLogger)
	nilLogger.Error("supprime")
}

func TestCoverViewMetricsAndStartupLog(t *testing.T) {
	m := newViewMetrics()
	if m == nil || m.ElapsedMs(time.Now()) < 0 {
		t.Fatal("newViewMetrics invalide")
	}
	m.start = time.Time{}
	if got := m.ElapsedMs(time.Now()); got != 0 {
		t.Fatalf("ElapsedMs sans start = %v", got)
	}
	base := time.Unix(5000, 0)
	m = newViewMetricsAt(base)
	// Bords : octets negatifs, slot negatif, fenetre de bitrate.
	m.OnPacket(time.Unix(0, 0), -10, false)
	m.OnPacket(time.Unix(0, int64(statsBitrateBuckets+5)*int64(statsBitrateBucketMs)*int64(time.Millisecond)), 100, true)
	for i := range statsInputQueue + 3 {
		m.OnInputFrame(base.Add(time.Duration(i) * 10 * time.Millisecond))
	}
	for i := range statsDecodeWindow + 3 {
		m.OnDecodedFrame(base.Add(time.Duration(i) * 10 * time.Millisecond))
	}
	// Latence negative bornee a zero.
	m.inputHead = 0
	m.inputCount = 1
	m.inputTimes[0] = base.Add(time.Hour)
	m.OnDecodedFrame(base)
	info := m.Snapshot()
	if info.PacketsReceived == 0 {
		t.Fatalf("snapshot vide: %+v", info)
	}

	// VideoInfo manager nil / sans metriques / avec session.
	empty := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(empty.Close)
	if got := empty.VideoInfo(); got != (VideoInfo{}) {
		t.Fatalf("VideoInfo sans vue = %+v", got)
	}
	withMetrics := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(withMetrics.Close)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &viewSession{ctx: ctx, cancel: cancel, metrics: newViewMetrics()}
	s.metrics.OnPacket(time.Now(), 10, false)
	withMetrics.mu.Lock()
	withMetrics.view = s
	withMetrics.mu.Unlock()
	if got := withMetrics.VideoInfo(); got.PacketsReceived != 1 {
		t.Fatalf("VideoInfo = %+v", got)
	}

	// logViewStartup : periode courte pour couvrir un tick puis arret.
	oldInterval := viewStartupInterval
	viewStartupInterval = time.Millisecond
	t.Cleanup(func() { viewStartupInterval = oldInterval })
	ctx2, cancel2 := context.WithCancel(context.Background())
	s2 := &viewSession{ctx: ctx2, cancel: cancel2, metrics: newViewMetrics()}
	time.AfterFunc(15*time.Millisecond, cancel2)
	withMetrics.logViewStartup(s2)
	// Metriques nil : retour apres un tick.
	viewStartupInterval = time.Millisecond
	ctx3, cancel3 := context.WithCancel(context.Background())
	s3 := &viewSession{ctx: ctx3, cancel: cancel3, metrics: nil}
	withMetrics.logViewStartup(s3)
	cancel3()
}

func TestCoverManagerMiscAndSnapshots(t *testing.T) {
	var changes atomic.Int32
	m := New(Options{
		Logger:    nil,
		NoNetwork: true,
		OnChange:  func() { changes.Add(1) },
		OnFrame:   func() { changes.Add(1) },
	})
	t.Cleanup(m.Close)
	m.audioVolume.Store(-5)
	if m.AudioVolume() != 0 {
		t.Fatal("volume negatif non borne")
	}
	m.audioVolume.Store(150)
	if m.AudioVolume() != 100 {
		t.Fatal("volume > 100 non borne")
	}
	m.SetAudioVolume(-1)
	m.SetAudioVolume(150)
	m.SetAudioVolume(42)
	if m.AudioVolume() != 42 {
		t.Fatalf("volume = %d", m.AudioVolume())
	}
	m.SetPublishPaused(true) // inactif : ignore
	m.mu.Lock()
	m.pubActive = true
	m.pub = &pubSession{codec: "vp8", audioActive: true}
	m.pubOpts = PublishOptions{Name: "Flux", VideoCodec: "h264"}
	m.pubPaused.Store(false)
	m.mu.Unlock()
	m.TogglePublishPause()
	if !m.Snapshot().PublishPaused {
		t.Fatal("pause non active")
	}
	m.TogglePublishPause()
	snap := m.Snapshot()
	if !snap.AudioActive || snap.PublishCodec != "vp8" {
		t.Fatalf("snapshot pub = %+v", snap)
	}
	m.mu.Lock()
	m.pub = nil
	m.pubOpts.VideoCodec = "vp9"
	m.mu.Unlock()
	if got := m.Snapshot().PublishCodec; got != "vp9" {
		t.Fatalf("codec = %q", got)
	}

	// WithFrame + setFrame + OnFrame.
	called := 0
	m.WithFrame(func(*Frame) { called++ })
	if called != 0 {
		t.Fatal("WithFrame sans frame ne doit pas appeler fn")
	}
	f := &Frame{W: 2, H: 2, Pix: make([]byte, 16)}
	m.setFrame(f)
	m.WithFrame(func(got *Frame) {
		if got != f {
			t.Fatal("frame differente")
		}
		called++
	})
	if called != 1 {
		t.Fatal("WithFrame avec frame")
	}

	// SetAudioMuted ferme l'audio de la vue.
	vctx, vcancel := context.WithCancel(context.Background())
	vol := atomic.Int32{}
	v := &viewSession{ctx: vctx, cancel: vcancel, audio: &audioPlayback{volume: &vol}}
	m.mu.Lock()
	m.view = v
	m.mu.Unlock()
	m.SetAudioMuted(true)
	v.mu.Lock()
	aud := v.audio
	v.mu.Unlock()
	if aud != nil {
		t.Fatal("audio non retire")
	}
	m.SetAudioMuted(false)

	// Reset purge vue, publication, frame et lance la fermeture.
	pctx, pcancel := context.WithCancel(context.Background())
	p := &pubSession{ctx: pctx, cancel: pcancel, peers: map[string]*pubPeer{}, pending: map[string]*pubPeer{}}
	vcancel()
	m.mu.Lock()
	m.view = &viewSession{ctx: context.Background(), cancel: func() {}, pc: nil}
	m.pub = p
	m.pubActive = true
	m.mu.Unlock()
	m.Reset()
	if m.Snapshot().PublishActive || m.Snapshot().ViewID != "" {
		t.Fatalf("reset incomplet: %+v", m.Snapshot())
	}
	m.onChange()

	// Conversions candidates.
	mid := "0"
	idx := uint16(1)
	src := stream.IceCandidate{Candidate: "c", SDPMid: &mid, SDPMLineIndex: &idx}
	init := streamToPion(src)
	if init.Candidate != "c" || *init.SDPMid != mid || *init.SDPMLineIndex != idx {
		t.Fatalf("streamToPion = %+v", init)
	}
	if got := pionToStream(init); got.Candidate != "c" || *got.SDPMid != mid {
		t.Fatalf("pionToStream = %+v", got)
	}
	if got := toProtoCandidate(src); got.Candidate != "c" {
		t.Fatalf("toProtoCandidate = %+v", got)
	}
	if err := addIce(nil, src); err != nil {
		t.Fatalf("addIce nil = %v", err)
	}
	_ = changes.Load()
}

func TestCoverFFmpegToolPath(t *testing.T) {
	dir := t.TempDir()
	for _, env := range []string{
		"RELAI_TOOL_FFMPEG", "TS3_SCREENSHARE_TOOL_FFMPEG", "TS6SHARE_TOOL_FFMPEG",
		"RELAI_TOOL_DIR", "TS3_SCREENSHARE_TOOL_DIR", "TS6SHARE_TOOL_DIR",
	} {
		t.Setenv(env, "")
	}
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("PATH", "")
	t.Setenv("RELAI_TOOL_DIR", dir)
	exe := filepath.Join(dir, "ffmpeg.exe")
	if err := os.WriteFile(exe, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := FFmpegToolPath(); got != exe {
		t.Fatalf("FFmpegToolPath exe = %q, attendu %q", got, exe)
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "ffmpeg")
	if err := os.WriteFile(bin, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := FFmpegToolPath(); got != bin {
		t.Fatalf("FFmpegToolPath fallback = %q, attendu %q", got, bin)
	}
	if err := os.Remove(bin); err != nil {
		t.Fatal(err)
	}
	if got := FFmpegToolPath(); got != "" {
		t.Fatalf("FFmpegToolPath absent = %q", got)
	}
}

func TestCoverWaveOutPlayer(t *testing.T) {
	t.Setenv("RELAI_TEST_NO_AUDIO", "0")
	origOpen, origClose := waveOutOpen, waveOutClose
	origPrep, origUnprep := waveOutPrepareHeader, waveOutUnprepareHeader
	origWrite, origReset := waveOutWrite, waveOutReset
	t.Cleanup(func() {
		waveOutOpen, waveOutClose = origOpen, origClose
		waveOutPrepareHeader, waveOutUnprepareHeader = origPrep, origUnprep
		waveOutWrite, waveOutReset = origWrite, origReset
	})
	openRC := uintptr(1)
	prepRC, writeRC := uintptr(0), uintptr(0)
	unprepRCs := []uintptr{0}
	unprepCalls := 0
	var closed, reset int
	waveOutOpen = func(hwo *uintptr, _ *waveFormatEx) uintptr {
		if openRC == 0 {
			*hwo = 0x1234
		}
		return openRC
	}
	waveOutClose = func(uintptr) uintptr { closed++; return 0 }
	waveOutPrepareHeader = func(uintptr, *waveHdr) uintptr { return prepRC }
	waveOutUnprepareHeader = func(uintptr, *waveHdr) uintptr {
		i := unprepCalls
		unprepCalls++
		if i < len(unprepRCs) {
			return unprepRCs[i]
		}
		return unprepRCs[len(unprepRCs)-1]
	}
	waveOutWrite = func(uintptr, *waveHdr) uintptr { return writeRC }
	waveOutReset = func(uintptr) uintptr { reset++; return 0 }

	if _, err := OpenPlayer(); err == nil {
		t.Fatal("OpenPlayer doit echouer si waveOutOpen echoue")
	}
	openRC = 0
	p, err := OpenPlayer()
	if err != nil {
		t.Fatal(err)
	}
	p.Write([]byte{1, 2, 3})
	p.Write([]byte{1, 2, 3, 4})
	if len(p.active) != 1 {
		t.Fatalf("active = %d", len(p.active))
	}
	// Buffer marque termine : unprepare puis retire.
	p.active[0].hdr.dwFlags |= whdrDone
	p.Write([]byte{1, 2, 3, 4})
	if len(p.active) != 1 {
		t.Fatalf("active apres done = %d", len(p.active))
	}
	// Limite de file.
	for range 10 {
		p.Write([]byte{1, 2, 3, 4})
	}
	if len(p.active) != 8 {
		t.Fatalf("queue limitee = %d", len(p.active))
	}
	// Echec prepare puis echec write (avec unprepare).
	prepRC = 1
	p.Write([]byte{1, 2, 3, 4})
	prepRC = 0
	writeRC = 1
	p.Write([]byte{1, 2, 3, 4})
	writeRC = 0
	// Fermeture : unprepare renvoie StillPlaying une fois.
	unprepCalls = 0
	unprepRCs = []uintptr{waveErrStillPlaying, 0}
	p.Close()
	if !p.isClosedForTest(closed) {
		t.Fatal("Close doit fermer waveOut une fois")
	}
	p.Close() // deja ferme
	if reset == 0 || closed != 1 {
		t.Fatalf("reset=%d close=%d", reset, closed)
	}
}

func (p *Player) isClosedForTest(closed int) bool { return !p.open && closed == 1 }

func TestCoverAudioMixPureFunctions(t *testing.T) {
	src := strings.NewReader("abcd")
	if r := scalePCM(src, 100); r != src {
		t.Fatal("gain >= 100 doit retourner la source")
	}
	if r := scalePCM(bytes.NewReader(nil), 150); r == nil {
		t.Fatal("scalePCM 150")
	}
	gr := scalePCM(bytes.NewReader([]byte{0xff, 0x7f, 0x00, 0x80}), 50)
	buf := make([]byte, 4)
	if _, err := gr.Read(buf); err != nil {
		t.Fatal(err)
	}
	// Saturation positive/negative et gain negatif.
	pcm := []byte{0xff, 0x7f, 0x00, 0x80, 0xff, 0x7f, 0x00, 0x80}
	applyGain(pcm, 200)
	if pcm[0] != 0xff || pcm[1] != 0x7f {
		t.Fatal("gain >= 100 ne doit rien faire")
	}
	applyGain(pcm, -10)
	if pcm[0] != 0 || pcm[1] != 0 || pcm[2] != 0 || pcm[3] != 0 {
		t.Fatalf("gain negatif = %v", pcm)
	}
	// Gain 50 sur 30000 -> 15000, gain negatif -> 0.
	v := make([]byte, 4)
	neg := int16(-30000)
	binary.LittleEndian.PutUint16(v[0:2], uint16(int16(30000)))
	binary.LittleEndian.PutUint16(v[2:4], uint16(neg))
	applyGain(v, 50)
	if int16(binary.LittleEndian.Uint16(v[0:2])) != 15000 {
		t.Fatalf("gain 50 = %d", int16(binary.LittleEndian.Uint16(v[0:2])))
	}
	applyGain(v, -5)
	if int16(binary.LittleEndian.Uint16(v[2:4])) != 0 {
		t.Fatalf("gain negatif = %d", int16(binary.LittleEndian.Uint16(v[2:4])))
	}
}

func TestCoverMixPCMAndAudioApps(t *testing.T) {
	ctx := context.Background()
	if err := mixPCM(ctx, nil, nil, io.Discard); err == nil {
		t.Fatal("mixPCM sans source doit echouer")
	}
	if err := mixPCM(ctx, []io.Reader{strings.NewReader("x")}, nil, io.Discard); err == nil {
		t.Fatal("mixPCM sans gains doit echouer")
	}
	frame := func(hi, lo int16) []byte {
		b := make([]byte, 3840)
		for i := 0; i < len(b); i += 2 {
			var v int16
			switch i {
			case 0:
				v = hi
			case 2:
				v = lo
			}
			binary.LittleEndian.PutUint16(b[i:], uint16(v))
		}
		return b
	}
	var out bytes.Buffer
	ctx1, cancel1 := context.WithTimeout(context.Background(), 55*time.Millisecond)
	defer cancel1()
	err := mixPCM(ctx1,
		[]io.Reader{bytes.NewReader(frame(30000, -30000)), bytes.NewReader(frame(30000, -30000)), bytes.NewReader([]byte{1})},
		[]int{100, 250, -5}, &out)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("mixPCM timeout = %v", err)
	}
	if out.Len() == 0 {
		t.Fatal("mixPCM n'a rien ecrit")
	}
	// Branche sans donnees : ecrit des zeros.
	pr1, pw1 := io.Pipe()
	defer func() { _ = pw1.Close(); _ = pr1.Close() }()
	ctx2, cancel2 := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel2()
	var zeros bytes.Buffer
	if err := mixPCM(ctx2, []io.Reader{pr1}, []int{100}, &zeros); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("mixPCM inactif = %v", err)
	}
	if zeros.Len() == 0 {
		t.Fatal("mixPCM inactif doit ecrire des zeros")
	}
	// Contexte deja annule.
	cctx, ccancel := context.WithCancel(context.Background())
	ccancel()
	if err := mixPCM(cctx, []io.Reader{bytes.NewReader(frame(1, 1))}, []int{100}, io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatalf("mixPCM annule = %v", err)
	}
	// Erreur d'ecriture.
	errWrite := errors.New("ecriture")
	wctx, wcancel := context.WithTimeout(context.Background(), time.Second)
	defer wcancel()
	if err := mixPCM(wctx, []io.Reader{bytes.NewReader(frame(1, 1))}, []int{100}, errWriter{err: errWrite}); !errors.Is(err, errWrite) {
		t.Fatalf("mixPCM erreur sortie = %v", err)
	}

	// parseAudioApps : filtres, doublons, hex invalide, limite 8.
	enc := func(s string) string { return hex.EncodeToString([]byte(s)) }
	var sb strings.Builder
	sb.WriteString("junk\n")
	sb.WriteString("RELAI_AUDIO_APP pid=1 name=" + enc("Chrome") + "\n")
	sb.WriteString("RELAI_AUDIO_APP pid=2 name=" + enc("chrome") + "\n")
	sb.WriteString("RELAI_AUDIO_APP pid=3 name=" + enc("ts3client_win64") + "\n")
	sb.WriteString("RELAI_AUDIO_APP pid=4 name=zz\n")
	sb.WriteString("RELAI_AUDIO_APP pid=5 badfield name=" + enc("Spotify") + "\n")
	sb.WriteString("RELAI_AUDIO_APP pid=6 name=" + enc("relai_go") + "\n")
	for i := range 10 {
		fmt.Fprintf(&sb, "RELAI_AUDIO_APP pid=%d name=%s\n", 100+i, enc(fmt.Sprintf("App%d", i)))
	}
	apps := parseAudioApps([]byte(sb.String()))
	if len(apps) != 8 || apps[0].Name != "Chrome" || apps[0].PID != 1 {
		t.Fatalf("parseAudioApps = %+v", apps)
	}
	// ListAudioApps : outil absent puis outil helper.
	t.Setenv("RELAI_TOOL_RELAI-AUDIO", filepath.Join(t.TempDir(), "absent.exe"))
	if got := ListAudioApps(context.Background()); got != nil {
		t.Fatalf("ListAudioApps outil absent = %+v", got)
	}
	exe := testHelperExe(t)
	t.Setenv("RELAI_TOOL_RELAI-AUDIO", exe)
	t.Setenv("RELAI_TEST_HELPER_MODE", "audio-list")
	if got := ListAudioApps(context.Background()); len(got) != 1 || got[0].Name != "Chrome" || got[0].PID != 42 {
		t.Fatalf("ListAudioApps helper = %+v", got)
	}
}

type errWriter struct{ err error }

func (e errWriter) Write([]byte) (int, error) { return 0, e.err }

func TestCoverAudioStartupHelpers(t *testing.T) {
	exe := testHelperExe(t)
	t.Setenv("RELAI_TOOL_RELAI-AUDIO", exe)
	t.Setenv("RELAI_TEST_HELPER_MODE", "audio-ready")
	ctx := context.Background()
	cp, err := startSystemAudioPCM(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(cp.cmd.Args, " "), "ts3client_win64.exe") {
		t.Fatalf("args exclude = %v", cp.cmd.Args)
	}
	cp.stop()
	cp, err = startSystemAudioPCM(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(cp.cmd.Args, " "), "exclude-pid 4") {
		t.Fatalf("args all = %v", cp.cmd.Args)
	}
	cp.stop()
	cp, err = startSelectedAudioPCM(ctx, 1234, "ignored")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(cp.cmd.Args, " "), "include-pid 1234") {
		t.Fatalf("args pid = %v", cp.cmd.Args)
	}
	cp.stop()
	cp, err = startSelectedAudioPCM(ctx, 0, "MonApp")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(cp.cmd.Args, " "), "include-process MonApp.exe") {
		t.Fatalf("args nom = %v", cp.cmd.Args)
	}
	cp.stop()
	if _, err := startSelectedAudioPCM(ctx, 0, ""); err == nil {
		t.Fatal("selection vide doit echouer")
	}

	t.Setenv("RELAI_TEST_HELPER_MODE", "audio-fail")
	t.Setenv("RELAI_TOOL_RELAI-AUDIO", exe)
	if _, err := startRelaiAudioPCM(ctx, nil); err == nil || !strings.Contains(err.Error(), "relai-audio:") {
		t.Fatalf("audio-fail = %v", err)
	}
	if _, err := startRelaiAudioPCM(ctx, nil); err == nil {
		t.Fatal("double appel audio-fail doit echouer")
	}

	t.Setenv("RELAI_TEST_HELPER_MODE", "audio-silent")
	oldTimeout := audioReadyTimeout
	audioReadyTimeout = 30 * time.Millisecond
	t.Cleanup(func() { audioReadyTimeout = oldTimeout })
	if _, err := startRelaiAudioPCM(ctx, nil); err == nil || !strings.Contains(err.Error(), "delai") {
		t.Fatalf("timeout audio = %v", err)
	}
	audioReadyTimeout = 2 * time.Second
	var cancelErr error
	for range 8 {
		cctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(20*time.Millisecond, cancel)
		_, cancelErr = startRelaiAudioPCM(cctx, nil)
		cancel()
		if errors.Is(cancelErr, context.Canceled) {
			break
		}
	}
	if !errors.Is(cancelErr, context.Canceled) {
		t.Fatalf("contexte annule = %v", cancelErr)
	}
	// Outil absent et executable introuvable.
	t.Setenv("RELAI_TEST_HELPER_MODE", "")
	t.Setenv("RELAI_TOOL_RELAI-AUDIO", "")
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("RELAI_TOOL_DIR", "")
	t.Setenv("PATH", "")
	if _, err := startRelaiAudioPCM(ctx, nil); err == nil || !strings.Contains(err.Error(), "introuvable") {
		t.Fatalf("outil absent = %v", err)
	}
	t.Setenv("RELAI_TOOL_RELAI-AUDIO", filepath.Join(t.TempDir(), "absent.exe"))
	if _, err := startRelaiAudioPCM(ctx, nil); err == nil {
		t.Fatal("executable absent doit echouer au demarrage")
	}
	if got := lastLine(" \n "); got != "" {
		t.Fatalf("lastLine vide = %q", got)
	}
	if got := lastLine("a\nb\n"); got != "b" {
		t.Fatalf("lastLine = %q", got)
	}
}

type mutexBuffer struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	closed bool
}

func (m *mutexBuffer) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.buf.Write(p)
}
func (m *mutexBuffer) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	return nil
}
func (m *mutexBuffer) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

func buildOggOpusFixture() []byte {
	var buf bytes.Buffer
	ow := newOggWriter(&buf)
	_ = ow.writeOpusHeader()
	_ = ow.writePage(0, 960, []byte("paquet1"))
	_ = ow.writePage(0, 1920, []byte("paquet2"))
	return buf.Bytes()
}

func oggOpusFixture(t *testing.T) []byte {
	t.Helper()
	ogg := buildOggOpusFixture()
	if !bytes.HasPrefix(ogg, []byte("OggS")) {
		t.Fatal("fixture Ogg invalide")
	}
	return ogg
}

func TestCoverPumpAudioAndPlayback(t *testing.T) {
	ogg := oggOpusFixture(t)
	stdin := &mutexBuffer{}
	ff := &childProc{stdin: stdin, stdout: io.NopCloser(bytes.NewReader(ogg))}
	var packets [][]byte
	err := pumpAudioEncodeReader(strings.NewReader("pcm"), ff, func(pkt []byte) error {
		packets = append(packets, append([]byte(nil), pkt...))
		return nil
	})
	if !errors.Is(err, io.EOF) || len(packets) != 2 || string(packets[0]) != "paquet1" {
		t.Fatalf("pump = %v %q", err, packets)
	}
	deadline := time.Now().Add(time.Second)
	for !stdin.isClosed() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	// Erreur emise par le callback.
	stopErr := errors.New("stop")
	ff2 := &childProc{stdin: &mutexBuffer{}, stdout: io.NopCloser(bytes.NewReader(ogg))}
	count := 0
	err = pumpAudioEncodeReader(strings.NewReader("pcm"), ff2, func([]byte) error {
		count++
		return stopErr
	})
	if !errors.Is(err, stopErr) || count != 1 {
		t.Fatalf("pump stop = %v count=%d", err, count)
	}

	// startOpusEncode / startOpusDecode avec faux ffmpeg.
	helperExe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-pcm")
	enc, err := startOpusEncode(context.Background(), helperExe, 0)
	if err != nil {
		t.Fatal(err)
	}
	enc.stop()
	dec, err := startOpusDecode(context.Background(), helperExe)
	if err != nil {
		t.Fatal(err)
	}
	dec.stop()

	// audioPlayback : fake player + faux decodeur.
	origOpenPlayer := openAudioPlayer
	t.Cleanup(func() { openAudioPlayer = origOpenPlayer })
	openAudioPlayer = func() (*Player, error) { return &Player{}, nil }
	var vol atomic.Int32
	vol.Store(50)
	ap := newAudioPlayback(&vol)
	ap.writePacket(context.Background(), helperExe, []byte{1, 2, 3})
	time.Sleep(30 * time.Millisecond)
	ap.close()
	if !ap.closed {
		t.Fatal("close non marque")
	}
	ap.writePacket(context.Background(), helperExe, []byte{1, 2, 3}) // deja ferme
	// Erreur du decodeur.
	apBad := newAudioPlayback(&vol)
	apBad.writePacket(context.Background(), filepath.Join(t.TempDir(), "absent-ffmpeg.exe"), []byte{1})
	apBad.close()
	// Erreur d'ouverture du lecteur audio.
	openAudioPlayer = func() (*Player, error) { return nil, errors.New("pas de sortie") }
	apNoOut := newAudioPlayback(&vol)
	apNoOut.writePacket(context.Background(), helperExe, []byte{1})
	apNoOut.close()
	// started sans ogg.
	openAudioPlayer = func() (*Player, error) { return &Player{}, nil }
	apNoOgg := newAudioPlayback(&vol)
	apNoOgg.started = true
	apNoOgg.writePacket(context.Background(), helperExe, []byte{1})
	apNoOgg.close()
}

func TestCoverStartChildErrorsAndStderrTruncation(t *testing.T) {
	helperExe := testHelperExe(t)
	if _, err := startChild(context.Background(), filepath.Join(t.TempDir(), "absent.exe"), []string{"x"}, true); err == nil {
		t.Fatal("startChild exe absent doit echouer")
	}
	t.Setenv("RELAI_TEST_HELPER_MODE", "stderr-big")
	cp, err := startChild(context.Background(), helperExe, []string{"x"}, false)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(cp.stderrString(), "TAIL") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := cp.stderrString(); !strings.Contains(got, "TAIL") || len(got) > 4096 {
		t.Fatalf("stderr tronque = %d %q", len(got), got[len(got)-20:])
	}
	cp.stop()
	cp.stop()
}
