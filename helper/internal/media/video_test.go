package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// requireBMP32Header verifie que le decodeur ffmpeg produit bien un BMP 32 bits
// (option -pix_fmt bgra), condition du chemin rapide de visionnage. Retourne un
// bufio.Reader positionne au debut du BMP (Peek ne consomme rien).
func requireBMP32Header(t *testing.T, r io.Reader) *bufio.Reader {
	t.Helper()
	raw := bufio.NewReaderSize(r, 4096)
	hdr, err := raw.Peek(30)
	if err != nil {
		t.Fatalf("en-tete BMP: %v", err)
	}
	if hdr[0] != 'B' || hdr[1] != 'M' {
		t.Fatalf("magic BMP invalide: %x", hdr[0:2])
	}
	if bpp := binary.LittleEndian.Uint16(hdr[28:30]); bpp != 32 {
		t.Fatalf("BMP decodeur bpp=%d, attendu 32 (-pix_fmt bgra)", bpp)
	}
	return raw
}

func TestReadIVFFrames(t *testing.T) {
	build := func(frames [][]byte) []byte {
		var b bytes.Buffer
		head := make([]byte, 32)
		copy(head, "DKIF")
		b.Write(head)
		for _, f := range frames {
			var hdr [12]byte
			binary.LittleEndian.PutUint32(hdr[0:4], uint32(len(f))) //nolint:gosec // conversion de valeur de fixture de test bornee
			b.Write(hdr[:])
			b.Write(f)
		}
		return b.Bytes()
	}
	in := build([][]byte{{1, 2, 3}, {4, 5}, {6}})
	var got [][]byte
	err := readIVFFrames(bytes.NewReader(in), func(f []byte) error {
		got = append(got, append([]byte(nil), f...))
		return nil
	})
	if err != nil {
		t.Fatalf("readIVFFrames: %v", err)
	}
	if len(got) != 3 || !bytes.Equal(got[0], []byte{1, 2, 3}) || !bytes.Equal(got[2], []byte{6}) {
		t.Fatalf("frames = %v", got)
	}

	// Tronque apres une image complete : pas d'erreur, image partielle ignoree.
	truncated := build([][]byte{{9, 9, 9}, {8, 8}})
	truncated = truncated[:len(truncated)-1]
	count := 0
	if err := readIVFFrames(bytes.NewReader(truncated), func(f []byte) error { count++; return nil }); err != nil {
		t.Fatalf("tronque: %v", err)
	}
	if count != 1 {
		t.Fatalf("images tronquees = %d, attendu 1", count)
	}

	for name, data := range map[string][]byte{
		"magic":  append([]byte("XXXX"), make([]byte, 60)...),
		"zero":   append(append([]byte("DKIF"), make([]byte, 28)...), append([]byte{0, 0, 0, 0}, make([]byte, 8)...)...),
		"trop":   append(append([]byte("DKIF"), make([]byte, 28)...), append([]byte{0, 0, 0, 0xff}, make([]byte, 8)...)...),
		"courte": []byte("DKIF"),
	} {
		err := readIVFFrames(bytes.NewReader(data), func([]byte) error { return nil })
		if err == nil {
			t.Fatalf("%s: erreur attendue", name)
		}
	}
}

