package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

	"relai/helper/internal/protocol"
	"relai/helper/internal/streamspec"
)

// ---------- Publication ----------

type pubSession struct {
	ctx          context.Context
	cancel       context.CancelFunc
	logger       *slog.Logger
	name         string
	codec        string
	encoder      encoderPlan
	videoTrack   *webrtc.TrackLocalStaticSample
	audioTrack   *webrtc.TrackLocalStaticSample
	videoStartMu sync.Mutex
	videoMu      sync.Mutex
	videoAttempt *captureAttempt
	videoGen     uint64
	audioMu      sync.Mutex
	audioPCMs    []*childProc
	audioEnc     *childProc
	audioActive  bool

	encodedFrames atomic.Uint64
	sentFrames    atomic.Uint64
	sentBytes     atomic.Uint64
	frameTimeUs   atomic.Uint64
	pausedFrames  atomic.Uint64
	droppedFrames atomic.Uint64
	audioPackets  atomic.Uint64
	debugMu       sync.Mutex
	debugCancel   context.CancelFunc
	stats         publishStatsRing

	mu      sync.Mutex
	peers   map[string]*pubPeer
	pending map[string]*pubPeer
}

type pubPeer struct {
	requestID string
	peerID    string
	pc        *webrtc.PeerConnection
	mu        sync.Mutex
	localQ    []stream.IceCandidate
	remoteQ   []webrtc.ICECandidateInit
	remoteSet bool
	// answerPending et candidateCount bornent les reponses et candidats
	// distants acceptes pour un meme spectateur.
	answerPending  bool
	candidateCount int
}

