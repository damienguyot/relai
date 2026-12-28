//go:build ts3e2e

package integration

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/pion/ice/v4"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
	"golang.org/x/sys/windows"
)

func requiredEnv(t *testing.T, name string) string {
	t.Helper()
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		t.Fatalf("%s requis pour la validation reelle TS3 (aucun skip silencieux)", name)
	}
	return v
}

func integrationRepoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copie %s -> %s: %v", src, dst, err)
	}
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func writeStageFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("ecriture %s: %v", path, err)
	}
}

// stageTS3Base prepare un profil TS3 isole dans un dossier temporaire. Le
// client officiel etant lance via ShellExecute (manifeste uiAccess), il
// n'herite pas des variables d'environnement du test : le profil est
// selectionne par -localconfig -configname=... et le dossier de donnees
// Relai par le marqueur test_data_dir place a cote de relai.dll.
func stageTS3Base(t *testing.T, repoRoot, profile string) (work, dataDir string) {
	t.Helper()
	dist := filepath.Join(repoRoot, "dist", "relai")
	for _, rel := range []string{"relai.dll", "relai-qt.dll", filepath.Join("relai", "ffmpeg.exe"), filepath.Join("relai", "relai-audio.exe")} {
		if !fileExists(filepath.Join(dist, rel)) {
			t.Fatalf("binaire %s absent de dist\\relai (lancer scripts\\relai.bat build)", rel)
		}
	}
	work = t.TempDir()
	appData := filepath.Join(work, "appdata")
	profileDst := filepath.Join(appData, "TS3Client")
	copyTree(t, profile, profileDst)
	plugins := filepath.Join(profileDst, "plugins")
	if err := os.MkdirAll(plugins, 0o755); err != nil {
		t.Fatal(err)
	}
	copyTree(t, dist, plugins)
	dataDir = filepath.Join(appData, "relai")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeStageFile(t, filepath.Join(plugins, "test_data_dir"), dataDir)
	cfg := `{
  "shareAudio": false,
  "excludeTeamSpeak": true,
  "volume": 100,
  "language": "en",
  "showUpdateAlert": false,
  "playStreamStartSound": false,
  "playStreamStopSound": false,
  "streamStartSoundFile": "stream-starting.mp3",
  "streamStopSoundFile": "stream-stopped.mp3"
}
`
	writeStageFile(t, filepath.Join(dataDir, "config.json"), cfg)
	writeStageFile(t, filepath.Join(dataDir, "dev_dir"), dist)
	writeStageFile(t, filepath.Join(dataDir, "test_no_audio"), "1")
	t.Cleanup(func() {
		artifacts := strings.TrimSpace(os.Getenv("RELAI_TEST_ARTIFACTS_DIR"))
		if artifacts == "" {
			return
		}
		dst := filepath.Join(artifacts, "logs", strings.ReplaceAll(t.Name(), "/", "_"))
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return
		}
		for _, name := range []string{"plugin.log", "qt.log", "update.log"} {
			data, err := os.ReadFile(filepath.Join(dataDir, name))
			if err == nil {
				_ = os.WriteFile(filepath.Join(dst, name), data, 0o600)
			}
		}
		ts3Logs := filepath.Join(work, "appdata", "TS3Client", "logs")
		entries, _ := os.ReadDir(ts3Logs)
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".log") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(ts3Logs, entry.Name()))
			if err == nil {
				_ = os.WriteFile(filepath.Join(dst, "ts3-"+entry.Name()), data, 0o600)
			}
		}
		crashDir := filepath.Join(work, "appdata", "TS3Client", "crashdumps")
		crashEntries, _ := os.ReadDir(crashDir)
		for _, entry := range crashEntries {
			if entry.IsDir() {
				continue
			}
			data, err := os.ReadFile(filepath.Join(crashDir, entry.Name()))
			if err == nil {
				_ = os.WriteFile(filepath.Join(dst, "crash-"+entry.Name()), data, 0o600)
			}
		}
	})
	return work, dataDir
}

func stageTS3Workspace(t *testing.T, repoRoot, profile string) (work, dataDir string) {
	t.Helper()
	work, dataDir = stageTS3Base(t, repoRoot, profile)
	writeStageFile(t, filepath.Join(dataDir, "test_auto_share"), "screen")
	writeStageFile(t, filepath.Join(dataDir, "test_exit_ms"), "120000")
	return work, dataDir
}

