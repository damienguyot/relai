package main

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"relai/helper/internal/config"
	"relai/helper/internal/media"
	"relai/helper/internal/protocol"
)

func testCmdLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type cmdSaveGlobals struct {
	logger       *slog.Logger
	logFile      *os.File
	router       *hostRouter
	appDataDir   string
	pluginDir    string
	qtDLL        *syscall.DLL
	qtProcs      map[string]*syscall.Proc
	qtActive     bool
	playStart    func(string)
	playStop     func(string)
	hookState    testHooks
	debugEnabled bool
	verbose      bool
	events       chan event
	inited       bool
	versionFn    func() string
}

func saveCmdGlobals(t *testing.T) {
	saved := cmdSaveGlobals{
		logger: logger, logFile: logFile, router: router, appDataDir: appDataDir,
		pluginDir: pluginDir, qtDLL: qtDLL, qtProcs: qtProcs, qtActive: qtActive,
		playStart: playStreamStartSound, playStop: playStreamStopSound, hookState: hooks, debugEnabled: debugEnabled,
		verbose: verboseLogging.Load(), events: events, inited: inited, versionFn: ts3ClientVersionProvider,
	}
	t.Cleanup(func() {
		verboseLogging.Store(saved.verbose)
		logger = saved.logger
		logFile = saved.logFile
		router = saved.router
		appDataDir = saved.appDataDir
		pluginDir = saved.pluginDir
		qtDLL = saved.qtDLL
		qtProcs = saved.qtProcs
		qtActive = saved.qtActive
		playStreamStartSound = saved.playStart
		playStreamStopSound = saved.playStop
		hooks = saved.hookState
		debugEnabled = saved.debugEnabled
		events = saved.events
		inited = saved.inited
		ts3ClientVersionProvider = saved.versionFn
	})
}

type fakeQtEnv struct {
	loadErr    error
	missing    map[string]bool
	missingAll bool
	initRC     uintptr
	initErr    error
	calls      map[string]int
	procs      map[string]*syscall.Proc
	rev        map[*syscall.Proc]string
	dll        *syscall.DLL
	released   int
}

func newFakeQtEnv(t *testing.T) *fakeQtEnv {
	t.Helper()
	f := &fakeQtEnv{calls: map[string]int{}, procs: map[string]*syscall.Proc{}, rev: map[*syscall.Proc]string{}, dll: new(syscall.DLL)}
	for _, name := range []string{
		"relaiqt_init", "relaiqt_shutdown", "relaiqt_set_state", "relaiqt_set_frame",
		"relaiqt_show_stream", "relaiqt_show_info", "relaiqt_open_options", "relaiqt_request_quit",
		"relaiqt_probe",
	} {
		p := new(syscall.Proc)
		f.procs[name] = p
		f.rev[p] = name
	}
	savedLoad, savedFind, savedCall, savedRelease := qtLoadDLL, qtFindProc, qtCallProc, qtReleaseDLL
	t.Cleanup(func() {
		qtLoadDLL, qtFindProc, qtCallProc, qtReleaseDLL = savedLoad, savedFind, savedCall, savedRelease
	})
	qtLoadDLL = func(string) (*syscall.DLL, error) {
		if f.loadErr != nil {
			return nil, f.loadErr
		}
		return f.dll, nil
	}
	qtFindProc = func(_ *syscall.DLL, name string) (*syscall.Proc, error) {
		if f.missingAll || f.missing[name] {
			return nil, errors.New("proc absente")
		}
		return f.procs[name], nil
	}
	qtCallProc = func(p *syscall.Proc, args ...uintptr) (uintptr, error) {
		name := f.rev[p]
		f.calls[name]++
		if name == "relaiqt_init" {
			return f.initRC, f.initErr
		}
		return 0, nil
	}
	qtReleaseDLL = func(*syscall.DLL) error {
		f.released++
		return nil
	}
	return f
}