// StartPublish demarre capture + encodage + annonce du flux. Asynchrone.
// Un seul demarrage ou une seule publication active a la fois ; un demarrage
// peut etre annule par StopPublish/Reset/OnPublishEnded pendant sa preparation.
func (m *Manager) StartPublish(opts PublishOptions) {
	opts = NormalizePublishOptions(opts)
	m.mu.Lock()
	if m.pubActive || m.pubStarting {
		m.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.pubStarting = true
	m.pubStartCancel = cancel
	m.pubStartedAt = time.Now().UnixMilli()
	m.pubStatus = "Demarrage..."
	m.mu.Unlock()
	m.onChange()
	go m.runPublish(ctx, cancel, opts)
}

// abortPublishStart termine un demarrage commence sans activer de flux. Le
// statut d'erreur n'est ecrit que si StopPublish/Reset/OnPublishEnded n'a pas
// deja annule le demarrage (ctx annule sous m.mu).
func (m *Manager) abortPublishStart(ctx context.Context, cancel context.CancelFunc, p *pubSession, err error) {
	m.mu.Lock()
	stopped := ctx.Err() != nil
	if !stopped {
		m.pubStatus = "Echec : " + errString(err)
	}
	if !m.pubActive {
		m.pubStartedAt = 0
	}
	m.mu.Unlock()
	cancel()
	if p != nil {
		p.shutdown()
	}
	m.mu.Lock()
	m.pubStarting = false
	m.pubStartCancel = nil
	m.mu.Unlock()
	if !stopped {
		m.logger.Warn("partage", "err", err)
		m.onChange()
	}
}

// waitPendingHostStop attend la fin d'un PublishStop asynchrone d'un partage
// precedent avant d'annoncer un nouveau flux, ou retourne l'erreur du contexte.
func (m *Manager) waitPendingHostStop(ctx context.Context) error {
	m.mu.Lock()
	done := m.pubStopDone
	m.mu.Unlock()
	if done == nil {
		return ctx.Err()
	}
	select {
	case <-done:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) runPublish(ctx context.Context, cancel context.CancelFunc, opts PublishOptions) {
	statsInterval := publishStatsInterval
	if ctx.Err() != nil {
		m.abortPublishStart(ctx, cancel, nil, ctx.Err())
		return
	}
	if m.ffmpegPath() == "" {
		m.abortPublishStart(ctx, cancel, nil, errors.New("ffmpeg.exe introuvable"))
		return
	}
	if opts.Source.Kind == "camera" && cameraDeviceName(opts.Source) == "" {
		m.abortPublishStart(ctx, cancel, nil, errors.New("camera requise"))
		return
	}
	codec := opts.VideoCodec
	plan := resolveEncoderPlan(codec, opts.Hardware, m.ffmpegPath())
	if opts.Hardware && !plan.Hardware {
		m.logger.Warn("encodage materiel indisponible", "codec", codec, "encodeur", plan.Encoder)
	}
	p := &pubSession{ctx: ctx, cancel: cancel, logger: m.logger, name: opts.Name, codec: codec, encoder: plan, peers: map[string]*pubPeer{}, pending: map[string]*pubPeer{}}

	vinfo := videoCodecInfoFor(codec)
	vt, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{
		MimeType: vinfo.Mime, ClockRate: 90000, SDPFmtpLine: vinfo.Fmtp,
	}, "video", "relai")
	if err != nil {
		m.abortPublishStart(ctx, cancel, p, err)
		return
	}
	at, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: opusFmtp,
	}, "audio", "relai")
	if err != nil {
		m.abortPublishStart(ctx, cancel, p, err)
		return
	}
	p.videoTrack, p.audioTrack = vt, at
	if ctx.Err() != nil {
		m.abortPublishStart(ctx, cancel, p, ctx.Err())
		return
	}
	if err := m.startPubVideo(p, opts); err != nil {
		m.abortPublishStart(ctx, cancel, p, fmt.Errorf("capture video: %w", err))
		return
	}

	audioReady := make(chan error, 1)
	var audioOnce sync.Once
	signalAudio := func(err error) { audioOnce.Do(func() { audioReady <- err }) }
	if opts.Audio {
		go m.startPublishAudio(p, opts, signalAudio)
		select {
		case err := <-audioReady:
			if err == nil {
				p.audioActive = true
			} else {
				m.logger.Warn("audio du partage indisponible", "err", err)
			}
		case <-time.After(3 * time.Second):
			m.logger.Warn("audio du partage: pas de premier paquet, partage sans audio")
		case <-ctx.Done():
			m.abortPublishStart(ctx, cancel, p, ctx.Err())
			return
		}
	}

	if err := m.waitPendingHostStop(ctx); err != nil {
		m.abortPublishStart(ctx, cancel, p, err)
		return
	}
	_, err = m.opt.Host.PublishStart(protocol.PublishPayload{
		Name: opts.Name, Source: publishSource(opts.Source), Bitrate: opts.Bitrate,
		Accessibility: opts.Accessibility, ViewerLimit: opts.ViewerLimit, Audio: p.audioActive,
	})
	if err != nil {
		m.abortPublishStart(ctx, cancel, p, err)
		return
	}
	// StopPublish a pu annuler pendant PublishStart : le flux est deja annonce
	// cote hote, il faut donc aussi le retirer avant de liberer le demarrage.
	m.mu.Lock()
	if ctx.Err() != nil {
		m.mu.Unlock()
		cancel()
		p.shutdown()
		if err := m.opt.Host.PublishStop(); err != nil {
			m.logger.Warn("partage: arret du flux annule", "err", err)
		}
		m.mu.Lock()
		m.pubStarting = false
		m.pubStartCancel = nil
		m.mu.Unlock()
		return
	}
	m.clearEarlyPublishSignalsLocked()
	m.pub = p
	m.pubOpts = opts
	m.pubActive = true
	m.pubPaused.Store(false)
	m.pubStatus = "En direct"
	m.pubStarting = false
	m.pubStartCancel = nil
	m.mu.Unlock()
	go m.runPublishStats(p.ctx, p, statsInterval)
	m.onChange()
	if opts.Debug {
		m.setPublishDebug(p, opts, true)
	}
}

// shutdown arrete l'encodeur, l'audio et ferme toutes les connexions
// spectateurs (arret manuel, fin cote serveur ou reset).
func (p *pubSession) shutdown() {
	p.stopDebug()
	p.stopVideo()
	p.cancel()
	p.stopAudio()
	p.mu.Lock()
	peers := p.peers
	pending := p.pending
	p.peers = map[string]*pubPeer{}
	p.pending = map[string]*pubPeer{}
	p.mu.Unlock()
	for _, peer := range peers {
		if peer.pc != nil {
			_ = peer.pc.Close()
		}
	}
	for _, peer := range pending {
		if peer.pc != nil {
			_ = peer.pc.Close()
		}
	}
}

