package media

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"relai/helper/internal/streamspec"
)

// startSystemAudioPCM lance relai-audio.exe et renvoie le flux PCM s16le 48k stereo.
// excludeTeamSpeak=true exclut l'arbre du client TS3 ; false capture tout le
// systeme (on exclut un pid systeme sans audio).
func startSystemAudioPCM(ctx context.Context, excludeTeamSpeak bool) (*childProc, error) {
	var args []string
	if excludeTeamSpeak {
		args = []string{
			"--exclude-process", "ts3client_win64.exe",
			"--exclude-process", "ts3client_win32.exe",
			"--fallback-pid", strconv.Itoa(os.Getpid()),
			"--exit-on-stdin-eof",
		}
	} else {
		args = []string{"--exclude-pid", "4", "--exit-on-stdin-eof"}
	}
	return startRelaiAudioPCM(ctx, args)
}

func startSelectedAudioPCM(ctx context.Context, pid uint32, name string) (*childProc, error) {
	var args []string
	switch {
	case pid != 0:
		args = []string{"--include-pid", strconv.FormatUint(uint64(pid), 10), "--exit-on-stdin-eof"}
	case name != "":
		args = []string{"--include-process", name + ".exe", "--exit-on-stdin-eof"}
	default:
		return nil, errors.New("application audio sans pid ni nom")
	}
	return startRelaiAudioPCM(ctx, args)
}

var audioReadyTimeout = 6 * time.Second

func startRelaiAudioPCM(ctx context.Context, args []string) (*childProc, error) {
	exe := findTool("relai-audio.exe")
	if exe == "" {
		return nil, errors.New("relai-audio.exe introuvable")
	}
	cmd := exec.CommandContext(ctx, exe, args...) //nolint:gosec // outil local relai-audio.exe resolu par l application, args controles
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	cp := &childProc{cmd: cmd, stdin: stdin, stdout: stdout}
	ready := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(stderr)
		signaled := false
		for sc.Scan() {
			line := sc.Text()
			cp.mu.Lock()
			cp.errBuf.WriteString(line + "\n")
			cp.mu.Unlock()
			if strings.Contains(line, "RELAI_AUDIO_READY") && !signaled {
				signaled = true
				ready <- nil
			}
		}
		if !signaled {
			ready <- fmt.Errorf("relai-audio: %s", lastLine(cp.stderrString()))
		}
	}()
	select {
	case err := <-ready:
		if err != nil {
			cp.stop()
			return nil, err
		}
		return cp, nil
	case <-time.After(audioReadyTimeout):
		cp.stop()
		return nil, errors.New("relai-audio: delai de demarrage depasse")
	case <-ctx.Done():
		cp.stop()
		return nil, ctx.Err()
	}
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) == 0 {
		return "erreur inconnue"
	}
	return strings.TrimSpace(lines[len(lines)-1])
}

// startOpusEncode lance ffmpeg : PCM s16le sur stdin -> Ogg Opus sur stdout.
func startOpusEncode(ctx context.Context, ffmpeg string, bitrateKbps int) (*childProc, error) {
	bitrateKbps = streamspec.NormalizeAudioBitrate(bitrateKbps)
	args := []string{
		"-hide_banner", "-loglevel", "error",
		"-f", "s16le", "-ar", "48000", "-ac", "2", "-i", "pipe:0",
		"-c:a", "libopus", "-b:a", strconv.Itoa(bitrateKbps) + "k", "-application", "lowdelay", "-frame_duration", "20",
		"-f", "ogg", "pipe:1",
	}
	return startChild(ctx, ffmpeg, args)
}

// startOpusDecode lance ffmpeg : Ogg Opus sur stdin -> PCM s16le sur stdout.
func startOpusDecode(ctx context.Context, ffmpeg string) (*childProc, error) {
	args := make([]string, 0, 24)
	args = append(args, "-hide_banner", "-loglevel", "error")
	args = append(args, ffmpegDecodeHardening()...)
	args = append(args,
		"-probesize", "32", "-analyzeduration", "0",
		"-f", "ogg", "-i", "pipe:0",
		"-f", "s16le", "-ar", "48000", "-ac", "2", "pipe:1",
	)
	return startChild(ctx, ffmpeg, args)
}

// pumpAudioEncode copie le PCM relai-audio vers ffmpeg et emet les paquets Opus.
func pumpAudioEncodeReader(src io.Reader, ff *childProc, emit func(packet []byte) error) error {
	go func() {
		_, _ = io.Copy(ff.stdin, src)
		_ = ff.stdin.Close()
	}()
	or := newOggReader(ff.stdout, 2) // saute OpusHead + OpusTags
	for {
		pkt, err := or.nextPacket()
		if err != nil {
			return err
		}
		if err := emit(pkt); err != nil {
			return err
		}
	}
}

// audioPlayback decode des paquets Opus vers la sortie audio Windows.
type audioPlayback struct {
	mu      sync.Mutex
	started bool
	failed  bool
	closed  bool
	ogg     *oggWriter
	ff      *childProc
	player  *Player
	granule uint64
	volume  *atomic.Int32
}

var openAudioPlayer = OpenPlayer

func newAudioPlayback(volume *atomic.Int32) *audioPlayback {
	return &audioPlayback{volume: volume}
}

func (a *audioPlayback) writePacket(ctx context.Context, ffmpeg string, packet []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.failed {
		return
	}
	if !a.started {
		ff, err := startOpusDecode(ctx, ffmpeg)
		if err != nil {
			a.failed = true
			return
		}
		pl, err := openAudioPlayer()
		if err != nil {
			a.failed = true
			ff.stop()
			return
		}
		o := newOggWriter(ff.stdin)
		if err := o.writeOpusHeader(); err != nil {
			a.failed = true
			ff.stop()
			pl.Close()
			return
		}
		a.ff = ff
		a.player = pl
		a.ogg = o
		a.started = true
		go func(ff *childProc, pl *Player, volume *atomic.Int32) {
			buf := make([]byte, 3840)
			for {
				n, err := ff.stdout.Read(buf)
				if n > 0 {
					if volume != nil {
						applyGain(buf[:n], int(volume.Load()))
					}
					pl.Write(buf[:n])
				}
				if err != nil {
					return
				}
			}
		}(ff, pl, a.volume)
	}
	if a.ogg == nil {
		return
	}
	a.granule += 960
	_ = a.ogg.writePage(0, a.granule, packet)
}

func (a *audioPlayback) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	if a.ff != nil {
		a.ff.stop()
		a.ff = nil
	}
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
	a.ogg = nil
}