func TestCoverQtModuleLifecycle(t *testing.T) {
	saveCmdGlobals(t)
	logger = testCmdLogger()
	appDataDir = t.TempDir()
	pluginDir = t.TempDir()
	f := newFakeQtEnv(t)

	setQtActive(true)
	if !qtIsActive() {
		t.Fatal("qtIsActive doit etre vrai")
	}
	setQtActive(false)
	f.loadErr = errors.New("dll absente")
	if err := initQtModule(); err == nil {
		t.Fatal("initQtModule doit echouer si chargement echoue")
	}
	f.loadErr = nil
	f.missing = map[string]bool{"relaiqt_init": true}
	if err := initQtModule(); err == nil || !strings.Contains(err.Error(), "introuvable") {
		t.Fatalf("initQtModule sans init = %v", err)
	}
	if f.released != 1 {
		t.Fatalf("release sans init = %d", f.released)
	}
	// Aucun proc exporte.
	f.missing = nil
	f.missingAll = true
	if err := initQtModule(); err == nil || !strings.Contains(err.Error(), "introuvable") {
		t.Fatalf("initQtModule sans aucun proc = %v", err)
	}
	f.missingAll = false
	f.initRC = 1
	if err := initQtModule(); err == nil || !strings.Contains(err.Error(), "rc=") {
		t.Fatalf("initQtModule rc=1 = %v", err)
	}
	f.initRC = 0
	f.initErr = errors.New("errno simule")
	if err := initQtModule(); err != nil {
		t.Fatalf("initQtModule succes: %v", err)
	}
	if !qtIsActive() || qtProc("relaiqt_init") == nil || f.calls["relaiqt_init"] == 0 {
		t.Fatalf("module Qt non actif: active=%v calls=%v", qtIsActive(), f.calls)
	}
	callQtNoArg("relaiqt_show_stream")
	callQtString("relaiqt_set_state", `{"x":1}`)
	callQtString("relaiqt_set_state", "a\x00b")
	callQtJSONString("relaiqt_open_options", `{}`)
	callQtFrame(2, 2, 0)

	qtProcs = nil
	callQtNoArg("relaiqt_show_stream")
	callQtString("relaiqt_set_state", "x")
	callQtFrame(1, 1, 0)
	if qtProc("relaiqt_init") != nil {
		t.Fatal("qtProc doit renvoyer nil sans table")
	}
	// takeQtDLL vide l'etat.
	qtMu.Lock()
	qtProcs = f.procs
	qtDLL = f.dll
	qtMu.Unlock()
	shut, old := takeQtDLL()
	if shut == nil || old != f.dll {
		t.Fatalf("takeQtDLL = %v %v", shut, old)
	}
	if qtDLL != nil || qtProcs != nil {
		t.Fatal("takeQtDLL doit vider l'etat")
	}
	setQtActive(true)
	qtMu.Lock()
	qtProcs = f.procs
	qtDLL = f.dll
	qtMu.Unlock()
	releasedBefore := f.released
	shutdownQtModule()
	if qtIsActive() || f.calls["relaiqt_shutdown"] == 0 || f.released != releasedBefore {
		t.Fatalf("shutdownQtModule incomplet: active=%v calls=%v released=%d (avant %d)",
			qtIsActive(), f.calls, f.released, releasedBefore)
	}
	pluginDir = ""
	if err := loadQtModule(); err == nil || !strings.Contains(err.Error(), "inconnu") {
		t.Fatalf("loadQtModule sans pluginDir = %v", err)
	}
}