// UpdatePublish applique a la volee les nouveaux parametres d'un partage
// actif. Un changement de debit/FPS/resolution redemarre seulement l'encodeur
// video, sans couper les spectateurs.
func (m *Manager) UpdatePublish(upd PublishUpdate) error {
	m.mu.Lock()
	p := m.pub
	if p == nil || !m.pubActive {
		m.mu.Unlock()
		return errors.New("aucun partage actif")
	}
	n := NormalizePublishUpdate(protocol.UpdatePublishPayload{
		Name:          upd.Name,
		Accessibility: upd.Accessibility,
		ViewerLimit:   upd.ViewerLimit,
		Bitrate:       upd.Bitrate,
		FPS:           upd.FPS,
		Resolution:    upd.Resolution,
		Debug:         upd.Debug,
	})
	n.FPS = streamspec.NormalizeUpdateFPSForCodec(n.FPS, m.pubOpts.VideoCodec)
	opts := m.pubOpts
	opts.Name = n.Name
	opts.Accessibility = n.Accessibility
	opts.ViewerLimit = n.ViewerLimit
	if n.Bitrate > 0 {
		opts.Bitrate = n.Bitrate
	}
	if n.FPS > 0 {
		opts.FPS = n.FPS
	}
	if n.Resolution != "" {
		opts.Resolution = n.Resolution
	}
	oldDebug := opts.Debug
	if n.Debug != nil {
		opts.Debug = *n.Debug
	}
	changed := opts.Bitrate != m.pubOpts.Bitrate || opts.FPS != m.pubOpts.FPS ||
		opts.Resolution != m.pubOpts.Resolution || opts.Source != m.pubOpts.Source
	debugChanged := opts.Debug != oldDebug
	m.pubOpts = opts
	m.mu.Unlock()
	if debugChanged || (changed && opts.Debug) {
		m.setPublishDebug(p, opts, opts.Debug)
	}
	if changed {
		if err := m.startPubVideo(p, opts); err != nil {
			return fmt.Errorf("capture video: %w", err)
		}
	}
	m.onChange()
	return nil
}

// publishSource projette le type de capture local vers le contrat protocole
// (PublishSource.RelaiType possede la correspondance vers setupstream).
func publishSource(s CaptureSource) protocol.PublishSource {
	switch s.Kind {
	case "window":
		return protocol.PublishSourceWindow
	case "camera":
		return protocol.PublishSourceCamera
	default:
		return protocol.PublishSourceScreen
	}
}

// attachAudio prend possession des processus audio si le contexte est encore
// actif. Si le demarrage a ete annule pendant leur creation, il les arrete
// immediatement sans les attacher : stopAudio a pu deja s'executer et ne les
// verrait jamais. Retourne vrai si l'attachement a eu lieu.
func (p *pubSession) attachAudio(procs []*childProc, enc *childProc) bool {
	p.audioMu.Lock()
	if p.ctx.Err() == nil {
		p.audioPCMs = procs
		p.audioEnc = enc
		p.audioMu.Unlock()
		return true
	}
	p.audioMu.Unlock()
	for _, proc := range procs {
		proc.stop()
	}
	if enc != nil {
		enc.stop()
	}
	return false
}

