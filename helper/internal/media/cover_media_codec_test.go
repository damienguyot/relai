package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"

	"relai/helper/internal/streamspec"
)

func setManagerFFmpeg(m *Manager, path string) {
	m.ffOnce.Do(func() {})
	m.ffmpeg = path
}

type failAfterReader struct {
	data []byte
	pos  int
	err  error
}

func (f *failAfterReader) Read(p []byte) (int, error) {
	if f.pos >= len(f.data) {
		return 0, f.err
	}
	n := copy(p, f.data[f.pos:])
	f.pos += n
	return n, nil
}

type failWriter struct {
	limit int
	w     int
	err   error
}

func (f *failWriter) Write(p []byte) (int, error) {
	if f.w+len(p) > f.limit {
		return 0, f.err
	}
	f.w += len(p)
	return len(p), nil
}

func TestCoverFrameLimitsAndSanitizeEdges(t *testing.T) {
	for _, c := range []struct {
		w, h int
		ok   bool
	}{
		{0, 1, false}, {1, 0, false}, {MaxFrameDimension + 1, 1, false}, {1, MaxFrameDimension + 1, false},
		{MaxFrameDimension, MaxFrameDimension, false}, {3840, 2160, true},
	} {
		_, ok := FrameBytes(c.w, c.h)
		if ok != c.ok {
			t.Fatalf("FrameBytes(%d,%d) ok=%v attendu %v", c.w, c.h, ok, c.ok)
		}
	}
	if ValidFrame(nil) || ValidFrame(&Frame{W: 0, H: 1}) || !ValidFrame(&Frame{W: 1, H: 1, Pix: make([]byte, 4)}) {
		t.Fatal("ValidFrame incorrect")
	}

	// safeUnmarshal : depacketizer nil, payloads invalides, panique capturee.
	if _, err := safeUnmarshal(nil, []byte{1}); !errors.Is(err, errUnsafeRTPPayload) {
		t.Fatalf("safeUnmarshal nil = %v", err)
	}
	if _, err := safeUnmarshal(&codecs.VP8Packet{}, nil); !errors.Is(err, errUnsafeRTPPayload) {
		t.Fatalf("payload vide = %v", err)
	}
	if _, err := safeUnmarshal(&codecs.VP8Packet{}, make([]byte, maxRTPPayloadBytes+1)); !errors.Is(err, errUnsafeRTPPayload) {
		t.Fatalf("payload trop grand = %v", err)
	}
	if _, err := safeUnmarshal(panicDepacketizer{}, []byte{1}); err == nil || !strings.Contains(err.Error(), "panique") {
		t.Fatalf("panique non capturee: %v", err)
	}

	// validateAnnexBNALUs : start code, tete, type et multi-NAL.
	for _, bad := range [][]byte{
		nil, {0x00, 0x00, 0x00, 0x02, 0x65}, {0x00, 0x00, 0x00, 0x01}, {0x00, 0x00, 0x00, 0x01, 0x85},
		{0x00, 0x00, 0x00, 0x01, 0x0d}, {0x00, 0x00, 0x00, 0x01, 0x65, 0xff, 0x00, 0x00, 0x00, 0x01, 0x81},
		{0x00, 0x00, 0x00, 0x01, 0x65, 0xff, 0x00, 0x00, 0x01, 0x81},
	} {
		if err := validateAnnexBNALUs(bad); err == nil {
			t.Fatalf("validateAnnexBNALUs(%x) doit echouer", bad)
		}
	}
	if err := validateAnnexBNALUs([]byte{0, 0, 0, 1, 0x67, 0x01, 0, 0, 0, 1, 0x68, 0x02}); err != nil {
		t.Fatalf("NALU valides rejetes: %v", err)
	}

	// boundedH264Depacketizer : branches STAP-A, FU-A, tailles et types.
	d := &boundedH264Depacketizer{}
	if _, err := d.Unmarshal(nil); err == nil {
		t.Fatal("payload vide doit echouer")
	}
	_, _ = d.Unmarshal([]byte{0x65})
	d2 := &boundedH264Depacketizer{}
	for _, bad := range [][]byte{
		{0x7c, 0x80, 0x01}, // FU-A start+end interdit
		{0x7c, 0x00, 0x01}, // continuation sans start
		{0x78, 0x00, 0x01}, // STAP-A taille nulle
	} {
		if _, err := d2.Unmarshal(bad); err == nil {
			t.Fatalf("payload %x doit echouer", bad)
		}
	}
	// STAP-A avec NAL interdit.
	if _, err := d2.Unmarshal([]byte{0x78, 0x00, 0x01, 0x80}); err == nil {
		t.Fatal("STAP-A avec NAL interdit doit echouer")
	}
	// FU-A demarre type 1 puis continue avec type different.
	if _, err := d2.Unmarshal([]byte{0x7c, 0x81, 0xaa}); err != nil {
		t.Fatalf("FU-A start: %v", err)
	}
	if _, err := d2.Unmarshal([]byte{0x7c, 0x02, 0xbb}); err == nil {
		t.Fatal("FU-A continuation avec type different doit echouer")
	}
	// Fuite memoire FU-A : compteur proche de la borne.
	d3 := &boundedH264Depacketizer{}
	if _, err := d3.Unmarshal([]byte{0x7c, 0x81, 0xaa}); err != nil {
		t.Fatal(err)
	}
	d3.fuBytes = maxRemoteFrameBytes - 1
	if _, err := d3.Unmarshal([]byte{0x7c, 0x01, 0xbb, 0xcc}); err == nil {
		t.Fatal("depassement fuBytes doit echouer")
	}
	// stateless VP9 et AV1 : cas limites.
	vp9 := &boundedVP9Depacketizer{}
	if _, err := vp9.Unmarshal([]byte{0x84, 0x01, 0x02}); err != nil {
		t.Fatalf("VP9 simple: %v", err)
	}
	av1 := &boundedAV1Depacketizer{}
	if _, err := av1.Unmarshal([]byte{1}); !errors.Is(err, errUnsafeRTPPayload) {
		t.Fatal("AV1 payload trop court doit echouer")
	}
	if _, err := av1.Unmarshal(make([]byte, maxRTPPayloadBytes+1)); !errors.Is(err, errUnsafeRTPPayload) {
		t.Fatal("AV1 payload trop grand doit echouer")
	}
	av1.buffered = maxRemoteFrameBytes
	if _, err := av1.Unmarshal([]byte{0xC0, 0x00, 0x00}); !errors.Is(err, errUnsafeRTPPayload) {
		t.Fatal("AV1 depassement buffer doit echouer")
	}
}