func ts3ServerURI(t *testing.T, server, nickname string) string {
	t.Helper()
	if uri := strings.TrimSpace(os.Getenv("RELAI_TEST_TS3_URI")); uri != "" {
		return uri
	}
	host, port := server, "9987"
	if h, p, err := net.SplitHostPort(server); err == nil {
		host, port = h, p
	}
	return fmt.Sprintf("ts3server://%s?port=%s&nickname=%s", host, port, nickname)
}

type ts3Proc struct {
	pid    int
	handle windows.Handle
}

func (p *ts3Proc) Pid() int {
	return p.pid
}

func (p *ts3Proc) ExitCode() (uint32, error) {
	var code uint32
	err := windows.GetExitCodeProcess(p.handle, &code)
	return code, err
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	var code uint32
	if err := windows.GetExitCodeProcess(handle, &code); err != nil {
		return false
	}
	const stillActive = 259
	return code == stillActive
}

func waitProcessExit(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return !processAlive(pid)
}

func psQuote(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func psArg(s string) string {
	if strings.ContainsAny(s, " \t\"") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}

func launchTS3(t *testing.T, exe, work, uri string) *ts3Proc {
	t.Helper()
	profileDir := filepath.Join(work, "appdata", "TS3Client")
	relProfile, err := filepath.Rel(filepath.Dir(exe), profileDir)
	if err != nil || filepath.IsAbs(relProfile) {
		t.Fatalf("profil TS3 non relatif au dossier client: %v (%s)", err, profileDir)
	}
	args := []string{"-nosingleinstance", "-localconfig", "-configname=" + relProfile, uri}
	quoted := make([]string, 0, len(args))
	for _, a := range args {
		quoted = append(quoted, psArg(a))
	}
	// Start-Process passe par ShellExecute : indispensable pour le manifeste
	// uiAccess du client officiel et pour isoler le profil sans elevation.
	script := fmt.Sprintf(
		"$p = Start-Process -FilePath '%s' -ArgumentList '%s' -WorkingDirectory '%s' -PassThru; Write-Output $p.Id",
		psQuote(exe), psQuote(strings.Join(quoted, " ")), psQuote(filepath.Dir(exe)))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-Command", script).CombinedOutput()
	if err != nil {
		t.Fatalf("demarrage TS3: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	pid := 0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if n, err := strconv.Atoi(line); err == nil && n > 0 {
			pid = n
		}
	}
	if pid == 0 {
		t.Fatalf("PID TS3 introuvable dans la sortie: %q", strings.TrimSpace(string(out)))
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		t.Fatalf("ouverture processus TS3 %d: %v", pid, err)
	}
	proc := &ts3Proc{pid: pid, handle: handle}
	t.Cleanup(func() {
		if processAlive(proc.pid) {
			dataDir := filepath.Join(work, "appdata", "relai")
			_ = os.WriteFile(filepath.Join(dataDir, "test_quit"), []byte("1"), 0o600)
			if !waitProcessExit(proc.pid, 4*time.Second) {
				_ = os.WriteFile(filepath.Join(dataDir, "test_force_exit"), []byte("1"), 0o600)
				if !waitProcessExit(proc.pid, 5*time.Second) {
					_ = exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(proc.pid)).Run()
				}
			}
		}
		_ = windows.CloseHandle(proc.handle)
	})
	return proc
}

func waitForCondition(t *testing.T, timeout time.Duration, desc string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("delai depasse: %s", desc)
}

var outFramesRe = regexp.MustCompile(`out=(\d+)`)

func pluginLogFrames(log string) int {
	max := 0
	for _, m := range outFramesRe.FindAllStringSubmatch(log, -1) {
		n, _ := strconv.Atoi(m[1])
		if n > max {
			max = n
		}
	}
	return max
}

func readFileString(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

func tailString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[len(s)-max:]
}

type ts3Viewer struct {
	pc           *webrtc.PeerConnection
	frames       chan []byte
	audio        chan []byte
	packets      atomic.Int64
	audioPackets atomic.Int64
	errCh        chan error
}

func (v *ts3Viewer) readAudio(track *webrtc.TrackRemote) {
	for {
		pkt, _, err := track.ReadRTP()
		if err != nil {
			return
		}
		if len(pkt.Payload) == 0 {
			continue
		}
		v.audioPackets.Add(1)
		cp := append([]byte(nil), pkt.Payload...)
		select {
		case v.audio <- cp:
		default:
		}
	}
}

