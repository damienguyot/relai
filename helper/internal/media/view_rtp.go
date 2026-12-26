package media

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

// rtpTrack est la surface de TrackRemote utilisee par la lecture video RTP
// (permet des tests deterministes sans sockets reseau).
type rtpTrack interface {
	SetReadDeadline(time.Time) error
	ReadRTP() (*rtp.Packet, interceptor.Attributes, error)
}

const viewPLIInterval = 500 * time.Millisecond

// viewPLI demande une image cle (PLI) au publieur, avec un debit limite.
type viewPLI struct {
	pc        *webrtc.PeerConnection
	mediaSSRC uint32
	interval  time.Duration
	last      time.Time
	logger    *slog.Logger
	metrics   *viewMetrics
}

func newViewPLI(pc *webrtc.PeerConnection, ssrc uint32, logger *slog.Logger) *viewPLI {
	return &viewPLI{pc: pc, mediaSSRC: ssrc, interval: viewPLIInterval, logger: logger}
}

func (p *viewPLI) request(now time.Time) {
	if p == nil || p.pc == nil || p.mediaSSRC == 0 {
		return
	}
	if !p.last.IsZero() && now.Sub(p.last) < p.interval {
		return
	}
	p.last = now
	if p.metrics != nil {
		p.metrics.OnPLI()
	}
	pli := &rtcp.PictureLossIndication{SenderSSRC: p.mediaSSRC, MediaSSRC: p.mediaSSRC}
	if err := p.pc.WriteRTCP([]rtcp.Packet{pli}); err != nil && p.logger != nil {
		p.logger.Debug("pli", "err", err)
	}
}

func (p *viewPLI) nextAt() time.Time {
	if p == nil || p.last.IsZero() {
		return time.Time{}
	}
	return p.last.Add(p.interval)
}

func isRTPReadTimeout(err error) bool {
	if errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// readOrderedVideoRTP lit une piste video RTP, remet les paquets en ordre via
// rtpReorderBuffer et les transmet a handle. Les echeances de lecture servent
// a expirer les trous et a relancer le PLI tant que needsRetry est vrai.
func readOrderedVideoRTP(track rtpTrack, pli *viewPLI, needsRetry func() bool, metrics *viewMetrics, handle func(orderedVideoPacket) error) error {
	reorder := newRTPReorderBuffer(viewRTPReorderPackets, viewRTPReorderBytes, viewRTPReorderDelay)
	ready := make([]orderedVideoPacket, 0, 16)
	var lastDeadline time.Time
	deadlineSet := false
	for {
		now := time.Now()
		dl, hasDL := reorder.Deadline()
		if needsRetry != nil && needsRetry() {
			retry := pli.nextAt()
			if retry.IsZero() {
				retry = now
			}
			if !hasDL || retry.Before(dl) {
				dl = retry
				hasDL = true
			}
		}
		if !hasDL {
			dl = time.Time{}
		}
		if !deadlineSet || !dl.Equal(lastDeadline) {
			if err := track.SetReadDeadline(dl); err == nil {
				lastDeadline = dl
				deadlineSet = true
			}
		}
		pkt, attrs, err := track.ReadRTP()
		if err != nil {
			if isRTPReadTimeout(err) {
				now = time.Now()
				ready = reorder.PollInto(now, ready[:0])
				if len(ready) > 0 && metrics != nil {
					metrics.SetLost(reorder.Lost())
				}
				for _, d := range ready {
					if err := handle(d); err != nil {
						clear(ready)
						return err
					}
				}
				clear(ready)
				if needsRetry != nil && needsRetry() {
					pli.request(now)
				}
				continue
			}
			return err
		}
		now = time.Now()
		retransmitted := attrs != nil && attrs.Get(webrtc.AttributeRtxPayloadType) != nil
		ready = reorder.PushInto(pkt, now, ready[:0])
		if metrics != nil {
			// Compteurs paquet et pertes mis a jour sous un seul verrou.
			metrics.OnPacketWithLost(now, len(pkt.Payload), retransmitted, reorder.Lost())
		}
		for _, d := range ready {
			if err := handle(d); err != nil {
				clear(ready)
				return err
			}
		}
		// Ne pas garder les paquets livres references par ready entre deux tours.
		clear(ready)
		if needsRetry != nil && needsRetry() {
			pli.request(now)
		}
	}
}