func TestVideoEncodeDecodeRoundTrip(t *testing.T) {
	t.Parallel()
	ff := ffmpegForTest(t)
	for _, codec := range []string{"vp8", "vp9", "av1", "h264"} {
		t.Run(codec, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			plan := resolveEncoderPlan(codec, false, ff)
			enc, err := startVideoEncode(ctx, ff, plan, CaptureSource{Kind: "test"})
			if err != nil {
				t.Fatalf("startVideoEncode: %v", err)
			}
			defer enc.stop()
			stop := errors.New("stop")
			var frames [][]byte
			err = readVideoFrames(enc.stdout, codec, func(f []byte) error {
				if len(f) == 0 {
					return errors.New("image vide")
				}
				frames = append(frames, append([]byte(nil), f...))
				if len(frames) >= 6 {
					return stop
				}
				return nil
			})
			if err != nil && !errors.Is(err, stop) {
				t.Fatalf("readVideoFrames: %v (stderr=%s)", err, enc.stderrString())
			}
			if len(frames) < 6 {
				t.Fatalf("images encodees = %d, attendu >= 6", len(frames))
			}
			enc.stop()

			var buf bytes.Buffer
			if codec == "h264" {
				for _, f := range frames {
					buf.Write(f)
				}
				dec, err := startH264Decode(context.Background(), ff)
				if err != nil {
					t.Fatalf("startH264Decode: %v", err)
				}
				defer dec.stop()
				go func() {
					_, _ = dec.stdin.Write(buf.Bytes())
					_ = dec.stdin.Close()
				}()
				raw := requireBMP32Header(t, dec.stdout)
				f, err := newBMPReader(raw).next()
				if err != nil {
					t.Fatalf("decode BMP H264: %v (stderr=%s)", err, dec.stderrString())
				}
				if f.W != 640 || f.H != 360 {
					t.Fatalf("dimensions decodees = %dx%d, attendu 640x360", f.W, f.H)
				}
				return
			}
			iw := newIVFWriter(&buf, videoCodecs[codec].FourCC)
			for _, f := range frames {
				if err := iw.WriteFrame(f); err != nil {
					t.Fatalf("ivf write: %v", err)
				}
			}
			if got := string(buf.Bytes()[8:12]); got != videoCodecs[codec].FourCC {
				t.Fatalf("fourcc = %q, attendu %q", got, videoCodecs[codec].FourCC)
			}

			dec, err := startIVFDecode(context.Background(), ff)
			if err != nil {
				t.Fatalf("startIVFDecode: %v", err)
			}
			defer dec.stop()
			go func() {
				_, _ = dec.stdin.Write(buf.Bytes())
				_ = dec.stdin.Close()
			}()
			raw := requireBMP32Header(t, dec.stdout)
			br := newBMPReader(raw)
			f, err := br.next()
			if err != nil {
				t.Fatalf("decode BMP: %v (stderr=%s)", err, dec.stderrString())
			}
			if f.W != 640 || f.H != 360 {
				t.Fatalf("dimensions decodees = %dx%d, attendu 640x360", f.W, f.H)
			}
		})
	}
}

func TestPublishOfferUsesInteropCodecs(t *testing.T) {
	cases := []struct {
		codec    string
		want     []string
		unwanted []string
	}{
		{"vp8", []string{"a=rtpmap:96 VP8/90000"}, []string{"H264", "a=cryptex"}},
		{"vp9", []string{"a=rtpmap:98 VP9/90000", "profile-id=0"}, []string{"H264", "a=cryptex"}},
		{"av1", []string{"a=rtpmap:39 AV1/90000", "level-idx=5;profile=0;tier=0"}, []string{"H264", "a=cryptex"}},
		{"h264", []string{"a=rtpmap:102 H264/90000", "profile-level-id=640c1f", "packetization-mode=1"}, []string{"a=cryptex"}},
	}
	for _, tc := range cases {
		t.Run(tc.codec, func(t *testing.T) {
			m := New(Options{Logger: discardLogger(), NoNetwork: true})
			pc, err := m.newPublishPC(tc.codec)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = pc.Close() }()
			info := videoCodecInfoFor(tc.codec)
			vt, _ := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: info.Mime, ClockRate: 90000, SDPFmtpLine: info.Fmtp}, "video", "relai")
			at, _ := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: opusFmtp}, "audio", "relai")
			if _, err := pc.AddTrack(vt); err != nil {
				t.Fatal(err)
			}
			if _, err := pc.AddTrack(at); err != nil {
				t.Fatal(err)
			}
			offer, err := pc.CreateOffer(nil)
			if err != nil {
				t.Fatal(err)
			}
			// Pas de SetLocalDescription/gather : le test ne doit ouvrir aucun
			// socket UDP (evite les invites de securite Windows/UAC).
			sdp := offer.SDP
			for _, want := range append([]string{"m=video 9", "m=audio 9", "opus/48000/2"}, tc.want...) {
				if !strings.Contains(sdp, want) {
					t.Fatalf("offre publieur sans %q:\n%s", want, sdp)
				}
			}
			for _, unwanted := range tc.unwanted {
				if strings.Contains(sdp, unwanted) {
					t.Fatalf("offre publieur contient %q:\n%s", unwanted, sdp)
				}
			}
		})
	}
}

