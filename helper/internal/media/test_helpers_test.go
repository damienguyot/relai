package media

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

func setManagerFFmpeg(m *Manager, path string) {
	m.ffOnce.Do(func() {})
	m.ffmpeg = path
}

type noticeHandler struct{ ch chan string }

func (h noticeHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h noticeHandler) Handle(_ context.Context, r slog.Record) error {
	select {
	case h.ch <- r.Message:
	default:
	}
	return nil
}
func (h noticeHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h noticeHandler) WithGroup(string) slog.Handler      { return h }

func newNoticeLogger() (*slog.Logger, chan string) {
	ch := make(chan string, 64)
	return slog.New(noticeHandler{ch: ch}), ch
}

func newTestPubSession(t *testing.T, codec string) *pubSession {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	info := videoCodecInfoFor(codec)
	vt, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: info.Mime, ClockRate: 90000, SDPFmtpLine: info.Fmtp}, "video", "relai")
	if err != nil {
		t.Fatal(err)
	}
	at, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: opusFmtp}, "audio", "relai")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cancel)
	return &pubSession{
		ctx: ctx, cancel: cancel, name: "test", codec: codec,
		encoder:    encoderPlan{Codec: codec, Encoder: info.SoftwareEncoder},
		videoTrack: vt, audioTrack: at,
		peers: map[string]*pubPeer{}, pending: map[string]*pubPeer{},
	}
}

func newTestViewSession(id string) *viewSession {
	ctx, cancel := context.WithCancel(context.Background())
	return &viewSession{id: id, ctx: ctx, cancel: cancel, metrics: newViewMetrics()}
}

type fakeRTPTrack struct {
	codec       webrtc.RTPCodecParameters
	ssrc        webrtc.SSRC
	steps       []func() (*rtp.Packet, interceptor.Attributes, error)
	deadlineErr error
	mu          sync.Mutex
	idx         int
}

func (f *fakeRTPTrack) SetReadDeadline(time.Time) error { return f.deadlineErr }
func (f *fakeRTPTrack) Codec() webrtc.RTPCodecParameters {
	return f.codec
}
func (f *fakeRTPTrack) SSRC() webrtc.SSRC { return f.ssrc }
func (f *fakeRTPTrack) ReadRTP() (*rtp.Packet, interceptor.Attributes, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.idx >= len(f.steps) {
		return nil, nil, io.EOF
	}
	step := f.steps[f.idx]
	f.idx++
	return step()
}
