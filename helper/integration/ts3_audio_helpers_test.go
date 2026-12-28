//go:build ts3e2e

package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var testOggCRC [256]uint32

func init() {
	for i := range 256 {
		r := uint32(i) << 24
		for range 8 {
			if r&0x80000000 != 0 {
				r = (r << 1) ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		testOggCRC[i] = r
	}
}

func updateTestOggCRC(crc uint32, data []byte) uint32 {
	for _, b := range data {
		crc = (crc << 8) ^ testOggCRC[byte(crc>>24)^b]
	}
	return crc
}

type testOggWriter struct {
	w      io.Writer
	serial uint32
	seq    uint32
}

func (o *testOggWriter) writePage(headerType byte, granule uint64, packet []byte) error {
	if len(packet) == 0 {
		packet = []byte{0}
	}
	segs := make([]byte, 0, len(packet)/255+1)
	rem := len(packet)
	for rem >= 255 {
		segs = append(segs, 255)
		rem -= 255
	}
	segs = append(segs, byte(rem))
	page := make([]byte, 27+len(segs)+len(packet))
	copy(page[0:4], "OggS")
	page[5] = headerType
	binary.LittleEndian.PutUint64(page[6:14], granule)
	binary.LittleEndian.PutUint32(page[14:18], o.serial)
	binary.LittleEndian.PutUint32(page[18:22], o.seq)
	page[26] = byte(len(segs))
	copy(page[27:], segs)
	copy(page[27+len(segs):], packet)
	binary.LittleEndian.PutUint32(page[22:26], updateTestOggCRC(0, page))
	o.seq++
	_, err := o.w.Write(page)
	return err
}

func (o *testOggWriter) writeOpusHeader() error {
	head := make([]byte, 19)
	copy(head, "OpusHead")
	head[8] = 1
	head[9] = 2
	binary.LittleEndian.PutUint16(head[10:12], 3840)
	binary.LittleEndian.PutUint32(head[12:16], 48000)
	if err := o.writePage(0x02, 0, head); err != nil {
		return err
	}
	vendor := []byte("relai")
	tags := make([]byte, 0, 32)
	tags = append(tags, "OpusTags"...)
	var l [4]byte
	binary.LittleEndian.PutUint32(l[:], uint32(len(vendor)))
	tags = append(tags, l[:]...)
	tags = append(tags, vendor...)
	binary.LittleEndian.PutUint32(l[:], 0)
	tags = append(tags, l[:]...)
	return o.writePage(0, 0, tags)
}

func encodeTestOpusOgg(packets [][]byte) ([]byte, error) {
	var buf bytes.Buffer
	o := &testOggWriter{w: &buf, serial: 0x54533653}
	if err := o.writeOpusHeader(); err != nil {
		return nil, err
	}
	var granule uint64
	for _, pkt := range packets {
		granule += 960
		if err := o.writePage(0, granule, pkt); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

func parseOggOpusPackets(data []byte) ([][]byte, error) {
	var packets [][]byte
	var partial []byte
	pos := 0
	for pos < len(data) {
		if pos+27 > len(data) || string(data[pos:pos+4]) != "OggS" {
			return nil, errors.New("page Ogg invalide")
		}
		hdrType := data[pos+5]
		segCount := int(data[pos+26])
		bodyStart := pos + 27 + segCount
		if bodyStart > len(data) {
			return nil, errors.New("table de segments Ogg tronquee")
		}
		if hdrType&0x01 == 0 {
			partial = nil
		}
		segs := data[pos+27 : bodyStart]
		bodyPos := bodyStart
		for _, seg := range segs {
			n := int(seg)
			if bodyPos+n > len(data) {
				return nil, errors.New("corps Ogg tronque")
			}
			partial = append(partial, data[bodyPos:bodyPos+n]...)
			bodyPos += n
			if n < 255 {
				packets = append(packets, append([]byte(nil), partial...))
				partial = partial[:0]
			}
		}
		pos = bodyPos
	}
	if len(partial) > 0 {
		return nil, errors.New("paquet Ogg incomplet")
	}
	if len(packets) < 2 || len(packets[0]) < 8 || len(packets[1]) < 8 ||
		string(packets[0][:8]) != "OpusHead" || string(packets[1][:8]) != "OpusTags" {
		return nil, errors.New("en-tetes Opus absents")
	}
	return packets[2:], nil
}

func synthesizeSinePCM(freq float64, amplitude int, duration time.Duration) []byte {
	frames := int(float64(duration) * 48000 / float64(time.Second))
	pcm := make([]byte, frames*4)
	for i := 0; i < frames; i++ {
		v := int16(float64(amplitude) * math.Sin(2*math.Pi*freq*float64(i)/48000.0))
		binary.LittleEndian.PutUint16(pcm[i*4:], uint16(v))
		binary.LittleEndian.PutUint16(pcm[i*4+2:], uint16(v))
	}
	return pcm
}

func generateOpusTonePackets(t *testing.T, ffmpegPath string, freq float64, amplitude int, duration time.Duration) [][]byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpegPath, "-hide_banner", "-loglevel", "error",
		"-f", "s16le", "-ar", "48000", "-ac", "2", "-i", "pipe:0",
		"-c:a", "libopus", "-b:a", "96k", "-application", "lowdelay", "-frame_duration", "20",
		"-f", "ogg", "pipe:1")
	cmd.Stdin = bytes.NewReader(synthesizeSinePCM(freq, amplitude, duration))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("encodage Opus du ton: %v (stderr=%s)", err, stderr.String())
	}
	packets, err := parseOggOpusPackets(out)
	if err != nil {
		t.Fatalf("lecture Ogg Opus genere: %v", err)
	}
	if len(packets) < 20 {
		t.Fatalf("paquets Opus generes insuffisants: %d", len(packets))
	}
	return packets
}

func decodeOpusPacketsToPCM(t *testing.T, ffmpegPath, oggPath string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpegPath, "-hide_banner", "-loglevel", "error",
		"-f", "ogg", "-i", oggPath, "-f", "s16le", "-ar", "48000", "-ac", "2", "pipe:1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("decodage Opus: %v (stderr=%s)", err, stderr.String())
	}
	if len(out) < 48000*2 {
		t.Fatalf("PCM decode trop court: %d octets", len(out))
	}
	return out
}

