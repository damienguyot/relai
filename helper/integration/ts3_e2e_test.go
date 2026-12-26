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

func stageTS3Workspace(t *testing.T, repoRoot, profile string) (work, dataDir string) {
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
	cfg := `{
  "shareAudio": false,
  "excludeTeamSpeak": true,
  "volume": 100,
  "language": "en",
  "playStreamStartSound": false,
  "playStreamStopSound": false,
  "streamStartSoundFile": "stream-starting.mp3",
  "streamStopSoundFile": "stream-stopped.mp3"
}
`
	writeStageFile(t, filepath.Join(dataDir, "config.json"), cfg)
	writeStageFile(t, filepath.Join(dataDir, "dev_dir"), dist)
	writeStageFile(t, filepath.Join(dataDir, "test_auto_share"), "screen")
	writeStageFile(t, filepath.Join(dataDir, "test_exit_ms"), "120000")
	return work, dataDir
}

func writeStageFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("ecriture %s: %v", path, err)
	}
}

func ts3ServerURI(t *testing.T, server string) string {
	t.Helper()
	if uri := strings.TrimSpace(os.Getenv("RELAI_TEST_TS3_URI")); uri != "" {
		return uri
	}
	host, port := server, "9987"
	if h, p, err := net.SplitHostPort(server); err == nil {
		host, port = h, p
	}
	return fmt.Sprintf("ts3server://%s?port=%s&nickname=relai-e2e", host, port)
}

func launchTS3(t *testing.T, exe, work, uri string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(exe, uri)
	cmd.Dir = filepath.Dir(exe)
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		upper := strings.ToUpper(entry)
		if strings.HasPrefix(upper, "APPDATA=") || strings.HasPrefix(upper, "RELAI_TEST_NO_AUDIO=") {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "APPDATA="+filepath.Join(work, "appdata"), "RELAI_TEST_NO_AUDIO=1")
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		t.Fatalf("demarrage TS3: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
		}
		_ = cmd.Wait()
	})
	return cmd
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
	pc      *webrtc.PeerConnection
	frames  chan []byte
	packets atomic.Int64
	errCh   chan error
}

func (v *ts3Viewer) readVideo(track *webrtc.TrackRemote) {
	dep := &codecs.VP8Packet{}
	var current []byte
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
		}
		current = append(current, payload...)
		if pkt.Marker {
			frame := append([]byte(nil), current...)
			select {
			case v.frames <- frame:
			default:
			}
			current = current[:0]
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
	v := &ts3Viewer{pc: pc, frames: make(chan []byte, 4), errCh: make(chan error, 4)}
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if track.Kind() != webrtc.RTPCodecTypeVideo {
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
	cmd := launchTS3(t, ts3Exe, work, ts3ServerURI(t, server))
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
	ts3PID := cmd.Process.Pid
	_ = exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(ts3PID)).Run()
	_ = cmd.Wait()
	verifyNoChildProcess(t, ts3PID, "ffmpeg.exe")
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