type panicDepacketizer struct{}

func (panicDepacketizer) Unmarshal([]byte) ([]byte, error) { panic("boom") }

func TestCoverIVFWriterAndReaderErrors(t *testing.T) {
	w := newIVFWriter(&bytes.Buffer{}, "bad")
	if w.fourCC != "VP80" {
		t.Fatalf("fourCC par defaut = %q", w.fourCC)
	}
	if err := w.WriteFrame(nil); err != nil {
		t.Fatal(err)
	}
	errW := errors.New("ecriture")
	wBad := newIVFWriter(&failWriter{limit: 10, err: errW}, "VP80")
	if err := wBad.WriteFrame([]byte("frame")); !errors.Is(err, errW) {
		t.Fatalf("echec entete IVF = %v", err)
	}
	wBad2 := newIVFWriter(&failWriter{limit: 40, err: errW}, "VP80")
	if err := wBad2.WriteFrame([]byte("frame")); !errors.Is(err, errW) {
		t.Fatalf("echec trame IVF = %v", err)
	}
	// Erreurs de lecture non-EOF.
	if err := readIVFFrames(&failAfterReader{data: []byte("DK"), err: errors.New("boom")}, func([]byte) error { return nil }); err == nil {
		t.Fatal("lecture entete en erreur doit echouer")
	}
	head := make([]byte, 32)
	copy(head, "DKIF")
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], 2)
	data := append(append([]byte(nil), head...), hdr[:]...)
	data = append(data, 1)
	if err := readIVFFrames(&failAfterReader{data: data, err: io.ErrUnexpectedEOF}, func([]byte) error { return nil }); err != nil {
		t.Fatalf("tronque doit etre ignore: %v", err)
	}
	emitErr := errors.New("emit")
	full := append(append([]byte(nil), head...), hdr[:]...)
	full = append(full, 0xaa, 0xbb)
	if err := readIVFFrames(bytes.NewReader(full), func([]byte) error { return emitErr }); !errors.Is(err, emitErr) {
		t.Fatalf("erreur emit = %v", err)
	}
	// Lecteur qui echoue apres une image valide.
	br := &failAfterReader{data: full, err: errors.New("apres")}
	if err := readIVFFrames(br, func([]byte) error { return nil }); err == nil {
		t.Fatal("erreur de lecture apres image doit remonter")
	}
}