func writeTestWAV(path string, pcm []byte) error {
	h := make([]byte, 44)
	copy(h[0:4], "RIFF")
	binary.LittleEndian.PutUint32(h[4:8], uint32(36+len(pcm)))
	copy(h[8:12], "WAVE")
	copy(h[12:16], "fmt ")
	binary.LittleEndian.PutUint32(h[16:20], 16)
	binary.LittleEndian.PutUint16(h[20:22], 1)
	binary.LittleEndian.PutUint16(h[22:24], 2)
	binary.LittleEndian.PutUint32(h[24:28], 48000)
	binary.LittleEndian.PutUint32(h[28:32], 192000)
	binary.LittleEndian.PutUint16(h[32:34], 4)
	binary.LittleEndian.PutUint16(h[34:36], 16)
	copy(h[36:40], "data")
	binary.LittleEndian.PutUint32(h[40:44], uint32(len(pcm)))
	data := append(h, pcm...)
	return os.WriteFile(path, data, 0o600)
}

type toneStats struct {
	RMS       float64
	Amplitude float64
	Purity    float64
}

func analyzeTone(pcm []byte, freq, skipSeconds, windowSeconds float64) toneStats {
	frames := len(pcm) / 4
	start := int(skipSeconds * 48000)
	n := int(windowSeconds * 48000)
	if start < 0 {
		start = 0
	}
	if start >= frames || n <= 0 {
		return toneStats{}
	}
	if start+n > frames {
		n = frames - start
	}
	var sumSq, c, s float64
	for i := 0; i < n; i++ {
		off := (start + i) * 4
		left := float64(int16(binary.LittleEndian.Uint16(pcm[off:])))
		right := float64(int16(binary.LittleEndian.Uint16(pcm[off+2:])))
		x := (left + right) / 2
		sumSq += x * x
		angle := 2 * math.Pi * freq * float64(i) / 48000.0
		c += x * math.Cos(angle)
		s += x * math.Sin(angle)
	}
	rms := math.Sqrt(sumSq / float64(n))
	amp := 2 * math.Sqrt(c*c+s*s) / float64(n)
	purity := 0.0
	if rms > 0 {
		purity = amp / (math.Sqrt2 * rms)
	}
	return toneStats{RMS: rms, Amplitude: amp, Purity: purity}
}

type audioGuard struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	ready     chan struct{}
	done      chan error
	readyOnce sync.Once
	readySeen atomic.Bool
	stopOnce  sync.Once
	mu        sync.Mutex
	output    strings.Builder
	err       error
}

func (g *audioGuard) signalReady() {
	g.readyOnce.Do(func() { close(g.ready) })
}

func (g *audioGuard) outputString() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.output.String()
}

func startAudioGuard(t *testing.T, exe, readyLine string, args ...string) *audioGuard {
	t.Helper()
	cmd := exec.Command(exe, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin %s: %v", readyLine, err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatalf("stderr %s: %v", readyLine, err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("demarrage %s: %v", readyLine, err)
	}
	g := &audioGuard{cmd: cmd, stdin: stdin, ready: make(chan struct{}), done: make(chan error, 1)}
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			line := sc.Text()
			g.mu.Lock()
			g.output.WriteString(line + "\n")
			g.mu.Unlock()
			if strings.Contains(line, readyLine) {
				g.readySeen.Store(true)
				g.signalReady()
			}
		}
		werr := cmd.Wait()
		g.signalReady()
		g.done <- werr
	}()
	select {
	case <-g.ready:
	case <-time.After(10 * time.Second):
		_ = g.stop()
		t.Fatalf("signal %s non recu (sortie=%s)", readyLine, g.outputString())
	}
	if !g.readySeen.Load() {
		err := <-g.done
		g.done <- err
		t.Fatalf("processus audio arrete avant %s: %v (sortie=%s)", readyLine, err, g.outputString())
	}
	return g
}

func (g *audioGuard) stop() error {
	g.stopOnce.Do(func() {
		_ = g.stdin.Close()
		select {
		case err := <-g.done:
			g.err = err
		case <-time.After(8 * time.Second):
			_ = g.cmd.Process.Kill()
			<-g.done
			g.err = fmt.Errorf("arret du processus audio trop lent (sortie=%s)", g.outputString())
		}
	})
	return g.err
}
