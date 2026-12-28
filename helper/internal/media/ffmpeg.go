package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"relai/helper/internal/appdirs"
	"relai/helper/internal/streamspec"
)

// Frame est une image decodee, BGRA, rangees de bas en haut (format DIB GDI).
type Frame struct {
	W   int
	H   int
	Pix []byte
}

type childProc struct {
	cmd            *exec.Cmd
	stdin          io.WriteCloser
	stdout         io.ReadCloser
	mu             sync.Mutex
	errBuf         bytes.Buffer
	stopOnce       sync.Once
	stopRes        procStopResult
	capturedFrames atomic.Uint64
}

type procStopResult struct {
	duration time.Duration
	forced   bool
}

// ffmpegQuitTimeout borne l'attente de l'arret propre d'un ffmpeg de capture
// (commande 'q' sur stdin) avant de le tuer.
var ffmpegQuitTimeout = 2 * time.Second

func (c *childProc) stderrString() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.errBuf.String()
}

func (c *childProc) pid() int {
	if c == nil || c.cmd == nil || c.cmd.Process == nil {
		return 0
	}
	return c.cmd.Process.Pid
}

func (c *childProc) stopWith(graceful bool, timeout time.Duration) procStopResult {
	c.stopOnce.Do(func() {
		start := time.Now()
		if c.stdin != nil {
			if graceful {
				_, _ = io.WriteString(c.stdin, "q")
			}
			_ = c.stdin.Close()
		}
		wait := func() { _ = c.cmd.Wait() }
		if c.cmd == nil {
			c.stopRes = procStopResult{duration: time.Since(start)}
			return
		}
		if c.cmd.Process == nil {
			wait()
			c.stopRes = procStopResult{duration: time.Since(start)}
			return
		}
		done := make(chan struct{})
		go func() {
			wait()
			close(done)
		}()
		if graceful && timeout > 0 {
			select {
			case <-done:
			case <-time.After(timeout):
				c.stopRes.forced = true
				_ = c.cmd.Process.Kill()
				<-done
			}
		} else {
			_ = c.cmd.Process.Kill()
			<-done
		}
		c.stopRes.duration = time.Since(start)
	})
	return c.stopRes
}

func (c *childProc) stop() {
	c.stopWith(false, 0)
}

// stopGraceful demande a ffmpeg de quitter par 'q' sur stdin, attend sa sortie
// jusqu'a timeout puis le tue s'il est encore vivant.
func (c *childProc) stopGraceful() procStopResult {
	return c.stopWith(true, ffmpegQuitTimeout)
}

