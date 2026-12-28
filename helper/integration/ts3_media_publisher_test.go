//go:build ts3e2e

package integration

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

// ts6PionPublisher publie un flux TS6 depuis un client teamspeak-go et repond
// aux demandes de visionnage avec une piste VP8 Pion alimentee par des images
// generees par ffmpeg.
type ts6PionPublisher struct {
	ctx       context.Context
	pub       *stream.Published
	frames    [][]byte
	audio     [][]byte
	accepted  atomic.Int32
	connected atomic.Int32
	closeOnce sync.Once
	mu        sync.Mutex
	pcs       []*webrtc.PeerConnection
	errs      []string
}

func generateVP8IVFFrames(t *testing.T, ffmpegPath string) [][]byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpegPath, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30",
		"-t", "4", "-c:v", "libvpx", "-b:v", "800k", "-g", "10", "-keyint_min", "10",
		"-pix_fmt", "yuv420p", "-f", "ivf", "pipe:1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("generation des trames VP8 de test: %v (stderr=%s)", err, stderr.String())
	}
	frames, err := parseIVFFrames(out)
	if err != nil {
		t.Fatalf("lecture IVF de test: %v", err)
	}
	if len(frames) < 10 {
		t.Fatalf("trop peu de trames VP8 generees: %d", len(frames))
	}
	if frames[0][0]&0x01 != 0 {
		t.Fatal("la premiere trame VP8 generee n'est pas une image cle")
	}
	return frames
}

func parseIVFFrames(data []byte) ([][]byte, error) {
	if len(data) < 32 || string(data[0:4]) != "DKIF" {
		return nil, errors.New("en-tete IVF invalide")
	}
	frames := make([][]byte, 0, 64)
	pos := 32
	for pos+12 <= len(data) {
		n := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
		pos += 12
		if n <= 0 || pos+n > len(data) {
			return nil, fmt.Errorf("trame IVF invalide (taille=%d reste=%d)", n, len(data)-pos)
		}
		frames = append(frames, append([]byte(nil), data[pos:pos+n]...))
		pos += n
	}
	if pos != len(data) {
		return nil, errors.New("donnees IVF en trop")
	}
	return frames, nil
}

func startTS6PionPublisher(t *testing.T, ctx context.Context, st *stream.Streams, name string, frames [][]byte) *ts6PionPublisher {
	t.Helper()
	return startTS6PionPublisherWithAudio(t, ctx, st, name, frames, nil)
}

func startTS6PionPublisherWithAudio(t *testing.T, ctx context.Context, st *stream.Streams, name string, frames, audioPackets [][]byte) *ts6PionPublisher {
	t.Helper()
	pub, err := st.Publish(ctx, stream.PublishOptions{Name: name, Audio: len(audioPackets) > 0})
	if err != nil {
		t.Fatalf("publication TS6 %q: %v", name, err)
	}
	p := &ts6PionPublisher{ctx: ctx, pub: pub, frames: frames, audio: audioPackets}
	pub.OnRequest(p.handleRequest)
	t.Cleanup(p.close)
	return p
}

func (p *ts6PionPublisher) handleRequest(req *stream.JoinRequest) {
	go func() {
		if err := p.acceptViewer(req); err != nil {
			p.recordError(err)
		}
	}()
}

type pionPublisherPeer struct {
	pc    *webrtc.PeerConnection
	video *webrtc.TrackLocalStaticSample
	audio *webrtc.TrackLocalStaticSample
	offer string
}

func (p *ts6PionPublisher) acceptViewer(req *stream.JoinRequest) error {
	peer, err := newPionPublisherPeer(&p.connected, len(p.audio) > 0)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.pcs = append(p.pcs, peer.pc)
	p.mu.Unlock()
	acceptCtx, cancel := context.WithTimeout(p.ctx, 10*time.Second)
	defer cancel()
	viewer, err := req.Accept(acceptCtx, peer.offer, stream.AcceptOptions{Message: "relai-e2e"})
	if err != nil {
		_ = peer.pc.Close()
		return fmt.Errorf("acceptation spectateur: %w", err)
	}
	viewer.OnAnswer(func(sdp string) {
		go func() {
			if err := peer.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdp}); err != nil {
				p.recordError(fmt.Errorf("answer Pion: %w", err))
			}
		}()
	})
	viewer.OnCandidate(func(c stream.IceCandidate) {
		go func() {
			_ = peer.pc.AddICECandidate(webrtc.ICECandidateInit{
				Candidate: c.Candidate, SDPMid: c.SDPMid, SDPMLineIndex: c.SDPMLineIndex,
			})
		}()
	})
	p.accepted.Add(1)
	go p.writeFrames(peer.pc, peer.video)
	if peer.audio != nil {
		go p.writeAudio(peer.pc, peer.audio)
	}
	return nil
}

