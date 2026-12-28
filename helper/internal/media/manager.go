package media

import (
	"context"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/pion/ice/v4"
	"github.com/pion/logging"
	"github.com/pion/webrtc/v4"

	"relai/helper/internal/protocol"
	"relai/helper/internal/streamspec"
)

const (
	h264Fmtp = "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=640c1f"
	opusFmtp = "minptime=10;useinbandfec=1"
)

// ICEServer decrit un serveur ICE (STUN/TURN) pour Pion.
type ICEServer struct {
	URLs       []string
	Username   string
	Credential string
}

type Options struct {
	Host       Host
	OnChange   func()
	OnFrame    func()
	Logger     *slog.Logger
	ICEServers func() []ICEServer
	Debug      bool
	// DebugFunc, si renseigne, evalue dynamiquement le mode debug (option
	// Logging du partage actif) pour les traces Pion.
	DebugFunc func() bool
	// NoNetwork desactive toute collecte ICE (tests locaux sans sockets) :
	// evite d'ouvrir un socket et donc les invites du pare-feu Windows / UAC.
	NoNetwork bool
	// ForceRelay impose des candidats TURN relay uniquement (diagnostic et
	// validation TURN locale ; desactive en production).
	ForceRelay bool
}

type PublishAudioApp struct {
	PID    uint32 `json:"pid"`
	Name   string `json:"name"`
	Volume int    `json:"volume"`
}

type PublishOptions struct {
	Name             string
	Source           CaptureSource
	Bitrate          int
	Audio            bool
	ExcludeTeamSpeak bool
	Resolution       string
	FPS              int
	AudioBitrateKbps int
	Accessibility    int
	ViewerLimit      int
	AudioMode        string // "all" ou "selected"
	AudioApps        []PublishAudioApp
	MasterVolume     int
	VideoCodec       string // "vp8" (defaut), "vp9", "av1" ou "h264"
	Hardware         bool   // encodeur materiel si disponible (NVENC/QSV/AMF)
	Debug            bool   // journalise les compteurs du partage chaque seconde
}

// PublishUpdate modifie a la volee les parametres d'un partage actif.
// NormalizePublishUpdate applique les regles canoniques : Name, Accessibility
// et ViewerLimit sont toujours pris en compte (valeurs invalides ramenees aux
// valeurs par defaut) ; Bitrate, FPS et Resolution a zero/vide sont ignores.
type PublishUpdate struct {
	Name          string
	Bitrate       int
	Accessibility int
	ViewerLimit   int
	FPS           int
	Resolution    string
	Debug         *bool
}

type Snapshot struct {
	ViewID               string
	ViewName             string
	ViewStatus           string
	PublishActive        bool
	PublishPaused        bool
	PublishStartedAt     int64
	PublishStatus        string
	PublishName          string
	PublishAccessibility int
	PublishViewerLimit   int
	PublishBitrate       int
	PublishFPS           int
	PublishResolution    string
	PublishCodec         string
	PublishHardware      bool
	PublishAudio         bool
	AudioMuted           bool
	AudioVolume          int
	FramesIn             uint64
	FramesOut            uint64
	AudioActive          bool
	PublishDebug         bool
}

type Manager struct {
	opt      Options
	logger   *slog.Logger
	ctx      context.Context
	cancel   context.CancelFunc
	ffmpeg   string
	ffOnce   sync.Once
	pionLogs logging.LoggerFactory

	mu               sync.Mutex
	view             *viewSession
	viewID           string
	viewName         string
	viewStatus       string
	viewGen          uint64
	viewOfferPending bool
	pendingCands     map[string][]stream.IceCandidate
	pub              *pubSession
	pubOpts          PublishOptions
	pubPaused        atomic.Bool
	earlyAnswers     map[string]string
	earlyCands       map[string][]stream.IceCandidate
	pubActive        bool
	pubStartedAt     int64
	pubStatus        string
	pubStarting      bool
	pubStartCancel   context.CancelFunc
	pubStopDone      chan struct{}
	audioMuted       atomic.Bool
	audioVolume      atomic.Int32
	framesIn         atomic.Uint64
	framesOut        atomic.Uint64
	frameMu          sync.RWMutex
	frame            *Frame
}

