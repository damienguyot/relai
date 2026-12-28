package media

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"

	"github.com/pion/webrtc/v4"

	"relai/helper/internal/streamspec"
)

// videoCodecInfo decrit un codec video proposable a la publication et
// receivable au visionnage.
type videoCodecInfo struct {
	Name            string
	Mime            string
	Fmtp            string
	PayloadType     uint8
	RTXPayloadType  uint8
	FourCC          string
	AnnexB          bool
	SoftwareEncoder string
}

var videoCodecs = map[string]videoCodecInfo{
	"vp8":  {Name: "vp8", Mime: webrtc.MimeTypeVP8, PayloadType: 96, RTXPayloadType: 97, FourCC: "VP80", SoftwareEncoder: "libvpx"},
	"vp9":  {Name: "vp9", Mime: webrtc.MimeTypeVP9, Fmtp: "profile-id=0", PayloadType: 98, RTXPayloadType: 99, FourCC: "VP90", SoftwareEncoder: "libvpx-vp9"},
	"av1":  {Name: "av1", Mime: webrtc.MimeTypeAV1, Fmtp: "level-idx=5;profile=0;tier=0", PayloadType: 39, RTXPayloadType: 40, FourCC: "AV01", SoftwareEncoder: "libaom-av1"},
	"h264": {Name: "h264", Mime: webrtc.MimeTypeH264, Fmtp: h264Fmtp, PayloadType: 102, RTXPayloadType: 103, AnnexB: true, SoftwareEncoder: "libx264"},
}

func videoCodecInfoFor(name string) videoCodecInfo {
	return videoCodecs[streamspec.NormalizeVideoCodec(name)]
}

// startIVFDecode lance ffmpeg : flux IVF sur stdin -> BMP 32 bits BGRA sur stdout.
// Le conteneur IVF sert de cadre commun a VP8, VP9 et AV1.
func startIVFDecode(ctx context.Context, ffmpeg string) (*childProc, error) {
	args := make([]string, 0, 24)
	args = append(args, "-hide_banner", "-loglevel", "error")
	args = append(args, ffmpegDecodeHardening()...)
	args = append(args,
		"-probesize", "32", "-analyzeduration", "0",
		"-f", "ivf", "-i", "pipe:0",
		"-f", "image2pipe", "-vcodec", "bmp", "-pix_fmt", "bgra", "-flush_packets", "1", "pipe:1",
	)
	return startChild(ctx, ffmpeg, args)
}

// readIVFFrames lit un flux IVF (en-tete de 32 octets puis, par image, 12
// octets d'en-tete et la charge du codec) et emet chaque image. Le buffer
// d'image est reutilise entre les callbacks : emit doit consommer la trame
// de maniere synchrone et ne pas en conserver la reference.
func readIVFFrames(r io.Reader, emit func(frame []byte) error) error {
	br := bufio.NewReaderSize(r, 256<<10)
	var head [32]byte
	if _, err := io.ReadFull(br, head[:]); err != nil {
		return err
	}
	if string(head[0:4]) != "DKIF" {
		return errors.New("flux IVF invalide")
	}
	const maxFrame = 16 << 20
	var hdr [12]byte
	var frame []byte
	for {
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return nil
			}
			return err
		}
		size := binary.LittleEndian.Uint32(hdr[0:4])
		if size == 0 || size > maxFrame {
			return errors.New("taille d'image IVF invalide")
		}
		if cap(frame) < int(size) {
			frame = make([]byte, size)
		} else {
			frame = frame[:size]
		}
		if _, err := io.ReadFull(br, frame); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return nil
			}
			return err
		}
		if err := emit(frame); err != nil {
			return err
		}
	}
}

// ivfWriter ecrit un flux IVF (en-tete une fois, puis une entree par image).
// Les dimensions de l'en-tete sont indicatives : les decodeurs VP8/VP9/AV1
// lisent les dimensions reelles dans le bitstream.
type ivfWriter struct {
	w      io.Writer
	fourCC string
	ts     uint64
	begun  bool
	head   [32]byte
	hdr    [12]byte
}

func newIVFWriter(w io.Writer, fourCC string) *ivfWriter {
	if len(fourCC) != 4 {
		fourCC = "VP80"
	}
	return &ivfWriter{w: w, fourCC: fourCC}
}

func (w *ivfWriter) writeHeaderIfNeeded() error {
	if w.begun {
		return nil
	}
	w.head = [32]byte{}
	copy(w.head[0:4], "DKIF")
	binary.LittleEndian.PutUint16(w.head[4:6], 0)
	binary.LittleEndian.PutUint16(w.head[6:8], 32)
	copy(w.head[8:12], w.fourCC)
	binary.LittleEndian.PutUint16(w.head[12:14], 1280)
	binary.LittleEndian.PutUint16(w.head[14:16], 720)
	binary.LittleEndian.PutUint32(w.head[16:20], 30)
	binary.LittleEndian.PutUint32(w.head[20:24], 1)
	binary.LittleEndian.PutUint32(w.head[24:28], 0xffffffff)
	if _, err := w.w.Write(w.head[:]); err != nil {
		return err
	}
	w.begun = true
	return nil
}

func (w *ivfWriter) WriteFrame(frame []byte) error {
	if len(frame) == 0 {
		return nil
	}
	if err := w.writeHeaderIfNeeded(); err != nil {
		return err
	}
	binary.LittleEndian.PutUint32(w.hdr[0:4], uint32(len(frame))) //nolint:gosec // taille de trame bornee par la configuration d encodage
	binary.LittleEndian.PutUint64(w.hdr[4:12], w.ts)
	w.ts++
	if _, err := w.w.Write(w.hdr[:]); err != nil {
		return err
	}
	_, err := w.w.Write(frame)
	return err
}