func (v *ts3Viewer) readVideo(track *webrtc.TrackRemote) {
	dep := &codecs.VP8Packet{}
	var current []byte
	started := false
	for {
		pkt, _, err := track.ReadRTP()
		if err != nil {
			return
		}
		v.packets.Add(1)
		payload, err := dep.Unmarshal(pkt.Payload)
		if err != nil {
			continue
		}
		if dep.S != 0 {
			current = current[:0]
			started = true
		} else if !started {
			continue
		}
		current = append(current, payload...)
		if pkt.Marker {
			// Un spectateur qui rejoint un flux en cours recoit d'abord des
			// images inter (non decodables seules) : attendre la premiere
			// image cle VP8 (bit frame_type a 0).
			if started && len(current) > 1 && current[0]&0x01 == 0 {
				frame := append([]byte(nil), current...)
				select {
				case v.frames <- frame:
				default:
				}
			}
			current = current[:0]
			started = false
		}
	}
}

func attachTS3Viewer(t *testing.T, ctx context.Context, view *stream.View) *ts3Viewer {
	t.Helper()
	se := webrtc.SettingEngine{}
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))
	pc, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatalf("PeerConnection spectateur: %v", err)
	}
	v := &ts3Viewer{pc: pc, frames: make(chan []byte, 4), audio: make(chan []byte, 2048), errCh: make(chan error, 4)}
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if track.Kind() != webrtc.RTPCodecTypeVideo {
			if strings.EqualFold(track.Codec().MimeType, webrtc.MimeTypeOpus) {
				go v.readAudio(track)
				return
			}
			go func() {
				buf := make([]byte, 1500)
				for {
					if _, _, err := track.Read(buf); err != nil {
						return
					}
				}
			}()
			return
		}
		if !strings.EqualFold(track.Codec().MimeType, "video/VP8") {
			select {
			case v.errCh <- fmt.Errorf("codec video inattendu: %s", track.Codec().MimeType):
			default:
			}
			return
		}
		go v.readVideo(track)
	})
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		init := c.ToJSON()
		go view.SendCandidate(ctx, stream.IceCandidate{
			Candidate: init.Candidate, SDPMid: init.SDPMid, SDPMLineIndex: init.SDPMLineIndex,
		}, stream.SignalOptions{})
	})
	view.OnCandidate(func(c stream.IceCandidate) {
		_ = pc.AddICECandidate(webrtc.ICECandidateInit{
			Candidate: c.Candidate, SDPMid: c.SDPMid, SDPMLineIndex: c.SDPMLineIndex,
		})
	})
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: view.Offer()}); err != nil {
		t.Fatalf("offre TS3 refusee: %v", err)
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		t.Fatalf("answer Pion: %v", err)
	}
	gather := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		t.Fatalf("description locale Pion: %v", err)
	}
	select {
	case <-gather:
	case <-time.After(3 * time.Second):
		t.Fatal("collecte ICE spectateur trop lente")
	}
	if err := view.Answer(ctx, pc.LocalDescription().SDP, stream.SignalOptions{}); err != nil {
		t.Fatalf("envoi answer TS3: %v", err)
	}
	return v
}

func buildSingleFrameIVF(frame []byte) []byte {
	var buf bytes.Buffer
	head := make([]byte, 32)
	copy(head[0:4], "DKIF")
	binary.LittleEndian.PutUint16(head[4:6], 0)
	binary.LittleEndian.PutUint16(head[6:8], 32)
	copy(head[8:12], "VP80")
	binary.LittleEndian.PutUint16(head[12:14], 1280)
	binary.LittleEndian.PutUint16(head[14:16], 720)
	binary.LittleEndian.PutUint32(head[16:20], 30)
	binary.LittleEndian.PutUint32(head[20:24], 1)
	binary.LittleEndian.PutUint32(head[24:28], 1)
	buf.Write(head)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], uint32(len(frame)))
	binary.LittleEndian.PutUint64(hdr[4:12], 0)
	buf.Write(hdr[:])
	buf.Write(frame)
	return buf.Bytes()
}

func decodeVP8IVF(t *testing.T, ffmpegPath string, frame []byte) (int, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpegPath, "-hide_banner", "-loglevel", "error",
		"-f", "ivf", "-i", "pipe:0", "-frames:v", "1", "-f", "image2pipe", "-c:v", "bmp", "-pix_fmt", "bgra", "pipe:1")
	cmd.Stdin = bytes.NewReader(buildSingleFrameIVF(frame))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("decodage trame VP8 TS3: %v (stderr=%s)", err, stderr.String())
	}
	if len(out) < 54 || out[0] != 'B' || out[1] != 'M' {
		t.Fatalf("BMP decode invalide: %d octets (stderr=%s)", len(out), stderr.String())
	}
	w := int(int32(binary.LittleEndian.Uint32(out[18:22])))
	h := int(int32(binary.LittleEndian.Uint32(out[22:26])))
	if w <= 0 || h <= 0 {
		t.Fatalf("dimensions BMP invalides: %dx%d", w, h)
	}
	return w, h
}