func New(opt Options) *Manager {
	if opt.Logger == nil {
		opt.Logger = slog.Default()
	}
	if opt.Host == nil {
		opt.Host = noopHost{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{opt: opt, logger: opt.Logger, ctx: ctx, cancel: cancel, pendingCands: map[string][]stream.IceCandidate{}, earlyAnswers: map[string]string{}, earlyCands: map[string][]stream.IceCandidate{}}
	if opt.DebugFunc != nil {
		m.pionLogs = newDynamicPionLoggerFactory(opt.DebugFunc, opt.Logger)
	} else {
		m.pionLogs = newPionLoggerFactory(opt.Debug, opt.Logger)
	}
	m.audioMuted.Store(true) // son coupe par defaut
	m.audioVolume.Store(int32(streamspec.DefaultMasterVolume))
	return m
}

func (m *Manager) Close() {
	m.StopPublish()
	m.Leave()
	m.cancel()
}

// FFmpegToolPath resout le chemin de l'outil ffmpeg (meme logique que les
// managers de session), sans lancer de processus.
func FFmpegToolPath() string {
	if p := findTool("ffmpeg.exe"); p != "" {
		return p
	}
	return findTool("ffmpeg")
}

func (m *Manager) ffmpegPath() string {
	m.ffOnce.Do(func() {
		m.ffmpeg = FFmpegToolPath()
	})
	return m.ffmpeg
}

func (m *Manager) onChange() {
	if m.opt.OnChange != nil {
		m.opt.OnChange()
	}
}

func (m *Manager) newPeerConnection(codecs []webrtc.RTPCodecParameters) (*webrtc.PeerConnection, error) {
	me := &webrtc.MediaEngine{}
	for _, c := range codecs {
		kind := webrtc.RTPCodecTypeVideo
		if strings.HasPrefix(c.MimeType, "audio/") {
			kind = webrtc.RTPCodecTypeAudio
		}
		if err := me.RegisterCodec(c, kind); err != nil {
			return nil, err
		}
	}
	var servers []ICEServer
	if m.opt.ICEServers != nil {
		servers = m.opt.ICEServers()
	}
	usesTCP := false
	for _, s := range servers {
		for _, u := range s.URLs {
			lu := strings.ToLower(u)
			if strings.Contains(lu, "?transport=tcp") || strings.HasPrefix(lu, "turns:") {
				usesTCP = true
			}
		}
	}
	se := webrtc.SettingEngine{}
	// Le mDNS Pion ouvre un socket UDP wildcard 5353 inutile ici (la
	// signalisation TS6 transporte les candidats) : desactive pour eviter
	// l'invite pare-feu Windows/UAC et la fuite de nom sur le LAN.
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	networkTypes := []webrtc.NetworkType{webrtc.NetworkTypeUDP4, webrtc.NetworkTypeUDP6}
	if usesTCP {
		networkTypes = append(networkTypes, webrtc.NetworkTypeTCP4, webrtc.NetworkTypeTCP6)
	}
	if m.opt.NoNetwork {
		networkTypes = []webrtc.NetworkType{webrtc.NetworkTypeUDP4}
		se.SetIPFilter(func(net.IP) bool { return false })
		netw, err := newDenyNet()
		if err != nil {
			return nil, err
		}
		se.SetNet(netw)
	}
	se.SetNetworkTypes(networkTypes)
	if m.pionLogs != nil {
		se.LoggerFactory = m.pionLogs
	}
	api := webrtc.NewAPI(webrtc.WithMediaEngine(me), webrtc.WithSettingEngine(se))
	cfg := webrtc.Configuration{RTPHeaderEncryptionPolicy: webrtc.RTPHeaderEncryptionPolicyDisable}
	if m.opt.ForceRelay {
		cfg.ICETransportPolicy = webrtc.ICETransportPolicyRelay
	}
	for _, s := range servers {
		if len(s.URLs) == 0 {
			continue
		}
		entry := webrtc.ICEServer{URLs: append([]string(nil), s.URLs...)}
		if s.Username != "" || s.Credential != "" {
			entry.Username = s.Username
			entry.Credential = s.Credential
		}
		cfg.ICEServers = append(cfg.ICEServers, entry)
	}
	return api.NewPeerConnection(cfg)
}

// videoCodecParameters enregistre le codec video et son RTX (retransmission
// NACK RFC 4588) pour le visionnage. Sans RTX negocie, les NACK du recepteur
// ne sont pas honores par le client TS6/libwebrtc et la moindre perte corrompt
// une image H264.
func videoCodecParameters(codec string) []webrtc.RTPCodecParameters {
	info := videoCodecInfoFor(codec)
	return []webrtc.RTPCodecParameters{
		{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: info.Mime, ClockRate: 90000, SDPFmtpLine: info.Fmtp}, PayloadType: webrtc.PayloadType(info.PayloadType)},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeRTX, ClockRate: 90000, SDPFmtpLine: "apt=" + strconv.Itoa(int(info.PayloadType))},
			PayloadType:        webrtc.PayloadType(info.RTXPayloadType),
		},
	}
}