func TestCoverOggWriterAndReaderEdges(t *testing.T) {
	var buf bytes.Buffer
	ow := newOggWriter(&buf)
	if err := ow.writePage(0, 0, nil); err != nil {
		t.Fatalf("paquet vide Ogg: %v", err)
	}
	if err := ow.writePage(0, 0, make([]byte, 70000)); err == nil {
		t.Fatal("paquet Ogg trop grand doit echouer")
	}
	errW := errors.New("ecriture")
	owBad := newOggWriter(&failWriter{err: errW})
	if err := owBad.writeOpusHeader(); !errors.Is(err, errW) {
		t.Fatalf("writeOpusHeader erreur = %v", err)
	}

	if _, err := newOggReader(bytes.NewReader(append([]byte("XXXX"), make([]byte, 23)...)), 0).nextPacket(); err == nil || !strings.Contains(err.Error(), "magic") {
		t.Fatalf("magic Ogg invalide = %v", err)
	}
	if _, err := newOggReader(strings.NewReader("OggS"), 0).nextPacket(); err == nil {
		t.Fatal("entete Ogg tronquee doit echouer")
	}
	pageHdr := make([]byte, 27)
	copy(pageHdr[0:4], "OggS")
	pageHdr[26] = 2
	if _, err := newOggReader(bytes.NewReader(append(pageHdr, 1)), 0).nextPacket(); err == nil {
		t.Fatal("table de segments tronquee doit echouer")
	}
	pageHdr[26] = 1
	if _, err := newOggReader(bytes.NewReader(append(append([]byte(nil), pageHdr...), 5)), 0).nextPacket(); err == nil {
		t.Fatal("corps Ogg tronque doit echouer")
	}
	// Paquet segmente sur deux pages (255 octets puis reste) et paquets sautes.
	page := func(segs []byte, body []byte) []byte {
		h := make([]byte, 27)
		copy(h[0:4], "OggS")
		h[26] = byte(len(segs))
		out := make([]byte, 0, len(h)+len(segs)+len(body))
		out = append(out, h...)
		out = append(out, segs...)
		return append(out, body...)
	}
	stream := append(page([]byte{255}, bytes.Repeat([]byte{0xaa}, 255)), page([]byte{2, 0}, []byte{0xbb, 0xcc})...)
	r := newOggReader(bytes.NewReader(stream), 0)
	pkt, err := r.nextPacket()
	if err != nil || len(pkt) != 257 {
		t.Fatalf("paquet segmente = %d %v", len(pkt), err)
	}
	// Page au paquet vide : ignore et EOF ensuite.
	streamEmpty := page([]byte{0}, nil)
	if _, err := newOggReader(bytes.NewReader(streamEmpty), 0).nextPacket(); err == nil {
		t.Fatal("paquet Ogg vide doit aboutir a EOF")
	}
	// Paquets sautes : le premier est ignore, le suivant emis.
	stream3 := append(page([]byte{1}, []byte{0x41}), page([]byte{1}, []byte{0x42})...)
	if pkt, err := newOggReader(bytes.NewReader(stream3), 1).nextPacket(); err != nil || len(pkt) != 1 || pkt[0] != 0x42 {
		t.Fatalf("paquet apres skip = %x %v", pkt, err)
	}
	// Corps tronque apres un segment non terminee.
	if _, err := newOggReader(bytes.NewReader(append(page([]byte{5}, nil), make([]byte, 0)...)), 0).nextPacket(); err == nil {
		t.Fatal("corps Ogg manquant doit echouer")
	}
}