func verifyNoChildProcess(t *testing.T, parentPID int, image string) {
	t.Helper()
	script := fmt.Sprintf(`$p = Get-CimInstance Win32_Process -Filter "Name='%s'" | Where-Object { $_.ParentProcessId -eq %d }; if ($p) { @($p).Count } else { 0 }`, image, parentPID)
	deadline := time.Now().Add(5 * time.Second)
	for {
		out, err := exec.Command("powershell.exe", "-NoProfile", "-Command", script).Output()
		if err != nil {
			t.Fatalf("verification processus enfants: %v", err)
		}
		count, _ := strconv.Atoi(strings.TrimSpace(string(out)))
		if count == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d processus %s encore vivants apres arret TS3", count, image)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func TestRealTS3PublishWatchFlow(t *testing.T) {
	ts3Exe := requiredEnv(t, "RELAI_TEST_TS3_EXE")
	profile := requiredEnv(t, "RELAI_TEST_TS3_PROFILE")
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	if !fileExists(ts3Exe) {
		t.Fatalf("RELAI_TEST_TS3_EXE introuvable: %s", ts3Exe)
	}
	if st, err := os.Stat(profile); err != nil || !st.IsDir() {
		t.Fatalf("RELAI_TEST_TS3_PROFILE invalide: %s", profile)
	}
	repoRoot := integrationRepoRoot(t)
	ffmpeg := filepath.Join(repoRoot, "dist", "relai", "relai", "ffmpeg.exe")
	if !fileExists(ffmpeg) {
		t.Fatalf("ffmpeg.exe absent de dist\\relai (lancer scripts\\relai.bat build)")
	}
	work, dataDir := stageTS3Workspace(t, repoRoot, profile)
	cmd := launchTS3(t, ts3Exe, work, ts3ServerURI(t, server, "relai-e2e-publish"))
	logPath := filepath.Join(dataDir, "plugin.log")
	waitForCondition(t, 60*time.Second, "publication automatique du plugin TS3", func() bool {
		log := readFileString(logPath)
		return strings.Contains(log, "pub=true") && pluginLogFrames(log) >= 3
	})
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cl, viewSt := ts3VersionClient(t, server, "relai-e2e-viewer")
	defer func() {
		_ = viewSt.Close(context.Background())
		_ = cl.Disconnect(context.Background())
	}()
	var info stream.Info
	waitForCondition(t, 25*time.Second, "flux TS3 visible par le spectateur Go", func() bool {
		list := viewSt.List()
		if len(list) == 0 {
			return false
		}
		info = list[0]
		return true
	})
	view, err := viewSt.Watch(ctx, info.ID, stream.WatchOptions{Message: "relai-e2e"})
	if err != nil {
		t.Fatalf("Watch flux TS3: %v\nplugin.log:\n%s", err, tailString(readFileString(logPath), 4000))
	}
	defer func() { _ = view.Leave(context.Background()) }()
	viewer := attachTS3Viewer(t, ctx, view)
	var frame []byte
	select {
	case frame = <-viewer.frames:
	case err := <-viewer.errCh:
		t.Fatalf("track video TS3: %v", err)
	case <-ctx.Done():
		t.Fatalf("aucune trame VP8 recue du plugin TS3 (paquets=%d)\nplugin.log:\n%s",
			viewer.packets.Load(), tailString(readFileString(logPath), 4000))
	}
	if len(frame) == 0 {
		t.Fatal("trame VP8 vide")
	}
	w, h := decodeVP8IVF(t, ffmpeg, frame)
	if viewer.packets.Load() < 10 {
		t.Fatalf("trop peu de paquets RTP recus: %d", viewer.packets.Load())
	}
	if frames := pluginLogFrames(readFileString(logPath)); frames == 0 {
		t.Fatal("le plugin TS3 n'a journalise aucune trame envoyee")
	}
	closeTS3Gracefully(t, cmd, dataDir)
	log := readFileString(logPath)
	if !strings.Contains(log, "ts3 connected") {
		t.Fatalf("connexion TS6 non journalisee par le plugin:\n%s", tailString(log, 3000))
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatal("timeout global du flux TS3")
	}
	t.Logf("TS3 reel valide: flux %q, %d paquets VP8, premiere image decodee %dx%d, arret propre sans ffmpeg orphelin",
		info.Name, viewer.packets.Load(), w, h)
}
