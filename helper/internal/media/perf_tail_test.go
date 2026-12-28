//go:build !race

package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/pion/rtp"

	"relai/helper/internal/perftest"
)

func bmp1080p32BenchData() []byte {
	return benchmarkBMPBytes(1920, 1080, 32)
}

func logTail(t *testing.T, name string, s perftest.Stats) {
	t.Helper()
	t.Log(s.Line(name))
}

func TestPerfTailVideoDecode(t *testing.T) {
	data := bmp1080p32BenchData()
	src := &benchBytesReader{}
	br := bufio.NewReaderSize(src, 1<<20)
	var row []byte
	var hdr [bmpHeaderMax]byte
	var dst Frame
	decode := func() error {
		src.Reset(data)
		br.Reset(src)
		_, err := decodeFrameBMP(br, &row, &hdr, &dst)
		return err
	}
	if err := decode(); err != nil {
		t.Fatal(err)
	}
	s, err := perftest.Measure(400, decode)
	if err != nil {
		t.Fatal(err)
	}
	logTail(t, "video_bmp_decode_1080p32_reuse", s)
	if s.P99 > 10*time.Millisecond {
		t.Fatalf("P99 decode BMP 1080p32 = %v, porte <= 10ms", s.P99)
	}
}

func TestPerfTailAudio(t *testing.T) {
	pkt := make([]byte, 120)
	for i := range pkt {
		pkt[i] = byte(i * 7)
	}
	ow := newOggWriter(io.Discard)
	granule := uint64(0)
	s, err := perftest.MeasureBatched(300, 100, func() error {
		granule += 960
		return ow.writePage(0, granule, pkt)
	})
	if err != nil {
		t.Fatal(err)
	}
	logTail(t, "audio_ogg_write_page", s)

	data := oggBenchData(1, 120)
	src := &benchBytesReader{}
	o := newOggReader(src, 0)
	s, err = perftest.MeasureBatched(300, 100, func() error {
		src.Reset(data)
		o.r.Reset(src)
		o.partial = nil
		o.packets = nil
		o.skipped = 0
		pkt, err := o.nextPacket()
		if err != nil {
			return err
		}
		benchAudioPkt = pkt
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	logTail(t, "audio_ogg_read_packet", s)

	buf := make([]byte, 3840)
	for i := range buf {
		buf[i] = byte(i)
	}
	s, err = perftest.MeasureBatched(300, 50, func() error {
		applyGain(buf, 55)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	logTail(t, "audio_apply_gain_pcm3840", s)
}

func TestPerfTailFFmpegAudio(t *testing.T) {
	ff := ffmpegForTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const frames = 24000 // 0,5 s stereo 48 kHz
	pcm := make([]byte, frames*4)
	for i := range frames {
		v := int16(6000)
		if i%48 < 24 {
			v = -6000
		}
		binary.LittleEndian.PutUint16(pcm[i*4:], uint16(v))   //nolint:gosec // conversion de valeur de fixture de test bornee
		binary.LittleEndian.PutUint16(pcm[i*4+2:], uint16(v)) //nolint:gosec // conversion de valeur de fixture de test bornee
	}
	enc, err := startOpusEncode(ctx, ff, 96)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, _ = enc.stdin.Write(pcm)
		_ = enc.stdin.Close()
	}()
	or := newOggReader(enc.stdout, 2)
	var packets [][]byte
	var intervals []time.Duration
	prev := uint64(0)
	for {
		pkt, err := or.nextPacket()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		now := perftest.Now()
		if len(packets) > 0 {
			intervals = append(intervals, perftest.Between(prev, now))
		}
		prev = now
		packets = append(packets, pkt)
	}
	enc.stop()
	if len(packets) < 10 {
		t.Fatalf("paquets Opus = %d", len(packets))
	}
	logTail(t, "ffmpeg_opus_encode_interpacket", perftest.Compute(intervals))

	dec, err := startOpusDecode(ctx, ff)
	if err != nil {
		t.Fatal(err)
	}
	defer dec.stop()
	writeErr := writeOggOpusAsync(dec, packets)
	startDec := perftest.Now()
	out, err := io.ReadAll(dec.stdout)
	elapsed := perftest.Since(startDec)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-writeErr; err != nil {
		t.Fatal(err)
	}
	if len(out) < 48000 {
		t.Fatalf("PCM decode = %d octets", len(out))
	}
	perPacket := elapsed / time.Duration(len(packets))
	logTail(t, "ffmpeg_opus_decode_per_packet", perftest.Compute([]time.Duration{perPacket}))
}

func collectEncodedForTail(ff, codec string, n int) (stream []byte, annexB bool, err error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	plan := resolveEncoderPlan(codec, false, ff)
	enc, err := startVideoEncode(ctx, ff, plan, CaptureSource{Kind: "test"})
	if err != nil {
		return nil, false, err
	}
	defer enc.stop()
	stop := errors.New("stop")
	var frames [][]byte
	err = readVideoFrames(enc.stdout, codec, func(f []byte) error {
		frames = append(frames, append([]byte(nil), f...))
		if len(frames) >= n {
			return stop
		}
		return nil
	})
	if err != nil && !errors.Is(err, stop) {
		return nil, false, err
	}
	if len(frames) < n {
		return nil, false, fmt.Errorf("%s: %d images encodees, attendu %d", codec, len(frames), n)
	}
	enc.stop()
	if videoCodecs[codec].AnnexB {
		var buf bytes.Buffer
		for _, f := range frames {
			buf.Write(f)
		}
		return buf.Bytes(), true, nil
	}
	var buf bytes.Buffer
	iw := newIVFWriter(&buf, videoCodecs[codec].FourCC)
	for _, f := range frames {
		if err := iw.WriteFrame(f); err != nil {
			return nil, false, err
		}
	}
	return buf.Bytes(), false, nil
}

func measureFFmpegDecodeTail(t *testing.T, ff, codec string, frames int, stream []byte, annexB bool) {
	t.Helper()
	spawnStart := perftest.Now()
	startAll := spawnStart
	var dec *childProc
	var err error
	if annexB {
		dec, err = startH264Decode(context.Background(), ff)
	} else {
		dec, err = startIVFDecode(context.Background(), ff)
	}
	if err != nil {
		t.Fatal(err)
	}
	spawnDur := perftest.Since(spawnStart)
	defer dec.stop()
	go func() {
		_, _ = dec.stdin.Write(stream)
		_ = dec.stdin.Close()
	}()
	br := newBMPReader(dec.stdout)
	var dst Frame
	intervals := make([]time.Duration, 0, frames-1)
	var startup time.Duration
	prev := uint64(0)
	for i := range frames {
		if _, err := br.nextInto(&dst); err != nil {
			t.Fatalf("%s: image %d: %v", codec, i, err)
		}
		now := perftest.Now()
		if i == 0 {
			startup = perftest.Since(startAll)
		} else {
			intervals = append(intervals, perftest.Between(prev, now))
		}
		prev = now
	}
	logTail(t, "ffmpeg_"+codec+"_decode_spawn_360p", perftest.Compute([]time.Duration{spawnDur}))
	logTail(t, "ffmpeg_"+codec+"_decode_first_frame_360p", perftest.Compute([]time.Duration{startup}))
	s := perftest.Compute(intervals)
	logTail(t, "ffmpeg_"+codec+"_decode_interframe_360p", s)
	if s.P99 > 200*time.Millisecond {
		t.Fatalf("%s: P99 inter-image = %v, porte <= 200ms", codec, s.P99)
	}
}

func TestPerfTailRTPReceive(t *testing.T) {
	single := h264SingleNALPayload()
	var d boundedH264Depacketizer
	s, err := perftest.MeasureBatched(300, 100, func() error {
		out, err := d.Unmarshal(single)
		if err != nil {
			return err
		}
		benchSinkNAL = out
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	logTail(t, "rtp_h264_single_nal", s)
	if s.P99 > 50*time.Microsecond {
		t.Fatalf("P99 depaquetage NAL simple = %v, porte <= 50us", s.P99)
	}

	frags := h264FUA3Payloads()
	var df boundedH264Depacketizer
	s, err = perftest.MeasureBatched(300, 50, func() error {
		for _, frag := range frags {
			out, err := df.Unmarshal(frag)
			if err != nil {
				return err
			}
			benchSinkNAL = out
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	logTail(t, "rtp_h264_fua_3fragments", s)
	if s.P99 > 50*time.Microsecond {
		t.Fatalf("P99 depaquetage FU-A = %v, porte <= 50us", s.P99)
	}

	pkt := &rtp.Packet{Header: rtp.Header{Version: 2}, Payload: make([]byte, 1100)}
	reorder := newRTPReorderBuffer(viewRTPReorderPackets, viewRTPReorderBytes, viewRTPReorderDelay)
	ready := make([]orderedVideoPacket, 0, 4)
	metrics := newViewMetricsAt(time.Unix(1000, 0))
	now := time.Unix(1000, 0)
	seq := 0
	s, err = perftest.MeasureBatched(300, 100, func() error {
		seq++
		pkt.SequenceNumber = uint16(seq) //nolint:gosec // conversion de valeur de fixture de test bornee
		ready = reorder.PushInto(pkt, now, ready[:0])
		metrics.OnPacketWithLost(now, len(pkt.Payload), false, reorder.Lost())
		if len(ready) != 1 {
			return errors.New("paquet non livre")
		}
		benchSinkOrderedPacket = ready[0]
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	logTail(t, "rtp_reorder_metrics_per_packet", s)
	if s.P99 > 50*time.Microsecond {
		t.Fatalf("P99 reorder+metriques = %v, porte <= 50us", s.P99)
	}
}

func TestPerfTailFFmpegDecode(t *testing.T) {
	ff := ffmpegForTest(t)
	// Prepare les deux flux encodes en parallele (hors fenetre de mesure) pour
	// ne pas payer deux fois le spawn de l'encodeur ; les decodages restent
	// mesures sequentiellement et isoles.
	type fixture struct {
		codec  string
		stream []byte
		annexB bool
		err    error
	}
	ready := make(chan fixture, 2)
	const frames = 40
	for _, codec := range []string{"h264", "vp8"} {
		go func() {
			stream, annexB, err := collectEncodedForTail(ff, codec, frames)
			ready <- fixture{codec: codec, stream: stream, annexB: annexB, err: err}
		}()
	}
	fixtures := map[string]fixture{}
	for range 2 {
		f := <-ready
		if f.err != nil {
			t.Fatal(f.err)
		}
		fixtures[f.codec] = f
	}
	measureFFmpegDecodeTail(t, ff, "h264", frames, fixtures["h264"].stream, fixtures["h264"].annexB)
	measureFFmpegDecodeTail(t, ff, "vp8", frames, fixtures["vp8"].stream, fixtures["vp8"].annexB)
}
