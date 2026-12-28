package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captureIO remplace stdin/stdout/stderr par des fichiers temporaires le temps
// d'un appel et retourne les sorties capturees.
func captureIO(t *testing.T, stdin string, fn func()) (string, string) {
	t.Helper()
	dir := t.TempDir()
	inPath := filepath.Join(dir, "stdin")
	outPath := filepath.Join(dir, "stdout")
	errPath := filepath.Join(dir, "stderr")
	if err := os.WriteFile(inPath, []byte(stdin), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(inPath) //nolint:gosec // fichier temporaire/signal du harnais de test
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(outPath) //nolint:gosec // fichier temporaire/signal du harnais de test
	if err != nil {
		_ = in.Close()
		t.Fatal(err)
	}
	errFile, err := os.Create(errPath) //nolint:gosec // fichier temporaire/signal du harnais de test
	if err != nil {
		_ = in.Close()
		_ = out.Close()
		t.Fatal(err)
	}
	savedIn, savedOut, savedErr := os.Stdin, os.Stdout, os.Stderr
	os.Stdin, os.Stdout, os.Stderr = in, out, errFile
	func() {
		defer func() { os.Stdin, os.Stdout, os.Stderr = savedIn, savedOut, savedErr }()
		fn()
	}()
	os.Stdin, os.Stdout, os.Stderr = savedIn, savedOut, savedErr
	_ = in.Close()
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if err := errFile.Close(); err != nil {
		t.Fatal(err)
	}
	outBytes, _ := os.ReadFile(outPath) //nolint:gosec // fichier temporaire/signal du harnais de test
	errBytes, _ := os.ReadFile(errPath) //nolint:gosec // fichier temporaire/signal du harnais de test
	return string(outBytes), string(errBytes)
}

func TestAudioAndFilterArgsDetection(t *testing.T) {
	if !audioArgs([]string{"relai-audio", "--list-apps"}) {
		t.Fatal("--list-apps doit etre detecte")
	}
	if !audioArgs([]string{"x", "--exclude-pid", "4"}) || !audioArgs([]string{"x", "--include-process", "a.exe"}) ||
		!audioArgs([]string{"x", "--exit-on-stdin-eof"}) {
		t.Fatal("options audio non detectees")
	}
	if audioArgs([]string{"ffmpeg", "-i", "pipe:0"}) {
		t.Fatal("args ffmpeg ne doivent pas etre audio")
	}
	if audioArgs([]string{"relai-audio"}) {
		t.Fatal("programme seul n'est pas un arg audio")
	}
	if !hasFiltersArg([]string{"ffmpeg", "-filters"}) {
		t.Fatal("-filters doit etre detecte")
	}
	if hasFiltersArg([]string{"ffmpeg", "-i", "pipe:0"}) || hasFiltersArg([]string{"ffmpeg"}) {
		t.Fatal("-filters absent detecte a tort")
	}
}

func TestRunAudioModesWithCapturedIO(t *testing.T) {
	cases := []struct {
		mode   string
		stdin  string
		envSig bool
		want   int
		out    string
		err    string
	}{
		{mode: "audio-ready", want: 0, err: "RELAI_AUDIO_READY"},
		{mode: "audio-fail", want: 2, err: "echec simule audio"},
		{mode: "audio-silent", want: 0},
		{mode: "audio-block", want: 0, envSig: true},
		{mode: "audio-list", want: 0, out: "RELAI_AUDIO_APP pid=42 name="},
		{mode: "stderr-big", want: 0, err: "TAIL"},
		{mode: "inconnu", want: 1},
	}
	for _, tc := range cases {
		dir := t.TempDir()
		sig := filepath.Join(dir, "started")
		if tc.envSig {
			t.Setenv("RELAI_TEST_AUDIO_SIGNAL", sig)
		} else {
			t.Setenv("RELAI_TEST_AUDIO_SIGNAL", "")
		}
		var rc int
		out, errOut := captureIO(t, tc.stdin, func() { rc = runAudioMode(tc.mode) })
		if rc != tc.want {
			t.Fatalf("%s: rc=%d attendu %d", tc.mode, rc, tc.want)
		}
		if tc.out != "" && !strings.Contains(out, tc.out) {
			t.Fatalf("%s: stdout=%q sans %q", tc.mode, out, tc.out)
		}
		if tc.err != "" && !strings.Contains(errOut, tc.err) {
			t.Fatalf("%s: stderr=%q sans %q", tc.mode, errOut, tc.err)
		}
		if tc.envSig {
			if got, err := os.ReadFile(sig); err != nil || string(got) != "started" { //nolint:gosec // fichier temporaire/signal du harnais de test
				t.Fatalf("fichier signal: %q err=%v", got, err)
			}
		}
	}
}

func TestWriteHelpersOutput(t *testing.T) {
	bmp := buildTestBMP()
	if len(bmp) != 70 || string(bmp[:2]) != "BM" {
		t.Fatalf("BMP invalide: len=%d", len(bmp))
	}
	if binary.LittleEndian.Uint32(bmp[18:22]) != 2 || binary.LittleEndian.Uint32(bmp[22:26]) != 2 {
		t.Fatalf("dimensions BMP = %d x %d", binary.LittleEndian.Uint32(bmp[18:22]), binary.LittleEndian.Uint32(bmp[22:26]))
	}
	out, _ := captureIO(t, "", func() { writeIVFFrames() })
	if !strings.HasPrefix(out, "DKIF") {
		t.Fatalf("sortie IVF sans entete DKIF: %q", out[:min(8, len(out))])
	}
	out, _ = captureIO(t, "", func() { writeOggFixture() })
	if strings.Count(out, "OggS") != 4 || !strings.Contains(out, "OpusHead") || !strings.Contains(out, "paquet2") {
		t.Fatalf("pages Ogg invalides (len=%d)", len(out))
	}
	long := bytes.Repeat([]byte{0x5a}, 600)
	out, _ = captureIO(t, "", func() { writeOggPage(0, 0, 9, long) })
	if !strings.HasPrefix(out, "OggS") || len(out) != 27+3+600 {
		t.Fatalf("page Ogg longue invalide: len=%d", len(out))
	}
}

func TestIVFAndFallbackModes(t *testing.T) {
	var rc int
	var out, errOut string
	out, errOut = captureIO(t, "q", func() { rc = runIVFMode("ffmpeg-ivf") })
	if rc != 0 || !strings.HasPrefix(out, "DKIF") || errOut != "" {
		t.Fatalf("ffmpeg-ivf: rc=%d out=%q err=%q", rc, out[:min(8, len(out))], errOut)
	}
	savedArgs := os.Args
	defer func() { os.Args = savedArgs }()
	os.Args = []string{"helper", "-filters"}
	out, _ = captureIO(t, "", func() { rc = runIVFMode("ffmpeg-gfx-fallback") })
	if rc != 0 || !strings.Contains(out, "gfxcapture") {
		t.Fatalf("gfx-fallback filtres: rc=%d out=%q", rc, out)
	}
	os.Args = []string{"helper", "gfxcapture=1"}
	out, errOut = captureIO(t, "", func() { rc = runIVFMode("ffmpeg-gfx-fallback") })
	if rc != 1 || !strings.Contains(errOut, "indisponible") || out != "" {
		t.Fatalf("gfx-fallback indisponible: rc=%d out=%q err=%q", rc, out, errOut)
	}
	os.Args = []string{"helper"}
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	signal := filepath.Join(dir, "signal")
	if err := os.WriteFile(signal, []byte("stop"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELAI_TEST_READY_FILE", ready)
	t.Setenv("RELAI_TEST_EXIT_SIGNAL", signal)
	out, _ = captureIO(t, "", func() { rc = runIVFMode("ffmpeg-ivf-wait-exit") })
	if rc != 0 || !strings.HasPrefix(out, "DKIF") {
		t.Fatalf("ivf-wait-exit: rc=%d", rc)
	}
	if got, err := os.ReadFile(ready); err != nil || string(got) != "ready" { //nolint:gosec // fichier temporaire/signal du harnais de test
		t.Fatalf("fichier ready: %q err=%v", got, err)
	}

	for _, mode := range []string{"ffmpeg-chain-fallback", "ffmpeg-stall-fallback", "ffmpeg-ddastall"} {
		os.Args = []string{"helper"}
		out, errOut = captureIO(t, "", func() { rc = runFallbackMode(mode) })
		if rc != 0 || !strings.HasPrefix(out, "DKIF") || errOut != "" {
			t.Fatalf("%s sans filtre: rc=%d err=%q", mode, rc, errOut)
		}
	}
	os.Args = []string{"helper", "-filters"}
	out, _ = captureIO(t, "", func() { rc = runFallbackMode("ffmpeg-chain-fallback") })
	if rc != 0 || !strings.Contains(out, "ddagrab") {
		t.Fatalf("chain-fallback filtres: rc=%d out=%q", rc, out)
	}
	os.Args = []string{"helper", "-i", "gfxcapture=1"}
	_, errOut = captureIO(t, "", func() { rc = runFallbackMode("ffmpeg-chain-fallback") })
	if rc != 1 || !strings.Contains(errOut, "capture simulee indisponible") {
		t.Fatalf("chain-fallback gfx capture: rc=%d err=%q", rc, errOut)
	}
}

func TestOrderedRestartAndRunDispatch(t *testing.T) {
	dir := t.TempDir()
	eventFile := filepath.Join(dir, "events")
	t.Setenv("RELAI_TEST_EVENT_FILE", eventFile)
	savedArgs := os.Args
	defer func() { os.Args = savedArgs }()
	os.Args = []string{"helper", "-b:v", "1234"}
	var rc int
	_, _ = captureIO(t, "q", func() { rc = runOrderedRestart() })
	if rc != 0 {
		t.Fatalf("ordered restart rc=%d", rc)
	}
	events, err := os.ReadFile(eventFile) //nolint:gosec // fichier temporaire/signal du harnais de test
	if err != nil || !strings.Contains(string(events), "start 1234") || !strings.Contains(string(events), "stop 1234") {
		t.Fatalf("evenements=%q err=%v", events, err)
	}
	// EOF sans 'q' : evenement eof.
	if err := os.Remove(eventFile); err != nil {
		t.Fatal(err)
	}
	os.Args = []string{"helper"}
	_, _ = captureIO(t, "", func() { rc = runOrderedRestart() })
	if rc != 0 {
		t.Fatalf("ordered restart EOF rc=%d", rc)
	}
	events, _ = os.ReadFile(eventFile) //nolint:gosec // fichier temporaire/signal du harnais de test
	if !strings.Contains(string(events), "eof 0") {
		t.Fatalf("evenement eof absent: %q", events)
	}
	os.Args = []string{"helper", "-filters"}
	out, _ := captureIO(t, "", func() { rc = runOrderedRestart() })
	if rc != 0 || !strings.Contains(out, "gfxcapture") {
		t.Fatalf("ordered restart filtres: rc=%d out=%q", rc, out)
	}

	t.Setenv("RELAI_TEST_HELPER_MODE", "inconnu")
	_, errOut := captureIO(t, "", func() { rc = run() })
	if rc != 1 || !strings.Contains(errOut, "mode helper inconnu") {
		t.Fatalf("run inconnu: rc=%d err=%q", rc, errOut)
	}
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-h264")
	out, _ = captureIO(t, "", func() { rc = run() })
	if rc != 0 || !bytes.Contains([]byte(out), []byte{0, 0, 0, 1, 0x65, 0xaa}) {
		t.Fatalf("run h264: rc=%d", rc)
	}
	t.Setenv("RELAI_TEST_HELPER_MODE", "")
	t.Setenv("RELAI_TEST_AUDIO_MODE", "audio-list")
	os.Args = []string{"helper", "--list-apps"}
	out, _ = captureIO(t, "", func() { rc = run() })
	if rc != 0 || !strings.Contains(out, "RELAI_AUDIO_APP") {
		t.Fatalf("run audio args: rc=%d out=%q", rc, out)
	}
	t.Setenv("RELAI_TEST_FFMPEG_MODE", "ffmpeg-h264")
	os.Args = []string{"helper", "-i", "pipe:0"}
	out, _ = captureIO(t, "", func() { rc = run() })
	if rc != 0 || !strings.HasPrefix(out, "\x00\x00\x00\x01") {
		t.Fatalf("run ffmpeg args: rc=%d", rc)
	}
}