func newPionPublisherPeer(connected *atomic.Int32, withAudio bool) (*pionPublisherPeer, error) {
	se := webrtc.SettingEngine{}
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))
	pc, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, fmt.Errorf("PeerConnection publieur: %w", err)
	}
	peer := &pionPublisherPeer{pc: pc}
	video, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeVP8, ClockRate: 90000,
	}, "video", "ts6-e2e")
	if err != nil {
		_ = pc.Close()
		return nil, fmt.Errorf("piste VP8: %w", err)
	}
	if _, err := pc.AddTrack(video); err != nil {
		_ = pc.Close()
		return nil, fmt.Errorf("ajout piste VP8: %w", err)
	}
	peer.video = video
	if withAudio {
		audio, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{
			MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: "minptime=10;useinbandfec=1",
		}, "audio", "ts6-e2e")
		if err != nil {
			_ = pc.Close()
			return nil, fmt.Errorf("piste Opus: %w", err)
		}
		if _, err := pc.AddTrack(audio); err != nil {
			_ = pc.Close()
			return nil, fmt.Errorf("ajout piste Opus: %w", err)
		}
		peer.audio = audio
	}
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		if st == webrtc.PeerConnectionStateConnected {
			connected.Add(1)
		}
	})
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		_ = pc.Close()
		return nil, fmt.Errorf("offre Pion: %w", err)
	}
	gather := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		_ = pc.Close()
		return nil, fmt.Errorf("description locale Pion: %w", err)
	}
	select {
	case <-gather:
	case <-time.After(5 * time.Second):
		_ = pc.Close()
		return nil, errors.New("collecte ICE publieur trop lente")
	}
	peer.offer = pc.LocalDescription().SDP
	return peer, nil
}

func (p *ts6PionPublisher) writeFrames(pc *webrtc.PeerConnection, track *webrtc.TrackLocalStaticSample) {
	ticker := time.NewTicker(33 * time.Millisecond)
	defer ticker.Stop()
	for idx := 0; ; idx++ {
		select {
		case <-p.ctx.Done():
			return
		case <-ticker.C:
			frame := p.frames[idx%len(p.frames)]
			if err := track.WriteSample(media.Sample{Data: frame, Duration: 33 * time.Millisecond}); err != nil {
				p.recordError(fmt.Errorf("ecriture trame VP8: %w", err))
				_ = pc.Close()
				return
			}
		}
	}
}

func (p *ts6PionPublisher) writeAudio(pc *webrtc.PeerConnection, track *webrtc.TrackLocalStaticSample) {
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for idx := 0; ; idx++ {
		select {
		case <-p.ctx.Done():
			return
		case <-ticker.C:
			pkt := p.audio[idx%len(p.audio)]
			if err := track.WriteSample(media.Sample{Data: pkt, Duration: 20 * time.Millisecond}); err != nil {
				p.recordError(fmt.Errorf("ecriture paquet Opus: %w", err))
				_ = pc.Close()
				return
			}
		}
	}
}

func (p *ts6PionPublisher) recordError(err error) {
	p.mu.Lock()
	p.errs = append(p.errs, err.Error())
	p.mu.Unlock()
}

func (p *ts6PionPublisher) errorsString() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := ""
	for _, e := range p.errs {
		out += e + "; "
	}
	return out
}

func (p *ts6PionPublisher) stop(ctx context.Context) error {
	return p.pub.Stop(ctx, stream.StopOptions{})
}

func (p *ts6PionPublisher) close() {
	p.closeOnce.Do(func() {
		p.mu.Lock()
		pcs := append([]*webrtc.PeerConnection(nil), p.pcs...)
		p.mu.Unlock()
		for _, pc := range pcs {
			_ = pc.Close()
		}
		if !p.pub.Ended() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = p.pub.Stop(ctx, stream.StopOptions{})
		}
	})
}
