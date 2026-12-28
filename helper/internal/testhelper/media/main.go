// Commande de test legere utilisee par les tests de internal/media comme faux
// ffmpeg / faux relai-audio. Elle remplace l'auto-execution du binaire de test
// (lent sous -race) par un petit processus stdlib sans instrumentation race.
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

func main() {
	os.Exit(run())
}

func run() int {
	mode := os.Getenv("RELAI_TEST_HELPER_MODE")
	if mode == "" {
		if audioArgs(os.Args) {
			mode = os.Getenv("RELAI_TEST_AUDIO_MODE")
		} else {
			mode = os.Getenv("RELAI_TEST_FFMPEG_MODE")
		}
	}
	switch mode {
	case "audio-ready", "audio-fail", "audio-silent", "audio-block", "audio-list", "stderr-big":
		return runAudioMode(mode)
	case "ffmpeg-ivf", "ffmpeg-ivf-hold", "ffmpeg-ivf-wait-exit", "ffmpeg-gfx-fallback":
		return runIVFMode(mode)
	case "ffmpeg-h264":
		writeAll([]byte{0, 0, 0, 1, 9, 0x10, 0, 0, 0, 1, 0x65, 0xaa})
		writeAll([]byte{0, 0, 0, 1, 9, 0x10, 0, 0, 0, 1, 0x65, 0xaa})
		writeAll([]byte{0, 0, 0, 1, 9, 0x10})
		return 0
	case "ffmpeg-chain-fallback", "ffmpeg-stall-fallback", "ffmpeg-ddastall":
		return runFallbackMode(mode)
	case "ffmpeg-ordered-restart":
		return runOrderedRestart()
	case "ffmpeg-decode":
		if eventFile := os.Getenv("RELAI_TEST_EVENT_FILE"); eventFile != "" {
			if f, err := os.OpenFile(eventFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil { //nolint:gosec // fichier d evenement fourni par le harnais de test
				_, _ = fmt.Fprintf(f, "decode %d\n", os.Getpid())
				_ = f.Close()
			}
		}
		bmp := buildTestBMP()
		writeAll(bmp)
		writeAll(bmp)
		drainStdin()
		return 0
	case "ffmpeg-pcm":
		writeAll(make([]byte, 3840))
		writeAll(make([]byte, 1024))
		drainStdin()
		return 0
	case "ffmpeg-opus-encode":
		writeOggFixture()
		drainStdin()
		return 0
	default:
		fmt.Fprintln(os.Stderr, "mode helper inconnu:", mode)
		return 1
	}
}

func audioArgs(args []string) bool {
	for _, a := range args[1:] {
		if a == "--list-apps" || strings.HasPrefix(a, "--exclude") || strings.HasPrefix(a, "--include") || a == "--exit-on-stdin-eof" {
			return true
		}
	}
	return false
}

func hasFiltersArg(args []string) bool {
	for _, a := range args[1:] {
		if a == "-filters" {
			return true
		}
	}
	return false
}

func runAudioMode(mode string) int {
	switch mode {
	case "audio-ready":
		fmt.Fprintln(os.Stderr, "RELAI_AUDIO_READY")
		drainStdin()
		return 0
	case "audio-fail":
		fmt.Fprintln(os.Stderr, "echec simule audio")
		return 2
	case "audio-silent":
		drainStdin()
		return 0
	case "audio-block":
		if sig := os.Getenv("RELAI_TEST_AUDIO_SIGNAL"); sig != "" {
			_ = os.WriteFile(sig, []byte("started"), 0o600) //nolint:gosec // fichier signal fourni par le harnais de test
		}
		drainStdin()
		return 0
	case "audio-list":
		name := hex.EncodeToString([]byte("Chrome"))
		fmt.Printf("bruit\nRELAI_AUDIO_APP pid=42 name=%s\n", name)
		return 0
	case "stderr-big":
		_, _ = os.Stderr.Write(bytes.Repeat([]byte("x"), 5000))
		_, _ = os.Stderr.WriteString("\nTAIL")
		time.Sleep(50 * time.Millisecond)
		return 0
	default:
		return 1
	}
}

func runIVFMode(mode string) int {
	if mode == "ffmpeg-gfx-fallback" {
		if hasFiltersArg(os.Args) {
			fmt.Println(".. gfxcapture       |->V       fake gfxcapture")
			return 0
		}
		if strings.Contains(strings.Join(os.Args, " "), "gfxcapture=") {
			fmt.Fprintln(os.Stderr, "gfxcapture simule indisponible")
			return 1
		}
	}
	if mode == "ffmpeg-ivf-hold" || mode == "ffmpeg-ivf-wait-exit" {
		if hasFiltersArg(os.Args) {
			return 0
		}
	}
	writeIVFFrames()
	switch mode {
	case "ffmpeg-ivf", "ffmpeg-ivf-hold", "ffmpeg-gfx-fallback":
		waitQuitOrEOF()
	case "ffmpeg-ivf-wait-exit":
		waitExitSignal()
	}
	return 0
}

func runFallbackMode(mode string) int {
	if hasFiltersArg(os.Args) {
		fmt.Println(".. gfxcapture       |->V       fake gfxcapture")
		if mode == "ffmpeg-chain-fallback" {
			fmt.Println(".. ddagrab          |->V       fake ddagrab")
		}
		return 0
	}
	joined := strings.Join(os.Args, " ")
	switch mode {
	case "ffmpeg-chain-fallback":
		if strings.Contains(joined, "gfxcapture=") || strings.Contains(joined, "ddagrab=") {
			fmt.Fprintln(os.Stderr, "capture simulee indisponible")
			return 1
		}
		writeIVFFrames()
		return 0
	case "ffmpeg-stall-fallback":
		if strings.Contains(joined, "gfxcapture=") {
			writeIVFFrameCount(2)
			time.Sleep(30 * time.Second)
			return 0
		}
		writeIVFFrames()
		return 0
	case "ffmpeg-ddastall":
		if strings.Contains(joined, "ddagrab=") {
			writeIVFFrameCount(2)
			time.Sleep(30 * time.Second)
			return 0
		}
		writeIVFFrames()
		return 0
	default:
		return 1
	}
}

func runOrderedRestart() int {
	if hasFiltersArg(os.Args) {
		fmt.Println(".. gfxcapture       |->V       fake gfxcapture")
		return 0
	}
	bitrate := "0"
	for i, a := range os.Args {
		if a == "-b:v" && i+1 < len(os.Args) {
			bitrate = os.Args[i+1]
		}
	}
	eventFile := os.Getenv("RELAI_TEST_EVENT_FILE")
	appendEvent := func(kind string) {
		if eventFile == "" {
			return
		}
		f, err := os.OpenFile(eventFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // fichier d evenement fourni par le harnais de test
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(f, "%s %s %d\n", kind, bitrate, os.Getpid())
		_ = f.Close()
	}
	appendEvent("start")
	buf := make([]byte, 1)
	for {
		n, err := os.Stdin.Read(buf)
		if n > 0 && buf[0] == 'q' {
			appendEvent("stop")
			return 0
		}
		if err != nil {
			appendEvent("eof")
			return 0
		}
	}
}

func waitQuitOrEOF() {
	buf := make([]byte, 1)
	for {
		n, err := os.Stdin.Read(buf)
		if n > 0 && buf[0] == 'q' {
			return
		}
		if err != nil {
			return
		}
	}
}

func waitExitSignal() {
	if ready := os.Getenv("RELAI_TEST_READY_FILE"); ready != "" {
		_ = os.WriteFile(ready, []byte("ready"), 0o600) //nolint:gosec // fichier ready fourni par le harnais de test
	}
	signalFile := os.Getenv("RELAI_TEST_EXIT_SIGNAL")
	for range 500 {
		if signalFile != "" {
			if _, err := os.Stat(signalFile); err == nil { //nolint:gosec // fichier signal fourni par le harnais de test
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func drainStdin() {
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func writeAll(b []byte) {
	_, _ = os.Stdout.Write(b)
}

func writeIVFFrames() {
	writeIVFFrameCount(3)
}

func writeIVFFrameCount(n int) {
	head := make([]byte, 32)
	copy(head[0:4], "DKIF")
	binary.LittleEndian.PutUint16(head[4:6], 0)
	binary.LittleEndian.PutUint16(head[6:8], 32)
	copy(head[8:12], "VP80")
	binary.LittleEndian.PutUint16(head[12:14], 1280)
	binary.LittleEndian.PutUint16(head[14:16], 720)
	binary.LittleEndian.PutUint32(head[16:20], 30)
	binary.LittleEndian.PutUint32(head[20:24], 1)
	binary.LittleEndian.PutUint32(head[24:28], 0xffffffff)
	writeAll(head)
	for i := 1; i <= n; i++ {
		frame := []byte{byte(i), 2, 3}
		var hdr [12]byte
		binary.LittleEndian.PutUint32(hdr[0:4], uint32(len(frame))) //nolint:gosec // taille de trame fixe du fixture de test
		binary.LittleEndian.PutUint64(hdr[4:12], uint64(i-1))
		writeAll(hdr[:])
		writeAll(frame)
	}
}

func buildTestBMP() []byte {
	const w, h = 2, 2
	img := []byte{1, 2, 3, 0, 4, 5, 6, 0, 7, 8, 9, 0, 10, 11, 12, 0}
	dib := make([]byte, 40)
	binary.LittleEndian.PutUint32(dib[0:4], 40)
	binary.LittleEndian.PutUint32(dib[4:8], w)
	binary.LittleEndian.PutUint32(dib[8:12], h)
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], 32)
	var buf bytes.Buffer
	buf.WriteString("BM")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(14+40+len(img))) //nolint:gosec // taille BMP fixe du fixture de test
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(14+40))
	buf.Write(dib)
	buf.Write(img)
	return buf.Bytes()
}

const oggFixtureSerial = 0x54533653

func writeOggPage(headerType byte, granule uint64, seq uint32, packet []byte) {
	segs := make([]byte, 0, len(packet)/255+1)
	rem := len(packet)
	for rem >= 255 {
		segs = append(segs, 255)
		rem -= 255
	}
	segs = append(segs, byte(rem)) //nolint:gosec // reste de division par 255 donc < 255
	page := make([]byte, 27+len(segs)+len(packet))
	copy(page[0:4], "OggS")
	page[5] = headerType
	binary.LittleEndian.PutUint64(page[6:14], granule)
	binary.LittleEndian.PutUint32(page[14:18], oggFixtureSerial)
	binary.LittleEndian.PutUint32(page[18:22], seq)
	page[26] = byte(len(segs)) //nolint:gosec // len(segs) bornee par la construction du fixture
	copy(page[27:], segs)
	copy(page[27+len(segs):], packet)
	writeAll(page)
}

func writeOggFixture() {
	head := make([]byte, 19)
	copy(head, "OpusHead")
	head[8] = 1
	head[9] = 2
	binary.LittleEndian.PutUint16(head[10:12], 3840)
	binary.LittleEndian.PutUint32(head[12:16], 48000)
	writeOggPage(0x02, 0, 0, head)
	tags := append([]byte("OpusTags"), 4, 0, 0, 0, 'r', 'e', 'l', 'a', 'i', 0, 0, 0, 0)
	writeOggPage(0, 0, 1, tags)
	writeOggPage(0, 960, 2, []byte("paquet1"))
	writeOggPage(0, 1920, 3, []byte("paquet2"))
}