// newPublishPC negocie le codec video choisi (VP8 par defaut, VP9 ou AV1) :
// le client TS6 officiel liste VP8, VP9 et AV1 dans ses offres (avec H264 High
// 640c1f que libwebrtc/Chromium refuse en reception).
func (m *Manager) newPublishPC(codec string) (*webrtc.PeerConnection, error) {
	info := videoCodecInfoFor(codec)
	return m.newPeerConnection([]webrtc.RTPCodecParameters{
		{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: info.Mime, ClockRate: 90000, SDPFmtpLine: info.Fmtp}, PayloadType: webrtc.PayloadType(info.PayloadType)},
		{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: opusFmtp}, PayloadType: 111},
	})
}

// newViewPC repond aux offres du client TS6 officiel (H264 640c1f, VP9, AV1,
// VP8). Tous les codecs video connus et leur RTX sont enregistres pour
// accepter l'offre et recuperer les paquets perdus par NACK/RTX.
func (m *Manager) newViewPC() (*webrtc.PeerConnection, error) {
	codecs := make([]webrtc.RTPCodecParameters, 0, 32)
	for _, name := range []string{"h264", "vp8", "vp9", "av1"} {
		codecs = append(codecs, videoCodecParameters(name)...)
	}
	codecs = append(codecs, webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: opusFmtp},
		PayloadType:        111,
	})
	return m.newPeerConnection(codecs)
}
func pionToStream(c webrtc.ICECandidateInit) stream.IceCandidate {
	return stream.IceCandidate{Candidate: c.Candidate, SDPMid: c.SDPMid, SDPMLineIndex: c.SDPMLineIndex}
}

func streamToPion(c stream.IceCandidate) webrtc.ICECandidateInit {
	return webrtc.ICECandidateInit{Candidate: c.Candidate, SDPMid: c.SDPMid, SDPMLineIndex: c.SDPMLineIndex}
}

func toProtoCandidate(c stream.IceCandidate) protocol.IceCandidate {
	return protocol.IceCandidate{Candidate: c.Candidate, SDPMid: c.SDPMid, SDPMLineIndex: c.SDPMLineIndex}
}

