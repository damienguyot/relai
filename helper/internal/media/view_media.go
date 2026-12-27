package media

import (
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
)

// mediaRTPTrack etend rtpTrack avec le codec et le SSRC (TrackRemote en
// production, faux track en test).
type mediaRTPTrack interface {
	rtpTrack
	Codec() webrtc.RTPCodecParameters
	SSRC() webrtc.SSRC
}

func (m *Manager) handleViewTrack(s *viewSession, track mediaRTPTrack) {
	defer func() {
		if r := recover(); r != nil {
			m.logger.Error("piste video en panique", "panic", r)
		}
	}()
	mime := track.Codec().MimeType
	switch mime {
	case webrtc.MimeTypeH264:
		if !s.admitTrack(mime) {
			m.logger.Info("piste ignoree", "mime", mime, "raison", "limite")
			return
		}
		m.handleViewVideo(s, track)
	case webrtc.MimeTypeVP8, webrtc.MimeTypeVP9, webrtc.MimeTypeAV1:
		if !s.admitTrack(mime) {
			m.logger.Info("piste ignoree", "mime", mime, "raison", "limite")
			return
		}
		m.handleViewIVFVideo(s, track)
	case webrtc.MimeTypeOpus:
		if !s.admitTrack(mime) {
			m.logger.Info("piste ignoree", "mime", mime, "raison", "limite")
			return
		}
		m.handleViewAudio(s, track)
	default:
		m.logger.Info("piste ignoree", "mime", mime)
	}
}

// startViewDecoder branche le decodeur video sur la session et lit les BMP
// produits par ffmpeg jusqu'a la fermeture.
// decodeViewFrames lit les BMP produits par ffmpeg jusqu'a la fermeture ou
// erreur et publie chaque Frame. Deux emplacements alternent : pendant le
// decodage de la trame suivante dans un emplacement, la derniere trame
// publiee reste intacte (lue sous verrou par Manager.WithFrame).
func decodeViewFrames(r io.Reader, closed func() bool, publish func(*Frame)) {
	decodeViewFramesWithHook(r, closed, publish, nil)
}

// decodeViewFramesWithHook ajoute un callback appele a la sortie de chaque BMP
// decode (mesure de latence et d'intervalle entre images).
func decodeViewFramesWithHook(r io.Reader, closed func() bool, publish func(*Frame), onDecoded func(time.Time)) {
	br := newBMPReader(r)
	// Deux emplacements sur le tas : le dernier publie reste stable pendant le
	// decodage du suivant et un pointeur ne reference jamais une pile liberee.
	slots := [2]*Frame{{}, {}}
	slot := 0
	for {
		f, err := br.nextInto(slots[slot])
		if err != nil {
			return
		}
		if closed != nil && closed() {
			return
		}
		now := time.Now()
		if onDecoded != nil {
			onDecoded(now)
		}
		slot ^= 1
		publish(f)
	}
}

func (m *Manager) startViewDecoder(s *viewSession, proc *childProc) bool {
	s.mu.Lock()
	if s.closed.Load() {
		s.mu.Unlock()
		proc.stop()
		return false
	}
	s.vproc = proc
	s.videoIn = proc.stdin
	s.mu.Unlock()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				m.logger.Error("decodeur video en panique", "panic", r)
			}
			proc.stop()
			m.clearFrameIfView(s)
		}()
		decodeViewFramesWithHook(proc.stdout, s.closed.Load, m.setFrame, func(now time.Time) {
			s.metrics.OnDecodedFrame(now)
		})
	}()
	return true
}

func (m *Manager) clearFrameIfView(s *viewSession) {
	m.mu.Lock()
	current := m.view == s
	m.mu.Unlock()
	if !current {
		return
	}
	m.clearFrame(true)
}

type rtpDepacketizer interface {
	Unmarshal([]byte) ([]byte, error)
}

