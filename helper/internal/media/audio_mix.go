package media

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type AudioAppInfo struct {
	PID  uint32 `json:"pid"`
	Name string `json:"name"`
}

const audioAppLinePrefix = "RELAI_AUDIO_APP "

// ListAudioApps interroge relai-audio --list-apps (sessions audio actives).
func ListAudioApps(ctx context.Context) []AudioAppInfo {
	exe := findTool("relai-audio.exe")
	if exe == "" {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, exe, "--list-apps") //nolint:gosec // outil local relai-audio.exe resolu par l application, args fixes
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseAudioApps(out)
}

func parseAudioApps(out []byte) []AudioAppInfo {
	var apps []AudioAppInfo
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, audioAppLinePrefix) {
			continue
		}
		var pid uint32
		var hexName string
		for _, f := range strings.Fields(line)[1:] {
			k, v, ok := strings.Cut(f, "=")
			if !ok {
				continue
			}
			switch k {
			case "pid":
				n, _ := strconv.ParseUint(v, 10, 32)
				pid = uint32(n)
			case "name":
				hexName = v
			}
		}
		raw, err := hex.DecodeString(hexName)
		if err != nil || len(raw) == 0 {
			continue
		}
		name := string(raw)
		lower := strings.ToLower(name)
		if lower == "ts3client_win64" || lower == "ts3client_win32" || lower == "relai-audio" || lower == "ts3-screenshare-audio" || lower == "ts6helper" || lower == "relai_go" || lower == "ts3-screenshare_go" {
			continue
		}
		if seen[lower] || len(apps) >= 8 {
			continue
		}
		seen[lower] = true
		apps = append(apps, AudioAppInfo{PID: pid, Name: name})
	}
	return apps
}

type gainReader struct {
	r    io.Reader
	gain int
}

func scalePCM(r io.Reader, gain int) io.Reader {
	if gain >= 100 {
		return r
	}
	if gain < 0 {
		gain = 0
	}
	return &gainReader{r: r, gain: gain}
}

func (g *gainReader) Read(p []byte) (int, error) {
	n, err := g.r.Read(p)
	if n > 0 {
		applyGain(p[:n], g.gain)
	}
	return n, err
}

func applyGain(buf []byte, gain int) {
	if gain >= 100 {
		return
	}
	if gain < 0 {
		gain = 0
	}
	g64 := int64(gain)
	for i := 0; i+1 < len(buf); i += 2 {
		v := int64(int16(binary.LittleEndian.Uint16(buf[i:]))) //nolint:gosec // reinterpretation PCM 16 bits uint16 vers int16 voulue
		v = v * g64 / 100
		if v > 32767 {
			v = 32767
		} else if v < -32768 {
			v = -32768
		}
		binary.LittleEndian.PutUint16(buf[i:], uint16(int16(v))) //nolint:gosec // reinterpretation PCM 16 bits int16 vers uint16 voulue
	}
}

type pcmFrame struct {
	idx  int
	data []byte
}

// mixPCM melange plusieurs flux PCM s16le 48k stereo avec leurs gains (0..100).
func mixPCM(ctx context.Context, readers []io.Reader, gains []int, out io.Writer) error {
	if len(readers) == 0 {
		return errors.New("aucune source audio")
	}
	if len(gains) < len(readers) {
		return errors.New("gains audio manquants")
	}
	const frameBytes = 3840 // 20 ms
	ch := make(chan pcmFrame, len(readers)*8)
	for i := range readers {
		go func(idx int, r io.Reader) {
			buf := make([]byte, frameBytes)
			for {
				n, err := io.ReadFull(r, buf)
				if n > 0 {
					cp := append([]byte(nil), buf[:n]...)
					select {
					case ch <- pcmFrame{idx: idx, data: cp}:
					case <-ctx.Done():
						return
					}
				}
				if err != nil {
					return
				}
			}
		}(i, readers[i])
	}
	latest := make([][]byte, len(readers))
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	zero := make([]byte, frameBytes)
	mix := make([]int32, frameBytes/2)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case f := <-ch:
			latest[f.idx] = f.data
		case <-ticker.C:
			for i := range mix {
				mix[i] = 0
			}
			active := false
			for i, data := range latest {
				if len(data) < 2 {
					continue
				}
				active = true
				gain := gains[i]
				if gain > 100 {
					gain = 100
				}
				if gain < 0 {
					gain = 0
				}
				n := len(data) / 2
				if n > len(mix) {
					n = len(mix)
				}
				for j := range n {
					v := int32(int16(binary.LittleEndian.Uint16(data[j*2:]))) //nolint:gosec // reinterpretation PCM 16 bits uint16 vers int16 voulue
					mix[j] += v * int32(gain) / 100
				}
			}
			buf := make([]byte, frameBytes)
			if active {
				for j, v := range mix {
					if v > 32767 {
						v = 32767
					} else if v < -32768 {
						v = -32768
					}
					binary.LittleEndian.PutUint16(buf[j*2:], uint16(int16(v))) //nolint:gosec // reinterpretation PCM 16 bits int16 vers uint16 voulue
				}
				if _, err := out.Write(buf); err != nil {
					return err
				}
			} else if _, err := out.Write(zero); err != nil {
				return err
			}
		}
	}
}