func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Snapshot{
		ViewID: m.viewID, ViewName: m.viewName, ViewStatus: m.viewStatus,
		PublishActive: m.pubActive, PublishPaused: m.pubPaused.Load(), PublishStartedAt: m.pubStartedAt,
		PublishStatus: m.pubStatus,
		PublishName:   m.pubOpts.Name, PublishAccessibility: m.pubOpts.Accessibility,
		PublishViewerLimit: m.pubOpts.ViewerLimit, PublishBitrate: m.pubOpts.Bitrate,
		PublishFPS: m.pubOpts.FPS, PublishResolution: m.pubOpts.Resolution,
		PublishHardware: m.pubOpts.Hardware, PublishAudio: m.pubOpts.Audio,
		AudioMuted: m.audioMuted.Load(), AudioVolume: m.AudioVolume(),
		FramesIn: m.framesIn.Load(), FramesOut: m.framesOut.Load(),
		PublishDebug: m.pubOpts.Debug,
	}
	if m.pub != nil {
		s.AudioActive = m.pub.audioActive
		s.PublishCodec = m.pub.codec
	} else if m.pubOpts.VideoCodec != "" {
		s.PublishCodec = streamspec.NormalizeVideoCodec(m.pubOpts.VideoCodec)
	}
	return s
}

// SetPublishPaused suspend ou reprend l'envoi des trames video/audio de la
// publication active. Les flux et spectateurs restent connectes.
func (m *Manager) SetPublishPaused(paused bool) {
	m.mu.Lock()
	active := m.pubActive && m.pub != nil
	m.mu.Unlock()
	if !active {
		return
	}
	if m.pubPaused.Swap(paused) != paused {
		m.onChange()
	}
}

func (m *Manager) TogglePublishPause() {
	m.SetPublishPaused(!m.pubPaused.Load())
}

// AudioVolume renvoie le volume de lecture des flux (0..100).
func (m *Manager) AudioVolume() int {
	return streamspec.ClampVolume(int(m.audioVolume.Load()))
}

// SetAudioVolume regle le volume de lecture des flux (0..100), applique aux
// prochains blocs PCM decodes.
func (m *Manager) SetAudioVolume(volume int) {
	volume = streamspec.ClampVolume(volume)
	if int(m.audioVolume.Swap(int32(volume))) != volume { //nolint:gosec // volume borne 0..100 par streamspec.ClampVolume
		m.onChange()
	}
}

func (m *Manager) SetAudioMuted(muted bool) {
	m.audioMuted.Store(muted)
	if muted {
		m.mu.Lock()
		v := m.view
		m.mu.Unlock()
		if v != nil {
			v.mu.Lock()
			if v.audio != nil {
				v.audio.close()
				v.audio = nil
			}
			v.mu.Unlock()
		}
	}
	m.onChange()
}

// WithFrame execute fn avec la trame courante pendant laquelle le verrou de
// lecture est tenu : la Pix reste stable et n'est pas remplacee par le
// decodage suivant tant que fn n'a pas rendu. Le pointeur ne doit pas etre
// conserve apres le retour de fn (seul un consommateur synchrone est permis).
func (m *Manager) WithFrame(fn func(*Frame)) {
	m.frameMu.RLock()
	defer m.frameMu.RUnlock()
	if m.frame != nil {
		fn(m.frame)
	}
}

func (m *Manager) setFrame(f *Frame) {
	if !ValidFrame(f) {
		return
	}
	m.frameMu.Lock()
	m.frame = f
	m.frameMu.Unlock()
	m.framesIn.Add(1)
	if m.opt.OnFrame != nil {
		m.opt.OnFrame()
	}
}

// Reset libere tout l'etat media sans envoyer de commande au serveur
// (utilise a la deconnexion).
func (m *Manager) Reset() {
	m.mu.Lock()
	v := m.detachViewLocked()
	p := m.detachPublishLocked()
	m.pendingCands = map[string][]stream.IceCandidate{}
	m.mu.Unlock()
	if v != nil {
		go m.closeViewSession(v, false)
	}
	if p != nil {
		p.shutdown()
	}
	m.clearFrame(false)
	m.onChange()
}