// handleViewIVFVideo recoit VP8, VP9 ou AV1 en RTP, reassemble les trames et
// les decode via ffmpeg en les encapsulant dans un flux IVF.
func (m *Manager) handleViewIVFVideo(s *viewSession, track mediaRTPTrack) {
	mime := track.Codec().MimeType
	codec := "vp8"
	switch mime {
	case webrtc.MimeTypeVP9:
		codec = "vp9"
	case webrtc.MimeTypeAV1:
		codec = "av1"
	}
	info := videoCodecs[codec]
	proc, err := startIVFDecode(s.ctx, m.ffmpegPath())
	if err != nil {
		m.logger.Warn("decodeur video", "codec", codec, "err", err)
		return
	}
	if !m.startViewDecoder(s, proc) {
		return
	}
	defer proc.stop()
	fw := newViewFrameWriter(proc.stdin)
	var depack rtpDepacketizer
	switch codec {
	case "vp9":
		depack = &boundedVP9Depacketizer{}
	case "av1":
		depack = &boundedAV1Depacketizer{}
	default:
		depack = &codecs.VP8Packet{}
	}
	asm := newIVFFrameAssembler(depack, fw, info.FourCC)
	s.metrics.SetDecoder(strings.ToUpper(codec))
	pli := newViewPLI(s.pc, uint32(track.SSRC()), m.logger)
	pli.metrics = s.metrics
	pli.request(time.Now())
	dropUntilMarker := false
	err = readOrderedVideoRTP(track, pli, nil, s.metrics, func(d orderedVideoPacket) error {
		now := time.Now()
		if d.GapBefore {
			asm.Reset()
			dropUntilMarker = true
			pli.request(now)
			m.logger.Debug("visionnage discontinuite", "codec", codec, "pertes", s.metrics.Snapshot().LostPackets)
		}
		if dropUntilMarker {
			if d.Packet.Marker {
				dropUntilMarker = false
			}
			return nil
		}
		if err := asm.Push(d.Packet.Payload, d.Packet.Marker); err != nil {
			return err
		}
		if d.Packet.Marker {
			if err := fw.Flush(); err != nil {
				return err
			}
			s.metrics.OnInputFrame(time.Now())
		}
		return nil
	})
	if s.ctx.Err() == nil && !errors.Is(err, io.EOF) {
		m.logger.Debug("piste video terminee", "codec", codec, "err", err)
	}
}

// ivfFrameAssembler reassemble les paquets RTP d'une image, puis ecrit
// l'image complete dans le flux IVF du decodeur.
type ivfFrameAssembler struct {
	depack    rtpDepacketizer
	writer    *ivfWriter
	buf       []byte
	maxFrame  int
	dropFrame bool
}

func newIVFFrameAssembler(depack rtpDepacketizer, w io.Writer, fourCC string) *ivfFrameAssembler {
	return &ivfFrameAssembler{
		depack:   depack,
		writer:   newIVFWriter(w, fourCC),
		buf:      make([]byte, 0, 256<<10),
		maxFrame: maxRemoteFrameBytes,
	}
}

func (a *ivfFrameAssembler) Reset() {
	a.dropFrame = false
	a.resetFrame()
}

func (a *ivfFrameAssembler) resetFrame() {
	a.buf = a.buf[:0]
	switch d := a.depack.(type) {
	case *boundedAV1Depacketizer:
		d.reset()
	case *boundedVP9Depacketizer:
		d.reset()
	}
}

func (a *ivfFrameAssembler) dropUntilMarker(marker bool) {
	a.resetFrame()
	a.dropFrame = !marker
}

