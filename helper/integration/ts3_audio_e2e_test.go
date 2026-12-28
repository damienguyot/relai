//go:build ts3e2e

package integration

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"
)

const ts3AudioToneAmplitude = 12000

func requireTS3AudioExe(t *testing.T, repoRoot string) string {
	t.Helper()
	exe := filepath.Join(repoRoot, "dist", "relai", "relai", "relai-audio.exe")
	if !fileExists(exe) {
		t.Fatal("relai-audio.exe absent de dist\\relai (lancer scripts\\relai.bat build)")
	}
	return exe
}

func startGuardedTone(t *testing.T, exe string, freq float64) *audioGuard {
	t.Helper()
	guard := startAudioGuard(t, exe, "RELAI_AUDIO_SELFTEST_TONE_READY",
		"--self-test-tone", "--duration-ms", "30000",
		"--frequency", strconv.Itoa(int(freq)), "--amplitude", strconv.Itoa(ts3AudioToneAmplitude),
		"--exit-on-stdin-eof")
	t.Cleanup(func() { _ = guard.stop() })
	return guard
}

func checkToneQuality(t *testing.T, label string, pcm []byte, freq, skipSeconds, windowSeconds, offFreq float64) toneStats {
	t.Helper()
	stats := analyzeTone(pcm, freq, skipSeconds, windowSeconds)
	off := analyzeTone(pcm, offFreq, skipSeconds, windowSeconds)
	t.Logf("%s: rms=%.1f amplitude=%.1f purity=%.3f hors_frequence(%.0fHz)=%.1f",
		label, stats.RMS, stats.Amplitude, stats.Purity, offFreq, off.Amplitude)
	if stats.RMS < 500 || stats.Amplitude < 800 || stats.Purity < 0.6 {
		t.Fatalf("%s: ton %.0f Hz non retrouve (rms=%.1f amplitude=%.1f purity=%.3f)",
			label, freq, stats.RMS, stats.Amplitude, stats.Purity)
	}
	if off.Amplitude > stats.Amplitude*0.25 {
		t.Fatalf("%s: composante parasite a %.0f Hz trop forte (%.1f vs ton %.1f)",
			label, offFreq, off.Amplitude, stats.Amplitude)
	}
	return stats
}

func TestRealTS3AudioPublishFlow(t *testing.T) {
	ts3Exe := requiredEnv(t, "RELAI_TEST_TS3_EXE")
	profile := requiredEnv(t, "RELAI_TEST_TS3_PROFILE")
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	repoRoot := integrationRepoRoot(t)
	ffmpeg := filepath.Join(repoRoot, "dist", "relai", "relai", "ffmpeg.exe")
	if !fileExists(ffmpeg) {
		t.Fatal("ffmpeg.exe absent de dist\\relai (lancer scripts\\relai.bat build)")
	}
	audioExe := requireTS3AudioExe(t, repoRoot)
	const toneFreq = 440.0
	tone := startGuardedTone(t, audioExe, toneFreq)

	work, dataDir := stageTS3Base(t, repoRoot, profile)
	writeStageFile(t, filepath.Join(dataDir, "test_auto_share"), "screen")
	writeStageFile(t, filepath.Join(dataDir, "test_share_audio"), "1")
	writeStageFile(t, filepath.Join(dataDir, "test_exit_ms"), "180000")
	cmd := launchTS3(t, ts3Exe, work, ts3ServerURI(t, server, "relai-e2e-audio-pub"))
	logPath := filepath.Join(dataDir, "plugin.log")
	waitPluginReady(t, logPath)
	waitForCondition(t, 60*time.Second, "publication TS3 avec piste audio active", func() bool {
		log := readFileString(logPath)
		return strings.Contains(log, "pub=true") && strings.Contains(log, "En direct (avec son)") &&
			pluginLogFrames(log) >= 3 && !strings.Contains(log, "partage sans audio")
	})

	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	cl, st := ts6Client(t, server, "relai-e2e-audio-viewer")
	t.Cleanup(func() {
		_ = st.Close(context.Background())
		_ = cl.Disconnect(context.Background())
	})
	var info stream.Info
	waitForCondition(t, 25*time.Second, "flux audio TS3 visible par le client TS6", func() bool {
		for _, item := range st.List() {
			if item.Audio {
				info = item
				return true
			}
		}
		return false
	})
	t.Logf("flux audio TS3: %q", info.Name)
	view, err := st.Watch(ctx, info.ID, stream.WatchOptions{Message: "relai-e2e-audio"})
	if err != nil {
		t.Fatalf("Watch flux audio TS3: %v", err)
	}
	t.Cleanup(func() { _ = view.Leave(context.Background()) })
	viewer := attachTS3Viewer(t, ctx, view)
	waitForCondition(t, 20*time.Second, "paquets Opus recus du flux TS3", func() bool {
		return viewer.audioPackets.Load() >= 10
	})
	var packets [][]byte
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		select {
		case pkt := <-viewer.audio:
			packets = append(packets, pkt)
		case <-time.After(100 * time.Millisecond):
		}
	}
	if err := tone.stop(); err != nil {
		t.Fatalf("arret du ton garde: %v", err)
	}
	if len(packets) < 20 {
		t.Fatalf("paquets Opus collectes insuffisants: %d", len(packets))
	}
	oggData, err := encodeTestOpusOgg(packets)
	if err != nil {
		t.Fatalf("encapsulation Ogg des paquets recus: %v", err)
	}
	tmp := t.TempDir()
	oggPath := filepath.Join(tmp, "received.ogg")
	if err := os.WriteFile(oggPath, oggData, 0o600); err != nil {
		t.Fatal(err)
	}
	pcm := decodeOpusPacketsToPCM(t, ffmpeg, oggPath)
	if err := writeTestWAV(filepath.Join(tmp, "received.wav"), pcm); err != nil {
		t.Fatal(err)
	}
	checkToneQuality(t, "audio publie par TS3", pcm, toneFreq, 0.2, 0.5, 1000)
	if err := view.Leave(context.Background()); err != nil {
		t.Logf("leave: %v", err)
	}
	closeTS3Gracefully(t, cmd, dataDir)
	verifyNoChildProcess(t, cmd.Pid(), "relai-audio.exe")
	t.Logf("audio reel TS3 -> TS6 valide (%d paquets Opus)", len(packets))
}