func TestCoverH264GuardAndFrames(t *testing.T) {
	cases := []struct {
		payload []byte
		want    h264PayloadClass
	}{
		{nil, h264ClassOther},
		{[]byte{0x85}, h264ClassOther},
		{[]byte{0x01}, h264ClassOther},
		{[]byte{0x65}, h264ClassKeyStart},
		{[]byte{0x67}, h264ClassParam},
		{[]byte{0x68}, h264ClassParam},
		{[]byte{0x61}, h264ClassOther},
		{[]byte{24, 0}, h264ClassOther},
		{[]byte{24, 0, 1, 0x67}, h264ClassParam},
		{[]byte{24, 0, 1, 0x65}, h264ClassKeyStart},
		{[]byte{24, 0, 1, 0x61}, h264ClassOther},
		{[]byte{24, 0, 1, 0x80}, h264ClassOther},
		{[]byte{24, 0, 5, 0x67}, h264ClassOther},
		{[]byte{24, 0, 2, 0x67}, h264ClassOther},
		{[]byte{24, 0}, h264ClassOther},
		{[]byte{28, 0}, h264ClassOther},
		{[]byte{28, 0x85, 1}, h264ClassKeyStart},
		{[]byte{28, 0x05, 1}, h264ClassKeyPart},
		{[]byte{28, 0x86, 1}, h264ClassParam},
		{[]byte{28, 0x06, 1}, h264ClassOther},
		{[]byte{28, 0x01, 1}, h264ClassOther},
		{[]byte{0x1f}, h264ClassOther},
	}
	for _, tc := range cases {
		if got := classifyH264Payload(tc.payload); got != tc.want {
			t.Fatalf("classify(%x)=%v attendu %v", tc.payload, got, tc.want)
		}
	}
	g := newH264ViewGuard()
	if !g.NeedsKeyframe() || g.Admit(nil) {
		t.Fatal("guard initial incorrect")
	}
	g.GapBefore(nil)
	g.GapBefore(&rtp.Packet{Header: rtp.Header{Timestamp: 10}})
	_ = g.Admit(&rtp.Packet{Header: rtp.Header{Timestamp: 10}, Payload: []byte{0x67}})
	if !g.NeedsKeyframe() {
		t.Fatal("SPS ne doit pas lever l'attente d'IDR")
	}
	key := &rtp.Packet{Header: rtp.Header{Timestamp: 10}, Payload: []byte{0x65}}
	if !g.Admit(key) || g.NeedsKeyframe() {
		t.Fatal("IDR doit etre admis")
	}
	// Gap dans la meme image : rejette jusqu'au marqueur.
	g.GapBefore(&rtp.Packet{Header: rtp.Header{Timestamp: 10}})
	if g.Admit(&rtp.Packet{Header: rtp.Header{Timestamp: 10}, Payload: []byte{0x65}}) {
		t.Fatal("paquet apres gap doit etre rejete")
	}
	if g.Admit(&rtp.Packet{Header: rtp.Header{Timestamp: 11, Marker: true}, Payload: []byte{0x65}}) {
		t.Fatal("marqueur de fin doit etre avale")
	}
	g.OnDepacketizeError(nil)
	g.OnDepacketizeError(&rtp.Packet{Marker: true})
	g.OnDepacketizeError(&rtp.Packet{Marker: false})
	if g.Admit(&rtp.Packet{Marker: true, Payload: []byte{0x65}}) {
		t.Fatal("paquet marqueur doit etre avale jusqu'au marqueur")
	}
	if !g.Admit(key) {
		t.Fatal("IDR apres erreur doit etre admis")
	}
	g.dropUntilMarker = true
	if g.Admit(&rtp.Packet{Marker: true, Payload: []byte{0x65}}) {
		t.Fatal("dropUntilMarker doit ignorer le paquet marqueur")
	}

	// readH264AccessUnits : plusieurs NAL, zeros internes, erreur d'emission.
	stream := []byte{0, 0, 1, 9, 0x10, 0, 0, 0, 1, 0x65, 0xaa, 0, 0, 1, 0x41, 0, 0, 0x01, 0x22, 0, 0, 0, 1, 9, 0x20, 0, 0, 1, 0x65, 0xbb}
	var aus [][]byte
	if err := readH264AccessUnits(bytes.NewReader(stream), func(au []byte) error {
		aus = append(aus, append([]byte(nil), au...))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(aus) != 2 || !bytes.Contains(aus[0], []byte{0x41}) || !bytes.Contains(aus[1], []byte{0xbb}) {
		t.Fatalf("access units = %x", aus)
	}
	emitErr := errors.New("stop")
	if err := readH264AccessUnits(bytes.NewReader(stream), func([]byte) error { return emitErr }); !errors.Is(err, emitErr) {
		t.Fatalf("erreur emit H264 = %v", err)
	}
	// Flux sans start code : aucun NAL.
	if err := readH264AccessUnits(strings.NewReader("abcdef"), func([]byte) error {
		t.Fatal("aucun NAL attendu")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Erreur de lecture non-EOF.
	if err := readH264AccessUnits(&failAfterReader{data: []byte{0, 0, 1, 0x65, 0xaa}, err: errors.New("boom")}, func([]byte) error { return nil }); err == nil {
		t.Fatal("erreur lecteur H264 doit remonter")
	}
}

func TestCoverFFmpegHelpersAndBMPErrors(t *testing.T) {
	args := videoInputArgs(CaptureSource{Kind: "screen", HideCursor: true}, 0)
	if !strings.Contains(strings.Join(args, " "), "-draw_mouse 0") || !strings.Contains(strings.Join(args, " "), "-framerate 30") {
		t.Fatalf("args screen = %v", args)
	}
	if args := videoInputArgs(CaptureSource{Kind: "window"}, 15); !strings.Contains(strings.Join(args, " "), "-i desktop") {
		t.Fatalf("window sans titre = %v", args)
	}
	if args := videoInputArgs(CaptureSource{Kind: "window", Title: "Mon jeu"}, 15); !strings.Contains(strings.Join(args, " "), "-i title=Mon jeu") {
		t.Fatalf("window titre = %v", args)
	}
	if args := videoInputArgs(CaptureSource{Kind: "monitor", Left: 10, Top: 20, Width: 640, Height: 480}, 15); !strings.Contains(strings.Join(args, " "), "-offset_x 10") {
		t.Fatalf("monitor = %v", args)
	}
	if args := videoInputArgs(CaptureSource{Kind: "monitor"}, 15); !strings.Contains(strings.Join(args, " "), "-i desktop") {
		t.Fatalf("monitor sans taille = %v", args)
	}
	if args := videoInputArgs(CaptureSource{Kind: "test"}, 15); !strings.Contains(strings.Join(args, " "), "testsrc2") {
		t.Fatalf("test = %v", args)
	}
	if args := videoInputArgs(CaptureSource{Kind: "inconnu"}, 15); !strings.Contains(strings.Join(args, " "), "-i desktop") {
		t.Fatalf("defaut = %v", args)
	}
	for _, tc := range []struct {
		in   string
		w, h int
		ok   bool
	}{
		{"720p", 1280, 720, true}, {"1080", 1920, 1080, true}, {"480", 854, 480, true},
		{"1440p", 2560, 1440, true}, {"2160", 3840, 2160, true},
		{"360p", 640, 360, true}, {"", 0, 0, false}, {"999", 0, 0, false},
	} {
		w, h, ok := streamspec.ResolutionDimensions(tc.in)
		if w != tc.w || h != tc.h || ok != tc.ok {
			t.Fatalf("ResolutionDimensions(%q)=%d,%d,%v", tc.in, w, h, ok)
		}
	}

	if _, err := decodeFrameBMP(bufio.NewReader(bytes.NewReader(nil)), nil, nil, nil); err == nil {
		t.Fatal("buffers nil doivent echouer")
	}
	rowBuf := make([]byte, 10)
	hdrBuf := new([bmpHeaderMax]byte)
	if _, err := decodeFrameBMP(bufio.NewReader(bytes.NewReader([]byte("XX"))), &rowBuf, hdrBuf, nil); err == nil {
		t.Fatal("mauvais magic doit echouer")
	}
	// DIB taille invalide, format invalide, offset invalide, donnees tronquees.
	build := func(dibSize uint32, w, h int32, bpp uint16, comp uint32, offBits uint32, extra []byte, img []byte) []byte {
		var b bytes.Buffer
		b.WriteString("BM")
		_ = binary.Write(&b, binary.LittleEndian, uint32(14+int(dibSize)+len(img)))
		_ = binary.Write(&b, binary.LittleEndian, uint32(0))
		_ = binary.Write(&b, binary.LittleEndian, offBits)
		dib := make([]byte, dibSize)
		if dibSize >= 40 {
			binary.LittleEndian.PutUint32(dib[0:4], dibSize)
			binary.LittleEndian.PutUint32(dib[4:8], uint32(w))
			binary.LittleEndian.PutUint32(dib[8:12], uint32(h))
			binary.LittleEndian.PutUint16(dib[12:14], 1)
			binary.LittleEndian.PutUint16(dib[14:16], bpp)
			binary.LittleEndian.PutUint32(dib[16:20], comp)
		}
		b.Write(dib)
		b.Write(extra)
		b.Write(img)
		return b.Bytes()
	}
	for name, data := range map[string][]byte{
		"dib court":   build(10, 2, 2, 32, 0, 24, nil, nil),
		"dib long":    build(3000, 2, 2, 32, 0, 3014, nil, nil),
		"largeur":     build(40, 0, 2, 32, 0, 54, nil, nil),
		"hauteur":     build(40, 2, 0, 32, 0, 54, nil, nil),
		"bpp":         build(40, 2, 2, 16, 0, 54, nil, nil),
		"compression": build(40, 2, 2, 32, 1, 54, nil, nil),
		"offset bas":  build(40, 2, 2, 32, 0, 10, nil, make([]byte, 16)),
		"offset haut": build(40, 2, 2, 32, 0, 2<<20, nil, make([]byte, 16)),
		"trop grand":  build(40, MaxFrameDimension+1, 2, 32, 0, 54, nil, nil),
		"pixels":      build(40, 2, 2, 32, 0, 54, nil, nil),
	} {
		if _, err := decodeFrameBMP(bufio.NewReader(bytes.NewReader(data)), &rowBuf, hdrBuf, nil); err == nil {
			t.Fatalf("%s: erreur attendue", name)
		}
	}
	// Saut de padding offset > header puis image 24 bits valide.
	pad := []byte{1, 2, 3, 4}
	img24 := []byte{1, 2, 3, 0, 0, 4, 5, 6, 0, 0, 7, 8, 9, 0, 0, 10}
	valid24 := build(40, 2, 2, 24, 0, 54+4, pad, img24)
	if _, err := decodeFrameBMP(bufio.NewReader(bytes.NewReader(valid24)), &rowBuf, hdrBuf, nil); err != nil {
		t.Fatalf("BMP 24 bits valide: %v", err)
	}
	// Erreur pendant le saut de padding.
	badPad := build(40, 2, 2, 32, 0, 60, []byte{1}, nil)
	if _, err := decodeFrameBMP(bufio.NewReader(bytes.NewReader(badPad)), &rowBuf, hdrBuf, &Frame{}); err == nil {
		t.Fatal("padding tronque doit echouer")
	}
	// Reutilisation de la Pix cible.
	rowBytes := buildTestBMP32(2, 2, false, [][][4]byte{{{1, 2, 3, 0}, {4, 5, 6, 0}}, {{7, 8, 9, 0}, {10, 11, 12, 0}}})
	dst := &Frame{W: 2, H: 2, Pix: make([]byte, 16)}
	if got, err := decodeFrameBMP(bufio.NewReader(bytes.NewReader(rowBytes)), &rowBuf, hdrBuf, dst); err != nil || got.Pix[0] != dst.Pix[0] {
		t.Fatalf("reutilisation Pix = %v %v", got, err)
	}

	if errString(nil) != "" || errString(errors.New("ligne1\nligne2")) != "ligne1" {
		t.Fatal("errString incorrect")
	}
}

func TestCoverEncoderExtras(t *testing.T) {
	for _, enc := range []string{"h264_nvenc", "h264_qsv", "h264_amf", "av1_nvenc", "av1_qsv", "av1_amf", "vp9_qsv"} {
		codec := "h264"
		if strings.HasPrefix(enc, "av1") {
			codec = "av1"
		} else if strings.HasPrefix(enc, "vp9") {
			codec = "vp9"
		}
		args := videoEncodeArgs(encoderPlan{Codec: codec, Encoder: enc}, CaptureSource{Kind: "test"}, 0, 0, "720p")
		if args == nil || !strings.Contains(strings.Join(args, " "), "-c:v "+enc) {
			t.Fatalf("args %s = %v", enc, args)
		}
	}
	if videoEncodeArgs(encoderPlan{Codec: "inconnu", Encoder: "libvpx"}, CaptureSource{Kind: "test"}, 1, 30, "") != nil {
		t.Fatal("codec inconnu doit retourner nil")
	}
	if videoEncodeArgs(encoderPlan{Codec: "vp8", Encoder: "inconnu"}, CaptureSource{Kind: "test"}, 1, 30, "") != nil {
		t.Fatal("encodeur inconnu doit retourner nil")
	}
	if _, err := startVideoEncode(context.Background(), "ffmpeg", encoderPlan{Codec: "vp8", Encoder: "inconnu"}, CaptureSource{Kind: "test"}, 1, ""); err == nil {
		t.Fatal("startVideoEncode encodeur inconnu doit echouer")
	}

	helperExe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ivf")
	cp, err := startVideoEncode(context.Background(), helperExe, encoderPlan{Codec: "vp8", Encoder: "libvpx"}, CaptureSource{Kind: "test"}, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	cp.stop()
	if checkHardwareEncoder(filepath.Join(t.TempDir(), "absent.exe"), "vp8", "libvpx") {
		t.Fatal("checkHardwareEncoder sans ffmpeg doit renvoyer false")
	}
	if !checkHardwareEncoder(helperExe, "vp8", "libvpx") {
		t.Fatal("checkHardwareEncoder helper IVF doit renvoyer true")
	}
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-h264")
	if !checkHardwareEncoder(helperExe, "h264", "h264_nvenc") {
		t.Fatal("checkHardwareEncoder helper H264 doit renvoyer true")
	}

	calls := 0
	check := func(string, string, string) bool { calls++; return true }
	ffKey := filepath.Join(t.TempDir(), "ff-probe")
	if !checkHardwareEncoderCached(ffKey, "vp8", "vp8_enc", check) || !checkHardwareEncoderCached(ffKey, "VP8", "vp8_enc", check) {
		t.Fatal("cache single-flight doit renvoyer true")
	}
	if calls != 1 {
		t.Fatalf("checkHardwareEncoderCached appels = %d", calls)
	}
	if got := verifiedHardwareEncoderWithCheck(ffKey, "vp8", map[string]bool{"absent": true}, func(string, string, string) bool { return true }); got != "" {
		t.Fatalf("encodeur non disponible = %q", got)
	}
	if got := resolveEncoderPlanWithCheck("vp8", false, ffKey, func(string) map[string]bool { return nil }, check); got.Hardware || got.Encoder != "libvpx" {
		t.Fatalf("plan sans materiel = %+v", got)
	}
	avail := func(string) map[string]bool {
		return map[string]bool{"h264_nvenc": true, "av1_av1": true, "h264_qsv": true}
	}
	support := buildHardwareSupport(ffKey, avail(ffKey), func(_ string, codec, enc string) bool { return codec == "h264" && enc == "h264_nvenc" })
	if support["h264"] != "h264_nvenc" {
		t.Fatalf("buildHardwareSupport = %+v", support)
	}
	ffKey2 := filepath.Join(t.TempDir(), "ff-probe2")
	startHardwareCodecCheckWith(ffKey2, avail, func(_ string, codec, enc string) bool { return codec == "vp8" && enc == "vp8" })
	startHardwareCodecCheckWith(ffKey2, avail, func(string, string, string) bool { return false })
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if _, pending := HardwareCodecSnapshot(ffKey2); !pending {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if got, pending := HardwareCodecSnapshot(ffKey2); pending || got["h264"] != "" {
		t.Fatalf("snapshot hardware = %v pending=%v", got, pending)
	}
	if _, pending := HardwareCodecSnapshot("inconnu"); !pending {
		t.Fatal("snapshot inconnu doit etre pending")
	}
	startHardwareCodecCheckWith("", avail, func(string, string, string) bool { return true })
	if got, pending := HardwareCodecSnapshot(""); pending || got["h264"] != "" {
		t.Fatalf("snapshot vide = %v pending=%v", got, pending)
	}
	StartHardwareCodecCheck("")
	if _, ok := emptyHardwareSupport()["h264"]; !ok {
		t.Fatal("emptyHardwareSupport incomplete")
	}
}