func (m *Manager) startPublishAudio(p *pubSession, opts PublishOptions, signal func(error)) {
	ff := m.ffmpegPath()
	var procs []*childProc
	var readers []io.Reader
	var gains []int
	addProc := func(proc *childProc, gain int) {
		procs = append(procs, proc)
		readers = append(readers, proc.stdout)
		gains = append(gains, gain)
	}
	selected := opts.AudioMode == "selected"
	if selected && len(opts.AudioApps) == 0 {
		signal(errors.New("aucune application audio selectionnee"))
		return
	}
	if selected {
		for _, app := range opts.AudioApps {
			proc, err := startSelectedAudioPCM(p.ctx, app.PID, app.Name)
			if err != nil {
				m.logger.Warn("capture application audio", "app", app.Name, "err", err)
				continue
			}
			addProc(proc, app.Volume*opts.MasterVolume/100)
		}
		if len(procs) == 0 {
			signal(errors.New("aucune application audio disponible"))
			return
		}
	} else {
		proc, err := startSystemAudioPCM(p.ctx, opts.ExcludeTeamSpeak)
		if err != nil {
			signal(err)
			return
		}
		addProc(proc, opts.MasterVolume)
	}
	var reader io.Reader
	if len(readers) == 1 {
		reader = scalePCM(readers[0], gains[0])
	} else {
		pr, pw := io.Pipe()
		go func() {
			_ = mixPCM(p.ctx, readers, gains, pw)
			_ = pw.Close()
		}()
		reader = pr
	}
	enc, err := startOpusEncode(p.ctx, ff, opts.AudioBitrateKbps)
	if err != nil {
		for _, proc := range procs {
			proc.stop()
		}
		signal(err)
		return
	}
	if !p.attachAudio(procs, enc) {
		return
	}
	go func() {
		var once sync.Once
		err := pumpAudioEncodeReader(reader, enc, func(packet []byte) error {
			once.Do(func() { signal(nil) })
			if m.pubPaused.Load() {
				return nil
			}
			if err := p.audioTrack.WriteSample(media.Sample{Data: packet, Duration: 20 * time.Millisecond}); err != nil {
				return err
			}
			p.audioPackets.Add(1)
			return nil
		})
		if !errors.Is(err, io.EOF) && p.ctx.Err() == nil {
			m.logger.Debug("pump audio", "err", err)
		}
	}()
}

func (p *pubSession) stopAudio() {
	p.audioMu.Lock()
	procs := p.audioPCMs
	enc := p.audioEnc
	p.audioPCMs = nil
	p.audioEnc = nil
	p.audioMu.Unlock()
	for _, proc := range procs {
		proc.stop()
	}
	if enc != nil {
		enc.stop()
	}
}

// stopPublishFromCapture arrete le partage actif (ou annule son demarrage)
// quand la source capturee disparait : ferme explicitement les PeerConnections
// WebRTC et envoie PublishStop pour que les spectateurs ferment leur flux.
func (m *Manager) stopPublishFromCapture(p *pubSession, reason string) {
	m.mu.Lock()
	if !m.pubActive || m.pub != p {
		if m.pubStarting && m.pubStartCancel != nil {
			cancel := m.pubStartCancel
			m.mu.Unlock()
			m.logger.Info("partage: source terminee pendant le demarrage", "reason", reason)
			cancel()
			return
		}
		m.mu.Unlock()
		return
	}
	stopDone := make(chan struct{})
	m.pubStopDone = stopDone
	p = m.detachPublishLocked()
	m.mu.Unlock()
	m.logger.Info("partage: source terminee, arret du partage", "reason", reason)
	if p != nil {
		p.shutdown()
	}
	go m.finishHostPublishStop(stopDone)
	m.onChange()
}

// StopPublish arrete le partage en cours ou annule un demarrage en cours.
func (m *Manager) StopPublish() {
	m.mu.Lock()
	wasActive := m.pubActive
	hadStatus := m.pubStatus != ""
	wasStarting := m.pubStarting
	var stopDone chan struct{}
	if wasActive {
		stopDone = make(chan struct{})
		m.pubStopDone = stopDone
	}
	p := m.detachPublishLocked()
	m.mu.Unlock()
	if p != nil {
		p.shutdown()
	}
	if stopDone != nil {
		go m.finishHostPublishStop(stopDone)
	}
	if p != nil || wasActive || hadStatus || wasStarting {
		m.onChange()
	}
}

// finishHostPublishStop envoie l'arret distant hors verrou et signale la fin
// du PublishStop aux demarrages qui attendent avant d'annoncer un flux.
func (m *Manager) finishHostPublishStop(done chan struct{}) {
	if err := m.opt.Host.PublishStop(); err != nil {
		m.logger.Warn("partage: arret", "err", err)
	}
	m.mu.Lock()
	if m.pubStopDone == done {
		m.pubStopDone = nil
	}
	close(done)
	m.mu.Unlock()
}