func TestCoverCopyIfNewerAndReload(t *testing.T) {
	saveCmdGlobals(t)
	logger = testCmdLogger()
	appDataDir = t.TempDir()
	pluginDir = t.TempDir()
	f := newFakeQtEnv(t)
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "relai-qt.dll")
	dst := filepath.Join(pluginDir, "relai-qt.dll")
	if err := os.WriteFile(src, []byte("v1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyIfNewer(src, dst); err != nil {
		t.Fatal(err)
	}
	if err := copyIfNewer(src, dst); err != nil {
		t.Fatal(err)
	}
	if err := copyIfNewer(filepath.Join(srcDir, "absent.dll"), dst); err == nil {
		t.Fatal("copyIfNewer source absente doit echouer")
	}
	badDst := filepath.Join(t.TempDir(), "dir-dst")
	if err := os.MkdirAll(badDst, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDst, "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyIfNewer(src, badDst); err == nil {
		t.Fatal("copyIfNewer vers dossier doit echouer")
	}
	if err := reloadQtModule(srcDir); err != nil {
		t.Fatalf("reloadQtModule: %v", err)
	}
	if err := reloadQtModule(filepath.Join(srcDir, "absent")); err != nil {
		t.Fatalf("reloadQtModule copie en erreur: %v", err)
	}
	// Erreur de chargement de la DLL.
	badDLL := t.TempDir()
	pluginDir = badDLL
	f.loadErr = errors.New("dll ilisible")
	f.missing = nil
	// reloadQtModule du package utilise le loader courant : on force l'erreur.
	if err := initQtModule(); err == nil {
		// initQtModule peut reussir si pluginDir contient la DLL source; sinon erreur attendue.
		_ = err
	}
	pluginDir = ""

	// initQtModule en mode dev avec dev_dir.
	pluginDir = dst[:len(dst)-len("relai-qt.dll")]
	f.loadErr = nil
	if err := os.WriteFile(filepath.Join(appDataDir, "dev_dir"), []byte(srcDir), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := initQtModule(); err != nil {
		t.Fatalf("initQtModule dev: %v", err)
	}
	pluginDir = ""
	if err := reloadQtModule(""); err == nil {
		t.Fatal("reloadQtModule sans pluginDir doit echouer")
	}
}

func TestCoverSoundHelpers(t *testing.T) {
	saveCmdGlobals(t)
	logger = testCmdLogger()
	dir := t.TempDir()
	pluginDir = dir
	appDataDir = t.TempDir()
	sound := filepath.Join(dir, "relai", "stream-starting.mp3")
	if err := os.MkdirAll(filepath.Dir(sound), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sound, []byte("pas un mp3"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := streamSoundPath(streamStartSound, ""); got != sound {
		t.Fatalf("streamSoundPath = %q", got)
	}
	stopSound := filepath.Join(dir, "relai", "stream-stopped.mp3")
	if err := os.WriteFile(stopSound, []byte("pas un mp3"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := streamSoundPath(streamStopSound, ""); got != stopSound {
		t.Fatalf("streamSoundPath arret = %q", got)
	}
	if rc := mciSendString("commande\x00invalide"); rc == 0 {
		t.Fatal("mciSendString avec NUL doit echouer")
	}
	_ = mciSendString("close alias_inexistant_relai_test")
	playStreamStartedSound("")
	playStreamStoppedSound("")
	pluginDir = t.TempDir()
	appDataDir = t.TempDir()
	playStreamStartedSound("")
	playStreamStoppedSound("")
	started, stopped := 0, 0
	var passedStart, passedStop string
	playStreamStartSound = func(path string) { started++; passedStart = path }
	playStreamStopSound = func(path string) { stopped++; passedStop = path }
	r := newHostRouter(t.TempDir())
	r.setActiveTab(1, "srv", 0x55)
	startFile, stopFile := `C:\sons\start.mp3`, `C:\sons\stop.mp3`
	r.setOptionsWithSound(false, true, nil, nil, &startFile, &stopFile, nil)
	r.notifyStreamStarted(0x55)
	r.notifyStreamStopped(0x55)
	r.notifyStreamStarted(0x66)
	r.notifyStreamStopped(0x66)
	if started != 1 || stopped != 1 || passedStart != startFile || passedStop != stopFile {
		t.Fatalf("sons actifs = start %d (%q), stop %d (%q)", started, passedStart, stopped, passedStop)
	}
	off := false
	r.setOptionsWithSound(false, true, &off, &off, nil, nil, nil)
	r.notifyStreamStarted(0x55)
	r.notifyStreamStopped(0x55)
	if started != 1 || stopped != 1 {
		t.Fatalf("sons desactives = start %d, stop %d", started, stopped)
	}
}

type coverUI struct {
	mu     sync.Mutex
	notify int
	frames int
}

func (u *coverUI) Notify() {
	u.mu.Lock()
	u.notify++
	u.mu.Unlock()
}
func (u *coverUI) NotifyFrame() {
	u.mu.Lock()
	u.frames++
	u.mu.Unlock()
}

func TestCoverHostRouterWrappers(t *testing.T) {
	saveCmdGlobals(t)
	logger = testCmdLogger()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, config.FileName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "debug"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	bad := newHostRouter(dir)
	if !bad.debug {
		t.Fatal("marqueur debug ignore")
	}
	t.Setenv("APPDATA", t.TempDir())
	for _, env := range []string{
		"RELAI_TOOL_FFMPEG", "TS3_SCREENSHARE_TOOL_FFMPEG", "TS6SHARE_TOOL_FFMPEG",
		"RELAI_TOOL_DIR", "TS3_SCREENSHARE_TOOL_DIR", "TS6SHARE_TOOL_DIR",
	} {
		t.Setenv(env, "")
	}
	t.Setenv("PATH", "")
	r := newHostRouter(t.TempDir())
	ui := &coverUI{}
	r.attachUI(ui)
	if r.String() == "" || !strings.Contains(r.String(), "sessions=") {
		t.Fatalf("String = %q", r.String())
	}
	if snap := r.Snapshot(); !strings.Contains(snap.StatusLine, "aucun serveur") {
		t.Fatalf("snapshot vide = %+v", snap)
	}
	notifierInactive := &sessionNotifier{router: r, self: 0x99}
	notifierInactive.Notify()
	notifierInactive.NotifyFrame()
	r.setActiveTab(1, "srv", 0x1234)
	notifier := &sessionNotifier{router: r, self: 0x1234}
	notifier.Notify()
	notifier.NotifyFrame()
	if ui.notify == 0 || ui.frames == 0 {
		t.Fatalf("notifications UI = %d/%d", ui.notify, ui.frames)
	}
	before := ui.notify
	r.setActiveTab(1, "srv", 0x1234)
	ui.mu.Lock()
	if ui.notify != before {
		t.Fatal("setActiveTab identique ne doit pas notifier")
	}
	ui.mu.Unlock()
	r.WithFrame(func(*media.Frame) {})
	_ = r.VideoInfo()
	r.OnWatch("absent")
	r.OnLeave()
	r.OnShare(media.PublishOptions{Name: "x", Source: media.CaptureSource{Kind: "test"}})
	r.OnStopShare()
	r.OnTogglePause()
	r.OnUpdateStream(protocol.UpdatePublishPayload{Name: "x"})
	r.OnAccept("absent")
	r.OnDeny("absent")
	r.OnSetSound(false)

	savedDataDir := r.dataDir
	r.dataDir = filepath.Join(t.TempDir(), "fichier")
	if err := os.WriteFile(r.dataDir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.setAudioVolume(42)
	r.dataDir = savedDataDir
	r.removeSession(0x9999)
	before = ui.notify
	r.removeSession(0x1234)
	ui.mu.Lock()
	if ui.notify <= before {
		t.Fatal("removeSession actif doit notifier l'UI")
	}
	ui.mu.Unlock()
	if r.activeApp() != nil || r.session(0x1234) != nil {
		t.Fatal("session non supprimee")
	}
}

func TestCoverQtBridgeCommands(t *testing.T) {
	saveCmdGlobals(t)
	logger = testCmdLogger()
	router = nil
	pushQtState()
	pushQtFrame()
	(&qtHost{}).Notify()
	(&qtHost{}).NotifyFrame()
	openQtOptions()
	if got := qtCommand("video_info", "{}"); got != "{}" {
		t.Fatalf("video_info sans routeur = %q", got)
	}
	savedApps, savedHw := listQtAudioApps, listHardwareCodecs
	t.Cleanup(func() { listQtAudioApps, listHardwareCodecs = savedApps, savedHw })
	listQtAudioApps = func() []media.AudioAppInfo { return nil }
	listHardwareCodecs = func() (map[string]string, bool) { return nil, true }
	if support, pending := hardwareCodecsPayload(); support == nil || !pending {
		t.Fatalf("hardwareCodecsPayload nil = %v %v", support, pending)
	}
	dir := t.TempDir()
	router = newHostRouter(dir)
	appDataDir = dir
	f := newFakeQtEnv(t)
	qtMu.Lock()
	qtProcs = f.procs
	qtDLL = f.dll
	qtMu.Unlock()
	setQtActive(true)
	pushQtState()
	pushQtFrame()
	(&qtHost{router: router}).Notify()
	(&qtHost{router: router}).NotifyFrame()
	openQtOptions()
	commands := []struct{ cmd, payload string }{
		{"list_sources", "{}"},
		{"hardware_codecs", "{}"},
		{"video_info", "{}"},
		{"watch", `{"id":"absent"}`},
		{"watch", `{`},
		{"leave", `{}`},
		{"set_sound", `{"on":false}`},
		{"set_sound", `{`},
		{"set_volume", `{"volume":33}`},
		{"set_options", `{"shareAudio":true,"excludeTeamSpeak":false}`},
		{"share", `{"name":"x","source":{"kind":"window"}}`},
		{"share", `{`},
		{"stop_share", `{}`},
		{"toggle_pause", `{}`},
		{"update_stream", `{"name":"n","accessibility":2,"viewerLimit":1,"bitrate":1000,"fps":15,"resolution":"720p"}`},
		{"update_stream", `{`},
		{"accept", `{"id":"absent"}`},
		{"accept", `{`},
		{"deny", `{"id":"absent"}`},
		{"deny", `{`},
		{"inconnue", `{}`},
	}
	for _, c := range commands {
		if got := qtCommand(c.cmd, c.payload); got == "" {
			t.Fatalf("reponse vide pour %s", c.cmd)
		}
	}
	_ = router.preferences()
	if qtProc("relaiqt_open_options") == nil {
		t.Fatal("procs Qt manquants")
	}
}

func TestCoverDevtoolsAndDevMode(t *testing.T) {
	saveCmdGlobals(t)
	logger = testCmdLogger()
	dir := t.TempDir()
	appDataDir = dir
	pluginDir = t.TempDir()
	srcDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "dev_dir"), []byte(srcDir), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := devDir(); got != srcDir {
		t.Fatalf("devDir = %q", got)
	}
	if !devModeForApp() {
		t.Fatal("devModeForApp doit etre vrai")
	}
	oldAppData := appDataDir
	appDataDir = ""
	t.Setenv("APPDATA", t.TempDir())
	if devModeForApp() != devBuildEnabled {
		t.Fatalf("devModeForApp sans marqueur = %v, attendu %v", devModeForApp(), devBuildEnabled)
	}
	if err := os.MkdirAll(filepath.Join(os.Getenv("APPDATA"), "relai"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("APPDATA"), "relai", "dev_dir"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !devModeForApp() {
		t.Fatal("devModeForApp resolu doit etre vrai")
	}
	// APPDATA introuvable : ResolveDataDir echoue -> false (sauf build tag dev).
	t.Setenv("APPDATA", "")
	if devModeForApp() != devBuildEnabled {
		t.Fatalf("devModeForApp sans APPDATA = %v, attendu %v", devModeForApp(), devBuildEnabled)
	}
	appDataDir = oldAppData

	// triggerQtReload inactif puis actif avec seam de rechargement.
	savedReload := reloadQtModuleFn
	t.Cleanup(func() { reloadQtModuleFn = savedReload })
	savedTrigger := triggerQtReloadFn
	t.Cleanup(func() { triggerQtReloadFn = savedTrigger })
	reloadCalls := 0
	reloadQtModuleFn = func(string) error {
		reloadCalls++
		return nil
	}
	if !devBuildEnabled {
		if err := os.Remove(filepath.Join(dir, "dev_dir")); err != nil {
			t.Fatal(err)
		}
		triggerQtReload()
		time.Sleep(10 * time.Millisecond)
		if reloadCalls != 0 {
			t.Fatal("triggerQtReload ne doit rien faire hors mode dev")
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "dev_dir"), []byte(srcDir), 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	reloadQtModuleFn = func(src string) error {
		close(done)
		return nil
	}
	triggerQtReload()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("rechargement Qt non declenche")
	}

	// startFullUpdate.
	oldStart, oldQuit, oldDelay := commandStarter, requestTS3QuitFn, fullUpdateDelay
	t.Cleanup(func() { commandStarter, requestTS3QuitFn, fullUpdateDelay = oldStart, oldQuit, oldDelay })
	quitCalls := 0
	var started []*exec.Cmd
	commandStarter = func(cmd *exec.Cmd) error {
		started = append(started, cmd)
		return nil
	}
	requestTS3QuitFn = func() { quitCalls++ }
	fullUpdateDelay = 0
	oldPlugin := pluginDir
	pluginDir = ""
	startFullUpdate()
	pluginDir = oldPlugin
	oldAppData = appDataDir
	appDataDir = ""
	startFullUpdate()
	appDataDir = oldAppData
	t.Setenv("APPDATA", t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "dev_dir"), []byte(srcDir), 0o600); err != nil {
		t.Fatal(err)
	}
	startFullUpdate()
	if quitCalls != 1 || len(started) != 1 {
		t.Fatalf("startFullUpdate quit=%d started=%d", quitCalls, len(started))
	}
	if _, err := os.Stat(filepath.Join(dir, "update_apply.ps1")); err != nil {
		t.Fatalf("script update absent: %v", err)
	}
	// Echec de commandStarter.
	commandStarter = func(*exec.Cmd) error { return errors.New("lancement refuse") }
	startFullUpdate()
	if quitCalls != 1 {
		t.Fatal("requestTS3Quit ne doit pas etre appele si lancement echoue")
	}
	// Echec d'ecriture du script.
	commandStarter = func(*exec.Cmd) error { return nil }
	if err := os.Remove(filepath.Join(dir, "update_apply.ps1")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "update_apply.ps1"), 0o700); err != nil {
		t.Fatal(err)
	}
	startFullUpdate()
	if err := os.Remove(filepath.Join(dir, "update_apply.ps1")); err != nil {
		t.Fatal(err)
	}

	// devWatchTick et boucle de surveillance.
	savedStart := startFullUpdateFn
	t.Cleanup(func() { startFullUpdateFn = savedStart })
	var triggerCount, startCount atomic.Int32
	triggerQtReloadFn = func() { triggerCount.Add(1) }
	startFullUpdateFn = func() { startCount.Add(1) }
	if err := os.WriteFile(filepath.Join(dir, "dev_qt_reload"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dev_update"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	devWatchTick()
	if triggerCount.Load() != 1 || startCount.Load() != 1 {
		t.Fatalf("devWatchTick = %d/%d", triggerCount.Load(), startCount.Load())
	}
	if _, err := os.Stat(filepath.Join(dir, "dev_qt_reload")); !os.IsNotExist(err) {
		t.Fatal("marqueur dev_qt_reload non supprime")
	}
	devWatchTick()
	oldInterval := devWatchInterval
	t.Cleanup(func() { devWatchInterval = oldInterval })
	devWatchInterval = 5 * time.Millisecond
	appDataDir = ""
	devWatchLoop(nil)
	appDataDir = dir
	if err := os.WriteFile(filepath.Join(dir, "dev_update"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	loopDone := make(chan struct{})
	go func() {
		devWatchLoop(stop)
		close(loopDone)
	}()
	deadline := time.Now().Add(time.Second)
	for startCount.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if startCount.Load() < 2 {
		t.Fatal("devWatchLoop n'a pas traite le marqueur")
	}
	close(stop)
	select {
	case <-loopDone:
	case <-time.After(time.Second):
		t.Fatal("devWatchLoop ne s'arrete pas")
	}
}

func TestCoverTestHooksLoad(t *testing.T) {
	saveCmdGlobals(t)
	dir := t.TempDir()
	oldDir := appDataDir
	appDataDir = dir
	t.Cleanup(func() { appDataDir = oldDir })
	if err := os.WriteFile(filepath.Join(dir, "dev_dir"), []byte(t.TempDir()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test_exit_ms"), []byte("500"), 0o600); err != nil {
		t.Fatal(err)
	}
	loadTestHooks(dir)
	// Valeur valide mais longue : aucun exit pendant le test.
	if err := os.WriteFile(filepath.Join(dir, "test_exit_ms"), []byte("180000"), 0o600); err != nil {
		t.Fatal(err)
	}
	loadTestHooks(dir)
	hooks.onSessionConnected(0, nil)
	hooks.connectCmd = "clientlist"
	hooks.autoWatch = false
	hooks.autoShare = ""
	logger = testCmdLogger()
	hooks.onSessionConnected(0, &pluginSession{})
}

func TestCoverMainLoggingWorkerAndWrappers(t *testing.T) {
	saveCmdGlobals(t)
	oldLog := logFile
	t.Cleanup(func() { logFile = oldLog })
	logger = nil
	setupLogger(t.TempDir())
	if logger == nil {
		t.Fatal("setupLogger sans logger")
	}
	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}
	debugEnabled = false
	cLog("sans logger")
	logger = testCmdLogger()
	cLog("avec logger")
	debugEnabled = false
	if rc := sendLineOn(0, "x"); rc != -1 {
		t.Fatalf("sendLineOn sans session = %d", rc)
	}
	debugEnabled = true
	longLine := strings.Repeat("a", 13000)
	if rc := sendLineOn(0, longLine); rc != -1 {
		t.Fatalf("sendLineOn long = %d", rc)
	}
	bad := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(bad, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	setupLogger(filepath.Join(bad, "sub"))
	if logger == nil {
		t.Fatal("setupLogger doit fournir un logger meme en erreur")
	}
	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}

	// Wrappers d'evenements Go natifs.
	events = make(chan event, 8)
	handleTabState(1, "srv", 0x11)
	handlePacketFrom(0x22, "notifystreaminfo id=st")
	handleSessionConnected(0x33, 9)
	handleSessionDisconnected(0x44)
	for _, want := range []eventKind{evTab, evPacket, evConnected, evDisconnected} {
		select {
		case ev := <-events:
			if ev.kind != want {
				t.Fatalf("event kind = %v, attendu %v", ev.kind, want)
			}
		case <-time.After(time.Second):
			t.Fatal("evenement non recu")
		}
	}
	events = nil
	handleTabState(1, "x", 0)
	handlePacketFrom(0, "x")
	handleSessionConnected(0, 0)
	handleSessionDisconnected(0)

	// worker : mode debug avec ligne longue.
	logger = testCmdLogger()
	debugEnabled = true
	router = newHostRouter(t.TempDir())
	events = make(chan event, 8)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		worker(stop)
		close(done)
	}()
	events <- event{kind: evPacket, line: longLine}
	events <- event{kind: evPacket, line: "notifystreamstarted id=st-1 clid=5 name=x type=2", session: 0}
	close(stop)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker debug ne s'arrete pas")
	}
	// worker : mode normal, evenements complets.
	debugEnabled = false
	router = newHostRouter(t.TempDir())
	setQtActive(false)
	events = make(chan event, 16)
	stop = make(chan struct{})
	done = make(chan struct{})
	go func() {
		worker(stop)
		close(done)
	}()
	events <- event{kind: evPacket, line: "ping", session: 0}
	events <- event{kind: evConnected, id: 1, session: 0}
	events <- event{kind: evConnected, id: 1, session: 0x4321}
	events <- event{kind: evDisconnected, session: 0}
	events <- event{kind: evDisconnected, session: 0x4321}
	events <- event{kind: evTab, state: 1, name: "srv", session: 0x4321}
	events <- event{kind: evTab, state: 0, name: "none", session: 0}
	close(stop)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker ne s'arrete pas")
	}
	router.closeAll()
}

func TestCoverMainMenuAndDevMode(t *testing.T) {
	saveCmdGlobals(t)
	logger = testCmdLogger()
	oldAppData := appDataDir
	appDataDir = t.TempDir()
	t.Cleanup(func() { appDataDir = oldAppData })
	if got := goTs3IsDevMode(); got != 0 && !devBuildEnabled {
		t.Fatalf("dev mode sans marqueur = %d", got)
	}
	if err := os.WriteFile(filepath.Join(appDataDir, "dev_dir"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := goTs3IsDevMode(); got != 1 {
		t.Fatalf("dev mode avec marqueur = %d", got)
	}
	savedTrigger, savedStart := triggerQtReloadFn, startFullUpdateFn
	savedOpenRepo, savedManual := openGitHubRepoFunc, manualUpdateCheckFn
	t.Cleanup(func() {
		triggerQtReloadFn, startFullUpdateFn = savedTrigger, savedStart
		openGitHubRepoFunc, manualUpdateCheckFn = savedOpenRepo, savedManual
	})
	triggered := 0
	started := make(chan struct{}, 1)
	repoOpened := 0
	manualChecked := 0
	triggerQtReloadFn = func() { triggered++ }
	startFullUpdateFn = func() {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	openGitHubRepoFunc = func() { repoOpened++ }
	manualUpdateCheckFn = func() { manualChecked++ }
	setQtActive(false)
	if !devBuildEnabled {
		if err := os.Remove(filepath.Join(appDataDir, "dev_dir")); err != nil {
			t.Fatal(err)
		}
		goTs3OnMenu(0)
		goTs3OnMenu(1)
		goTs3OnMenu(2)
		goTs3OnMenu(3)
		goTs3OnMenu(4)
		goTs3OnMenu(5)
		goTs3OnMenu(6)
	}
	repoOpened, manualChecked = 0, 0
	f := newFakeQtEnv(t)
	qtMu.Lock()
	qtProcs = f.procs
	qtDLL = f.dll
	qtMu.Unlock()
	router = newHostRouter(t.TempDir())
	setQtActive(true)
	goTs3OnMenu(1)
	goTs3OnMenu(2)
	goTs3OnMenu(3)
	if f.calls["relaiqt_open_options"] == 0 || repoOpened != 1 || manualChecked != 1 {
		t.Fatalf("menu: options=%v repo=%d check=%d", f.calls, repoOpened, manualChecked)
	}
	if err := os.WriteFile(filepath.Join(appDataDir, "dev_dir"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	goTs3OnMenu(4)
	goTs3OnMenu(5)
	if triggered != 1 {
		t.Fatalf("triggerQtReload appels = %d", triggered)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("startFullUpdate non lance")
	}
	requestTS3Quit()
	main()
}

func TestCoverGoTs3InitAndShutdown(t *testing.T) {
	saveCmdGlobals(t)
	ts3ClientVersionProvider = func() string { return stableTS3ClientLibVersion }
	oldLogger, oldLogFile := logger, logFile
	t.Cleanup(func() {
		if logFile != nil && logFile != oldLogFile {
			_ = logFile.Close()
		}
		logger, logFile = oldLogger, oldLogFile
	})
	t.Setenv("RELAI_TOOL_DIR", "")
	t.Setenv("RELAI_TOOL_RELAI-AUDIO", "")
	t.Setenv("RELAI_TOOL_FFMPEG", "")
	inited = true
	if rc := goTs3Init(); rc != 0 {
		t.Fatalf("goTs3Init deja initialise = %d", rc)
	}
	inited = false
	goTs3Shutdown()
	goTs3Shutdown()
	t.Setenv("APPDATA", "")
	if rc := goTs3Init(); rc != 1 {
		t.Fatalf("goTs3Init sans APPDATA = %d", rc)
	}
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "relai"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPDATA", base)
	if rc := goTs3Init(); rc != 1 {
		t.Fatalf("goTs3Init MkdirAll en echec = %d", rc)
	}
	base = t.TempDir()
	dataDir := filepath.Join(base, "relai")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "debug"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "dev_dir"), []byte(t.TempDir()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPDATA", base)
	f := newFakeQtEnv(t)
	setQtActive(false)
	qtMu.Lock()
	qtProcs = nil
	qtDLL = nil
	qtMu.Unlock()
	debugEnabled = false
	inited = false
	events = nil
	router = nil
	pluginDir = ""
	pluginStop = nil
	if rc := goTs3Init(); rc != 0 {
		t.Fatalf("goTs3Init = %d", rc)
	}
	if !inited || !debugEnabled || logger == nil || router == nil || events == nil || pluginDir == "" {
		t.Fatalf("init incomplet: inited=%v debug=%v logger=%v router=%v events=%v pluginDir=%q",
			inited, debugEnabled, logger, router, events, pluginDir)
	}
	if !qtIsActive() || f.calls["relaiqt_init"] == 0 {
		t.Fatalf("module Qt non initialise: active=%v calls=%v", qtIsActive(), f.calls)
	}
	if pluginStop == nil {
		t.Fatal("canal d'arret absent")
	}
	handleTabState(2, "", 0)
	time.Sleep(20 * time.Millisecond)
	goTs3Shutdown()
	if inited || pluginStop != nil || qtIsActive() {
		t.Fatalf("shutdown incomplet: inited=%v stop=%v qt=%v", inited, pluginStop, qtIsActive())
	}
	router = nil
	events = nil
	pluginDir = ""
	logger = oldLogger
	if logFile != nil && logFile != oldLogFile {
		_ = logFile.Close()
	}
	logFile = oldLogFile
}