func (a *ivfFrameAssembler) Push(payload []byte, marker bool) error {
	if a.dropFrame {
		if marker {
			a.dropFrame = false
		}
		return nil
	}
	part, err := safeUnmarshal(a.depack, payload)
	if err != nil {
		// Trame en cours corrompue : vider le tampon, reinitialiser AV1 et
		// ignorer la suite jusqu'au marqueur pour ne pas envoyer une troncature.
		a.dropUntilMarker(marker)
		return nil //nolint:nilerr // trame corrompue ignoree jusqu au marqueur
	}
	if len(part) > 0 {
		if len(a.buf)+len(part) > a.maxFrame {
			a.dropUntilMarker(marker)
			return nil
		}
		a.buf = append(a.buf, part...)
	}
	if !marker || len(a.buf) == 0 {
		return nil
	}
	if err := a.writer.WriteFrame(a.buf); err != nil {
		a.buf = a.buf[:0]
		return err
	}
	a.buf = a.buf[:0]
	return nil
}

func (m *Manager) handleViewVideo(s *viewSession, track mediaRTPTrack) {
	proc, err := startH264Decode(s.ctx, m.ffmpegPath())
	if err != nil {
		m.logger.Warn("decodeur video", "err", err)
		return
	}
	if !m.startViewDecoder(s, proc) {
		return
	}
	defer proc.stop()
	fw := newViewFrameWriter(proc.stdin)
	var depack boundedH264Depacketizer
	guard := newH264ViewGuard()
	s.metrics.SetDecoder("H.264")
	pli := newViewPLI(s.pc, uint32(track.SSRC()), m.logger)
	pli.metrics = s.metrics
	pli.request(time.Now())
	err = readOrderedVideoRTP(track, pli, guard.NeedsKeyframe, s.metrics, func(d orderedVideoPacket) error {
		now := time.Now()
		if d.GapBefore {
			depack.resetFU()
			guard.GapBefore(d.Packet)
			pli.request(now)
			m.logger.Debug("visionnage discontinuite", "codec", "h264", "pertes", s.metrics.Snapshot().LostPackets)
		}
		wasWaiting := guard.NeedsKeyframe()
		if !guard.Admit(d.Packet) {
			depack.resetFU()
			return nil
		}
		if wasWaiting && !guard.NeedsKeyframe() {
			info := s.metrics.Snapshot()
			m.logger.Info("visionnage cle h264", "attente_ms", int64(s.metrics.ElapsedMs(now)),
				"paquets", info.PacketsReceived, "octets", info.BytesReceived)
		}
		wasFUA, prevFUType := depack.fuActive, depack.fuType
		nal, err := depack.Unmarshal(d.Packet.Payload)
		if err != nil {
			headLen := len(d.Packet.Payload)
			if headLen > 12 {
				headLen = 12
			}
			m.logger.Debug("visionnage NAL rejete", "err", err,
				"len", len(d.Packet.Payload),
				"head", hex.EncodeToString(d.Packet.Payload[:headLen]),
				"fu_actif", wasFUA, "fu_type", prevFUType)
			depack.resetFU()
			guard.OnDepacketizeError(d.Packet)
			pli.request(now)
			return nil
		}
		if len(nal) > 0 {
			if _, err := fw.Write(nal); err != nil {
				return err
			}
		}
		if !d.Packet.Marker {
			return nil
		}
		if err := fw.Flush(); err != nil {
			return err
		}
		if len(nal) > 0 {
			s.metrics.OnInputFrame(time.Now())
		}
		return nil
	})
	if s.ctx.Err() == nil && !errors.Is(err, io.EOF) {
		m.logger.Debug("piste video terminee", "err", err)
	}
}

func (m *Manager) handleViewAudio(s *viewSession, track mediaRTPTrack) {
	for {
		pkt, _, err := track.ReadRTP()
		if err != nil {
			return
		}
		payload := pkt.Payload
		if len(payload) == 0 || len(payload) > maxOpusPayloadBytes {
			continue
		}
		if m.audioMuted.Load() {
			continue
		}
		ff := m.ffmpegPath()
		if ff == "" {
			continue
		}
		s.mu.Lock()
		if s.closed.Load() {
			s.mu.Unlock()
			return
		}
		if s.audio == nil {
			s.audio = newAudioPlayback(&m.audioVolume)
		}
		aud := s.audio
		s.mu.Unlock()
		aud.writePacket(s.ctx, ff, payload)
	}
}