func TestRealTS3AudioViewerPlayback(t *testing.T) {
	ts3Exe := requiredEnv(t, "RELAI_TEST_TS3_EXE")
	profile := requiredEnv(t, "RELAI_TEST_TS3_PROFILE")
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	repoRoot := integrationRepoRoot(t)
	ffmpeg := filepath.Join(repoRoot, "dist", "relai", "relai", "ffmpeg.exe")
	if !fileExists(ffmpeg) {
		t.Fatal("ffmpeg.exe absent de dist\\relai (lancer scripts\\relai.bat build)")
	}
	audioExe := requireTS3AudioExe(t, repoRoot)
	const streamName = "Audio TS6 vers TS3"
	const toneFreq = 660.0
	muteGuard := startAudioGuard(t, audioExe, "RELAI_AUDIO_SELFTEST_MUTE_READY",
		"--self-test-mute", "--duration-ms", "30000", "--exit-on-stdin-eof")
	t.Cleanup(func() { _ = muteGuard.stop() })

	work, dataDir := stageTS3ViewerWorkspace(t, repoRoot, profile, streamName)
	_ = os.Remove(filepath.Join(dataDir, "test_no_audio"))
	writeStageFile(t, filepath.Join(dataDir, "test_audio_playback"), "1")
	cmd := launchTS3(t, ts3Exe, work, ts3ServerURI(t, server, "relai-e2e-audio-view"))
	logPath := filepath.Join(dataDir, "plugin.log")
	waitPluginReady(t, logPath)
	client := newE2eQtClient(dataDir)
	client.call(t, "ping", "", nil)
	client.call(t, "show_tab", "stream", nil)

	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	cl, st := ts6Client(t, server, "relai-e2e-audio-pub")
	t.Cleanup(func() {
		_ = st.Close(context.Background())
		_ = cl.Disconnect(context.Background())
	})
	frames := generateVP8IVFFrames(t, ffmpeg)
	audioPackets := generateOpusTonePackets(t, ffmpeg, toneFreq, ts3AudioToneAmplitude, 3500*time.Millisecond)
	pub := startTS6PionPublisherWithAudio(t, ctx, st, streamName, frames, audioPackets)
	waitForCondition(t, 15*time.Second, "flux audio TS6 accepte par TS3", func() bool {
		return pub.accepted.Load() >= 1 && pub.connected.Load() >= 1
	})
	waitTS3ViewerActive(t, client, logPath, streamName)
	time.Sleep(500 * time.Millisecond)

	recCtx, recCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer recCancel()
	rec := exec.CommandContext(recCtx, audioExe, "--include-pid", strconv.Itoa(cmd.Pid()), "--duration-ms", "3500")
	var stdout, stderr bytes.Buffer
	rec.Stdout = &stdout
	rec.Stderr = &stderr
	if err := rec.Run(); err != nil {
		t.Fatalf("enregistrement sortie TS3: %v (stderr=%s)", err, stderr.String())
	}
	pcm := stdout.Bytes()
	if len(pcm) < 48000*4 {
		t.Fatalf("enregistrement sortie TS3 trop court: %d octets (stderr=%s)", len(pcm), stderr.String())
	}
	tmp := t.TempDir()
	if err := writeTestWAV(filepath.Join(tmp, "playback.wav"), pcm); err != nil {
		t.Fatal(err)
	}
	checkToneQuality(t, "sortie lecteur TS3", pcm, toneFreq, 0.5, 1.0, 1500)
	if errs := pub.errorsString(); errs != "" {
		t.Fatalf("erreurs publieur TS6: %s", errs)
	}
	closeTS3Gracefully(t, cmd, dataDir)
	if err := muteGuard.stop(); err != nil {
		t.Fatalf("arret garde mute: %v", err)
	}
	t.Logf("audio reel TS6 -> TS3 valide: sortie enregistree et comparee au ton %.0f Hz", toneFreq)
}