func TestViewAnswerAcceptsOfficialOffer(t *testing.T) {
	offerBytes, err := os.ReadFile("testdata/official_offer.sdp")
	if err != nil {
		t.Fatal(err)
	}
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	pc, err := m.newViewPC()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pc.Close() }()
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: string(offerBytes)}); err != nil {
		t.Fatalf("offre officielle refusee: %v", err)
	}
	ans, err := pc.CreateAnswer(&webrtc.AnswerOptions{OfferAnswerOptions: webrtc.OfferAnswerOptions{ICETricklingSupported: true}})
	if err != nil {
		t.Fatal(err)
	}
	// Pas de gather ICE : aucun socket n'est ouvert pendant les tests.
	sdp := ans.SDP
	videoLine := ""
	for _, line := range strings.Split(sdp, "\r\n") {
		if strings.HasPrefix(line, "m=video ") {
			videoLine = line
			break
		}
	}
	if !strings.HasPrefix(videoLine, "m=video 9 UDP/TLS/RTP/SAVPF ") {
		t.Fatalf("ligne m=video absente ou invalide: %q", videoLine)
	}
	payloads := map[string]bool{}
	for _, pt := range strings.Fields(strings.TrimPrefix(videoLine, "m=video 9 UDP/TLS/RTP/SAVPF ")) {
		payloads[pt] = true
	}
	for _, pt := range []string{"102", "98", "39", "96", "103", "99", "40", "97"} {
		if !payloads[pt] {
			t.Fatalf("payload %s absent de m=video: %q", pt, videoLine)
		}
	}
	for _, want := range []string{
		"a=rtpmap:102 H264/90000",
		"profile-level-id=640c1f",
		"a=rtcp-fb:102 nack",
		"a=rtcp-fb:102 nack pli",
		"a=rtpmap:96 VP8/90000",
		"a=rtpmap:98 VP9/90000",
		"a=rtpmap:39 AV1/90000",
		"a=rtpmap:103 rtx/90000",
		"a=fmtp:103 apt=102",
		"a=rtpmap:97 rtx/90000",
		"a=rtpmap:99 rtx/90000",
		"a=rtpmap:40 rtx/90000",
		"a=recvonly",
		"a=rtpmap:111 opus/48000/2",
	} {
		if !strings.Contains(sdp, want) {
			t.Fatalf("reponse visionnage sans %q:\n%s", want, sdp)
		}
	}
	if strings.Contains(sdp, "m=video 0") {
		t.Fatalf("video refusee dans la reponse:\n%s", sdp)
	}
	if strings.Contains(sdp, "a=cryptex") {
		t.Fatalf("reponse visionnage contient cryptex:\n%s", sdp)
	}
}

func TestIVFAssemblerRoundTrip(t *testing.T) {
	t.Parallel()
	ff := ffmpegForTest(t)
	for _, codec := range []string{"vp8", "vp9", "av1"} {
		t.Run(codec, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			enc, err := startVideoEncode(ctx, ff, resolveEncoderPlan(codec, false, ff), CaptureSource{Kind: "test"})
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			defer enc.stop()
			var frames [][]byte
			stop := errors.New("stop")
			err = readIVFFrames(enc.stdout, func(f []byte) error {
				frames = append(frames, append([]byte(nil), f...))
				if len(frames) >= 6 {
					return stop
				}
				return nil
			})
			if err != nil && !errors.Is(err, stop) {
				t.Fatalf("read frames: %v (stderr=%s)", err, enc.stderrString())
			}
			enc.stop()
			if len(frames) < 6 {
				t.Fatalf("frames = %d", len(frames))
			}

			var payloader interface {
				Payload(mtu uint16, payload []byte) [][]byte
			}
			var depack rtpDepacketizer
			switch codec {
			case "vp9":
				payloader, depack = &codecs.VP9Payloader{}, &boundedVP9Depacketizer{}
			case "av1":
				payloader, depack = &codecs.AV1Payloader{}, &boundedAV1Depacketizer{}
			default:
				payloader, depack = &codecs.VP8Payloader{}, &codecs.VP8Packet{}
			}

			var ivf bytes.Buffer
			asm := newIVFFrameAssembler(depack, &ivf, videoCodecs[codec].FourCC)
			for _, frame := range frames {
				pkts := payloader.Payload(1200, frame)
				if len(pkts) == 0 {
					t.Fatalf("payloader n'a produit aucun paquet")
				}
				for i, p := range pkts {
					if err := asm.Push(p, i == len(pkts)-1); err != nil {
						t.Fatalf("assembler: %v", err)
					}
				}
			}

			dec, err := startIVFDecode(context.Background(), ff)
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			defer dec.stop()
			go func() {
				_, _ = dec.stdin.Write(ivf.Bytes())
				_ = dec.stdin.Close()
			}()
			f, err := newBMPReader(dec.stdout).next()
			if err != nil {
				t.Fatalf("BMP: %v (stderr=%s)", err, dec.stderrString())
			}
			if f.W != 640 || f.H != 360 {
				t.Fatalf("dims = %dx%d, attendu 640x360", f.W, f.H)
			}
		})
	}
}