func findTool(name string) string {
	suffix := strings.ToUpper(strings.TrimSuffix(name, ".exe"))
	for _, prefix := range []string{"RELAI_TOOL_", "TS3_SCREENSHARE_TOOL_", "TS6SHARE_TOOL_"} {
		if v := os.Getenv(prefix + suffix); v != "" {
			return v
		}
	}
	exe, _ := os.Executable()
	exeDir := filepath.Dir(exe)
	var candidates []string
	addCandidate := func(dir string) {
		if dir != "" {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}
	addCandidate(exeDir)
	addCandidate(appdirs.DataDir())
	for _, legacy := range appdirs.LegacyDataDirs() {
		addCandidate(legacy)
	}
	for _, env := range []string{"RELAI_TOOL_DIR", "TS3_SCREENSHARE_TOOL_DIR", "TS6SHARE_TOOL_DIR"} {
		if dir := os.Getenv(env); dir != "" {
			for _, sub := range []string{"", appdirs.DataDirName, appdirs.LegacyDataDirName, appdirs.LegacySubdirName} {
				addCandidate(filepath.Join(dir, sub))
			}
		}
	}
	if wd, err := os.Getwd(); err == nil {
		addCandidate(wd)
		addCandidate(filepath.Join(wd, "..", "bin"))
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}

func startChild(ctx context.Context, exe string, args []string) (*childProc, error) {
	cmd := exec.CommandContext(ctx, exe, args...)                                       //nolint:gosec // outil local ffmpeg resolu par l application, args controles
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	cp := &childProc{cmd: cmd}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	cp.stdin = in
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cp.stdout = out
	errPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		buf := make([]byte, 2048)
		var partial []byte
		for {
			n, err := errPipe.Read(buf)
			if n > 0 {
				data := buf[:n]
				cp.mu.Lock()
				cp.errBuf.Write(data)
				if cp.errBuf.Len() > 4096 {
					b := cp.errBuf.Bytes()
					cp.errBuf.Reset()
					cp.errBuf.Write(b[len(b)-2048:])
				}
				cp.mu.Unlock()
				partial = append(partial, data...)
				for {
					idx := bytes.IndexByte(partial, '\n')
					if idx < 0 {
						if len(partial) > 2048 {
							partial = append(partial[:0], partial[len(partial)-1024:]...)
						}
						break
					}
					line := partial[:idx]
					if bytes.Contains(line, []byte("Parsed_showinfo")) && bytes.Contains(line, []byte(" n:")) {
						cp.capturedFrames.Add(1)
					}
					partial = partial[idx+1:]
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return cp, nil
}

// CaptureSource designe ce qu'on partage.
type CaptureSource struct {
	Kind          string `json:"kind"` // "screen" (tous), "monitor", "window", "camera", "test"
	Title         string `json:"title,omitempty"`
	Name          string `json:"name,omitempty"`
	Left          int    `json:"left,omitempty"`
	Top           int    `json:"top,omitempty"`
	Width         int    `json:"width,omitempty"`
	Height        int    `json:"height,omitempty"`
	HideCursor    bool   `json:"hideCursor,omitempty"`
	HMonitor      uint64 `json:"-"`
	HWND          uint64 `json:"-"`
	DXGIOutput    int    `json:"-"`
	DXGIOutputSet bool   `json:"-"`
}

type captureBackend int

const (
	captureBackendGDIGrab captureBackend = iota
	captureBackendGfxCapture
	captureBackendDDAGrab
	captureBackendNative
	captureBackendDShow
)

func (b captureBackend) String() string {
	switch b {
	case captureBackendGfxCapture:
		return "gfxcapture"
	case captureBackendDDAGrab:
		return "ddagrab"
	case captureBackendNative:
		return "ddagrab-native"
	case captureBackendDShow:
		return "dshow"
	default:
		return "gdigrab"
	}
}

var ffmpegFilterSupport sync.Map

// ffmpegSupportsFilter interroge une fois par binaire la liste des filtres
// FFmpeg (cache en memoire). Un echec ou un delai depasse renvoie false.
func ffmpegSupportsFilter(ffmpeg, name string) bool {
	key := ffmpeg + "\x00" + name
	if v, ok := ffmpegFilterSupport.Load(key); ok {
		return v.(bool)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-filters")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	supported := false
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[1] == name {
				supported = true
				break
			}
		}
	}
	ffmpegFilterSupport.Store(key, supported)
	return supported
}

// captureBackendChain ordonne les backends disponibles pour la source, comme
// TS6 sur Windows : DXGI Desktop Duplication pour les moniteurs, Windows
// Graphics Capture pour les fenetres, puis gdigrab en dernier recours. Le
// repli n'est utilise qu'au demarrage, jamais en cours de flux.
func captureBackendChain(ffmpeg string, src CaptureSource) []captureBackend {
	return captureBackendChainFor(ffmpegSupportsFilter, ffmpeg, src)
}

func captureBackendChainFor(supports func(string, string) bool, ffmpeg string, src CaptureSource) []captureBackend {
	chain := make([]captureBackend, 0, 2)
	switch src.Kind {
	case "camera":
		return []captureBackend{captureBackendDShow}
	case "monitor", "screen":
		if supports(ffmpeg, "ddagrab") && ddagrabInputArgs(src, streamspec.DefaultFPS) != nil {
			chain = append(chain, captureBackendDDAGrab)
		}
	case "window":
		if supports(ffmpeg, "gfxcapture") && gfxCaptureInputArgs(src, streamspec.DefaultFPS, 0, 0) != nil {
			chain = append(chain, captureBackendGfxCapture)
		}
	}
	return append(chain, captureBackendGDIGrab)
}

// captureBackendFor choisit le premier backend disponible pour la source.
func captureBackendFor(ffmpeg string, src CaptureSource) captureBackend {
	return captureBackendChain(ffmpeg, src)[0]
}

// gfxCaptureInputArgs construit l'entree lavfi Windows Graphics Capture.
// Le canvas D3D11 est etire (resize_mode=scale) vers la resolution de sortie
// pour eviter une image 1280x960 collee en haut a gauche d'un canvas 1080p.
func gfxCaptureInputArgs(src CaptureSource, fps, width, height int) []string {
	return gfxCaptureInputArgsDebug(src, fps, width, height, false)
}

func gfxCaptureInputArgsDebug(src CaptureSource, fps, width, height int, debug bool) []string {
	fps = streamspec.NormalizeFPS(fps)
	rate := strconv.Itoa(fps)
	opts := make([]string, 0, 8)
	switch src.Kind {
	case "window":
		if src.HWND == 0 {
			return nil
		}
		opts = append(opts, "hwnd="+strconv.FormatUint(src.HWND, 10))
	case "monitor", "screen":
		if src.HMonitor == 0 {
			return nil
		}
		opts = append(opts, "hmonitor="+strconv.FormatUint(src.HMonitor, 10))
	default:
		return nil
	}
	cursor := "1"
	if src.HideCursor {
		cursor = "0"
	}
	opts = append(opts, "max_framerate="+rate, "capture_cursor="+cursor, "display_border=0")
	if width > 0 && height > 0 {
		opts = append(opts, "width="+strconv.Itoa(width), "height="+strconv.Itoa(height))
	}
	opts = append(opts, "resize_mode=scale")
	chain := "gfxcapture=" + strings.Join(opts, ":") + ",hwdownload,format=bgra"
	if debug {
		chain += ",showinfo"
	}
	return []string{"-f", "lavfi", "-i", chain}
}

// ddagrabInputArgs construit l'entree lavfi DXGI Desktop Duplication pour un
// moniteur (output_idx resolu depuis le HMONITOR). dup_frames=1 cadence la
// sortie sur framerate et duplique la derniere image quand le bureau ne change
// pas, comme le capturer DXGI de TS6, sans rattrapage en rafale apres un gel.
// cpu_output=1 fait produire des trames CPU par le thread de capture
// asynchrone de ddagrab (copie D3D11 + staging + lecture dans le worker) :
// le thread ffmpeg principal ne touche plus a D3D11 (pas de hwdownload), donc
// un AcquireNextFrame ou un Map bloquant sous CS2 ne fige plus la cadence.
func ddagrabInputArgs(src CaptureSource, fps int) []string {
	return ddagrabInputArgsDebug(src, fps, false)
}

func ddagrabInputArgsDebug(src CaptureSource, fps int, debug bool) []string {
	fps = streamspec.NormalizeFPS(fps)
	if src.Kind != "monitor" && src.Kind != "screen" {
		return nil
	}
	if !src.DXGIOutputSet || src.DXGIOutput < 0 {
		return nil
	}
	cursor := "1"
	if src.HideCursor {
		cursor = "0"
	}
	opts := []string{
		"output_idx=" + strconv.Itoa(src.DXGIOutput),
		"framerate=" + strconv.Itoa(fps),
		"draw_mouse=" + cursor,
		"dup_frames=1",
		"cpu_output=1",
	}
	chain := "ddagrab=" + strings.Join(opts, ":")
	if debug {
		chain += ",showinfo"
	}
	return []string{"-f", "lavfi", "-i", chain}
}

func videoInputArgs(src CaptureSource, fps int) []string {
	fps = streamspec.NormalizeFPS(fps)
	rate := strconv.Itoa(fps)
	grab := func(input string, extra ...string) []string {
		args := []string{"-f", "gdigrab", "-framerate", rate}
		if src.HideCursor {
			args = append(args, "-draw_mouse", "0")
		}
		args = append(args, extra...)
		return append(args, "-i", input)
	}
	switch src.Kind {
	case "camera":
		name := cameraDeviceName(src)
		if name == "" {
			return nil
		}
		return []string{"-f", "dshow", "-i", "video=\"" + name + "\""}
	case "window":
		if src.Title == "" {
			return grab("desktop")
		}
		return grab("title=" + src.Title)
	case "monitor":
		if src.Width > 0 && src.Height > 0 {
			return grab("desktop",
				"-offset_x", strconv.Itoa(src.Left),
				"-offset_y", strconv.Itoa(src.Top),
				"-video_size", strconv.Itoa(src.Width)+"x"+strconv.Itoa(src.Height),
			)
		}
		return grab("desktop")
	case "test":
		return []string{"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=" + rate}
	default:
		return grab("desktop")
	}
}

// ffmpegDecodeHardening borne la memoire d'une allocation ffmpeg (128 MiB)
// et limite le decodage a un thread pour reduire la surface d'attaque et la
// consommation CPU sur un bitstream distant malforme.
func ffmpegDecodeHardening() []string {
	return []string{"-max_alloc", "134217728", "-threads", "1"}
}

// startH264Decode lance ffmpeg : H.264 Annex-B sur stdin -> BMP 32 bits BGRA sur stdout.
func startH264Decode(ctx context.Context, ffmpeg string) (*childProc, error) {
	args := make([]string, 0, 24)
	args = append(args, "-hide_banner", "-loglevel", "error")
	args = append(args, ffmpegDecodeHardening()...)
	args = append(args,
		"-flags", "low_delay", "-probesize", "32", "-analyzeduration", "0",
		"-f", "h264", "-i", "pipe:0",
		"-f", "image2pipe", "-vcodec", "bmp", "-pix_fmt", "bgra", "-flush_packets", "1", "pipe:1",
	)
	return startChild(ctx, ffmpeg, args)
}

// bmpHeaderMax couvre l'en-tete fichier (14 octets) et un DIB de 2048 octets.
const bmpHeaderMax = 14 + 2048

// readFrameBMP lit un BMP (image2pipe) et renvoie une Frame BGRA bottom-up.
// Chemin autonome (tests/benchmarks) : la production utilise bmpReader.nextInto.
func readFrameBMP(r *bufio.Reader) (*Frame, error) {
	var row []byte
	var hdr [bmpHeaderMax]byte
	return decodeFrameBMP(r, &row, &hdr, nil)
}

// decodeFrameBMP lit un BMP sans buffer intermediaire pour les BMP 32 bits
// (lecture directe dans l'image BGRA de sortie, seule l'alpha est forcee a
// 0xff). Pour les BMP 24 bits, une seule rangee de travail est reutilisee
// entre images via rowBuf. hdrBuf est un tampon d'en-tete reutilisable.
// Si dst est fourni avec les memes dimensions, sa Pix est reutilisee (aucune
// allocation de l'image) ; sinon une nouvelle image est allouee.
func decodeFrameBMP(r *bufio.Reader, rowBuf *[]byte, hdrBuf *[bmpHeaderMax]byte, dst *Frame) (*Frame, error) {
	if rowBuf == nil || hdrBuf == nil {
		return nil, errors.New("bmp: buffers de lecture manquants")
	}
	if _, err := io.ReadFull(r, hdrBuf[:14]); err != nil {
		return nil, err
	}
	if hdrBuf[0] != 'B' || hdrBuf[1] != 'M' {
		return nil, errors.New("bmp: mauvais magic")
	}
	offBits := uint64(binary.LittleEndian.Uint32(hdrBuf[10:14]))
	if _, err := io.ReadFull(r, hdrBuf[14:18]); err != nil {
		return nil, err
	}
	dibSize := binary.LittleEndian.Uint32(hdrBuf[14:18])
	if dibSize < 40 || dibSize > 2048 {
		return nil, fmt.Errorf("bmp: taille DIB invalide %d", dibSize)
	}
	if _, err := io.ReadFull(r, hdrBuf[18:14+dibSize]); err != nil {
		return nil, err
	}
	dib := hdrBuf[14 : 14+dibSize]
	w32 := int32(binary.LittleEndian.Uint32(dib[4:8]))  //nolint:gosec // champ BITMAPINFOHEADER signe 32 bits, reinterpretation voulue
	h32 := int32(binary.LittleEndian.Uint32(dib[8:12])) //nolint:gosec // champ BITMAPINFOHEADER signe 32 bits, reinterpretation voulue
	bpp := int(binary.LittleEndian.Uint16(dib[14:16]))
	comp := binary.LittleEndian.Uint32(dib[16:20])
	if w32 <= 0 || h32 == 0 || (bpp != 24 && bpp != 32) || comp != 0 {
		return nil, fmt.Errorf("bmp: format non gere w=%d h=%d bpp=%d comp=%d", w32, h32, bpp, comp)
	}
	topDown := h32 < 0
	h64 := int64(h32)
	if topDown {
		h64 = -h64
	}
	w, h := int(w32), int(h64)
	if _, ok := FrameBytes(w, h); !ok {
		return nil, fmt.Errorf("bmp: dimensions hors bornes w=%d h=%d", w, h)
	}
	headerBytes := uint64(14) + uint64(dibSize)
	if offBits < headerBytes || offBits > 1<<20 {
		return nil, fmt.Errorf("bmp: offset donnees invalide %d", offBits)
	}
	if offBits > headerBytes {
		if _, err := io.CopyN(io.Discard, r, int64(offBits-headerBytes)); err != nil {
			return nil, err
		}
	}
	rowBytes64 := ((int64(w)*int64(bpp) + 31) / 32) * 4
	outRow64 := int64(w) * 4
	outLen64 := outRow64 * int64(h)
	if rowBytes64 <= 0 || outRow64 <= 0 || outLen64 <= 0 || outLen64 > MaxFrameBytes {
		return nil, errors.New("bmp: taille d'image invalide")
	}
	rowBytes, outRow, outLen := int(rowBytes64), int(outRow64), int(outLen64)
	var out []byte
	if dst != nil && dst.W == w && dst.H == h && len(dst.Pix) >= outLen {
		out = dst.Pix[:outLen]
	} else {
		out = make([]byte, outLen)
	}
	if bpp == 32 {
		// rowBytes == outRow et pas de padding en 32 bits : lecture directe.
		if _, err := io.ReadFull(r, out); err != nil {
			return nil, err
		}
		if topDown {
			reverseBMPRows(out, outRow, h)
		}
		forceBMPAlpha(out)
	} else {
		// 24 bits : conversion rangee par rangee avec un buffer de travail reutilise.
		row := *rowBuf
		if cap(row) < rowBytes {
			row = make([]byte, rowBytes)
		}
		row = row[:rowBytes]
		*rowBuf = row
		for fileRow := range h {
			if _, err := io.ReadFull(r, row); err != nil {
				return nil, err
			}
			dstRow := fileRow
			if topDown {
				dstRow = h - 1 - fileRow
			}
			dstPix := out[dstRow*outRow : dstRow*outRow+outRow]
			src := row[:w*3]
			j := 0
			for i := 0; i < len(src); i += 3 {
				dstPix[j] = src[i]
				dstPix[j+1] = src[i+1]
				dstPix[j+2] = src[i+2]
				dstPix[j+3] = 0xff
				j += 4
			}
		}
	}
	if dst != nil {
		*dst = Frame{W: w, H: h, Pix: out}
		return dst, nil
	}
	return &Frame{W: w, H: h, Pix: out}, nil
}

func reverseBMPRows(pix []byte, rowBytes, h int) {
	for y := range h / 2 {
		a := pix[y*rowBytes : (y+1)*rowBytes]
		b := pix[(h-1-y)*rowBytes : (h-y)*rowBytes]
		for i := range a {
			a[i], b[i] = b[i], a[i]
		}
	}
}

func forceBMPAlpha(pix []byte) {
	limit := len(pix) - len(pix)%16
	for i := 3; i < limit; i += 16 {
		pix[i] = 0xff
		pix[i+4] = 0xff
		pix[i+8] = 0xff
		pix[i+12] = 0xff
	}
	for i := limit + 3; i < len(pix); i += 4 {
		pix[i] = 0xff
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// bmpReader lit une suite de fichiers BMP produits par ffmpeg (image2pipe).
type bmpReader struct {
	br  *bufio.Reader
	row []byte             // buffer de travail 24 bits reutilise entre images
	hdr [bmpHeaderMax]byte // en-tete BMP reutilise entre images
}

func newBMPReader(r io.Reader) *bmpReader {
	return &bmpReader{br: bufio.NewReaderSize(r, 1<<20)}
}

// next alloue une Frame par image (tests/benchmarks).
func (b *bmpReader) next() (*Frame, error) {
	return decodeFrameBMP(b.br, &b.row, &b.hdr, nil)
}

// nextInto reutilise la Pix de dst si les dimensions correspondent (zero
// allocation d'image en regime stable, utilise par la production). dst ne doit
// pas etre lu pendant le decodage.
func (b *bmpReader) nextInto(dst *Frame) (*Frame, error) {
	return decodeFrameBMP(b.br, &b.row, &b.hdr, dst)
}
