package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"relai/helper/internal/streamspec"
)

// ICEServer decrit un serveur ICE (STUN et/ou TURN) pour WebRTC.
// URLs accepte stun:, turn: et turns: (eventuellement ?transport=tcp).
type ICEServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

// LastStream memorise les derniers reglages de partage utilises pour
// pre-remplir le dialogue de partage.
type LastStream struct {
	Name             string `json:"name"`
	Resolution       string `json:"resolution"`
	FPS              int    `json:"fps"`
	VideoCodec       string `json:"videoCodec"`
	Hardware         bool   `json:"hardware"`
	Bitrate          int    `json:"bitrate"`
	AudioBitrateKbps int    `json:"audioBitrateKbps"`
	Accessibility    int    `json:"accessibility"`
	ViewerLimit      int    `json:"viewerLimit"`
	Audio            bool   `json:"audio"`
	AudioMode        string `json:"audioMode"`
	MasterVolume     int    `json:"masterVolume"`
	HideCursor       bool   `json:"hideCursor"`
	Debug            bool   `json:"debug"`
}

// Normalize borne les champs du dernier partage sur les domaines valides du
// dialogue de partage (regles canoniques dans internal/streamspec).
func (s *LastStream) Normalize() {
	s.Name = streamspec.NormalizeStreamName(s.Name)
	s.Resolution = streamspec.NormalizeResolutionChoice(s.Resolution)
	s.VideoCodec = streamspec.NormalizeVideoCodec(s.VideoCodec)
	s.FPS = streamspec.NormalizeFPSChoiceForCodec(s.FPS, s.VideoCodec)
	s.Bitrate = streamspec.NormalizePreferenceBitrate(s.Bitrate)
	s.AudioBitrateKbps = streamspec.NormalizeAudioBitrateChoice(s.AudioBitrateKbps)
	s.Accessibility = streamspec.NormalizeAccessibility(s.Accessibility)
	s.ViewerLimit = streamspec.NormalizeViewerLimit(s.ViewerLimit)
	s.MasterVolume = streamspec.NormalizeMasterVolume(s.MasterVolume)
	s.AudioMode = streamspec.NormalizeAudioMode(s.AudioMode)
}

// Config est l'unique schema des preferences utilisateur persistees.
// Les anciens fichiers du helper separe restent lisibles : les cles inconnues
// sont ignorees et les champs absents prennent leur valeur par defaut.
type Config struct {
	ShareAudio           bool        `json:"shareAudio"`
	ExcludeTeamSpeak     bool        `json:"excludeTeamSpeak"`
	Volume               int         `json:"volume"`
	Language             string      `json:"language"`
	PlayStreamStartSound bool        `json:"playStreamStartSound"`
	PlayStreamStopSound  bool        `json:"playStreamStopSound"`
	StreamStartSoundFile string      `json:"streamStartSoundFile"`
	StreamStopSoundFile  string      `json:"streamStopSoundFile"`
	ShowUpdateAlert      bool        `json:"showUpdateAlert"`
	ICEServers           []ICEServer `json:"iceServers,omitempty"`
	LastStream           *LastStream `json:"lastStream,omitempty"`
}

const (
	FileName                = "config.json"
	DefaultVolume           = 100
	MaxVolume               = 100
	DefaultStreamStartSound = "stream-starting.mp3"
	DefaultStreamStopSound  = "stream-stopped.mp3"
)

// defaultICEURLs est immuable : DefaultICEServers fournit une nouvelle liste
// de serveurs mais partage ce tableau d'URLs pour eviter des allocations au
// demarrage (budget TestPerfBudgetStartupRouterAllocs).
var defaultICEURLs = [...]string{"stun:stun.l.google.com:19302", "stun:stun.cloudflare.com:3478"}

// DefaultICEServers fournit la traversee NAT de base (STUN public) quand
// l'utilisateur n'a pas configure ses propres serveurs ICE. Un TURN
// (eventuellement avec identifiants) peut etre ajoute via config.json.
func DefaultICEServers() []ICEServer {
	return []ICEServer{{URLs: defaultICEURLs[:]}}
}

// Default retourne les preferences par defaut (aucune lecture disque).
func Default() Config {
	return Config{
		ShareAudio:           false,
		ExcludeTeamSpeak:     true,
		Volume:               DefaultVolume,
		Language:             DefaultLanguage,
		PlayStreamStartSound: true,
		PlayStreamStopSound:  true,
		StreamStartSoundFile: DefaultStreamStartSound,
		StreamStopSoundFile:  DefaultStreamStopSound,
		ShowUpdateAlert:      true,
		ICEServers:           DefaultICEServers(),
	}
}

// Normalize borne le volume dans [0, MaxVolume] et nettoie les serveurs ICE.
func (c *Config) Normalize() {
	if c.Volume < 0 {
		c.Volume = 0
	}
	if c.Volume > MaxVolume {
		c.Volume = MaxVolume
	}
	c.Language = NormalizeLanguage(c.Language)
	c.StreamStartSoundFile = strings.TrimSpace(c.StreamStartSoundFile)
	c.StreamStopSoundFile = strings.TrimSpace(c.StreamStopSoundFile)
	if c.StreamStartSoundFile == "" {
		c.StreamStartSoundFile = DefaultStreamStartSound
	}
	if c.StreamStopSoundFile == "" {
		c.StreamStopSoundFile = DefaultStreamStopSound
	}
	if c.LastStream != nil {
		s := *c.LastStream
		s.Normalize()
		c.LastStream = &s
	}
	if len(c.ICEServers) == 0 {
		c.ICEServers = DefaultICEServers()
		return
	}
	dirty := false
	nonEmpty := 0
	for _, s := range c.ICEServers {
		if s.Username != strings.TrimSpace(s.Username) {
			dirty = true
		}
		for _, u := range s.URLs {
			trimmed := strings.TrimSpace(u)
			if trimmed != u || trimmed == "" {
				dirty = true
			}
			if trimmed != "" {
				nonEmpty++
			}
		}
	}
	if nonEmpty == 0 {
		c.ICEServers = DefaultICEServers()
		return
	}
	if !dirty {
		return
	}
	out := make([]ICEServer, 0, len(c.ICEServers))
	for _, s := range c.ICEServers {
		urls := make([]string, 0, len(s.URLs))
		for _, u := range s.URLs {
			u = strings.TrimSpace(u)
			if u != "" {
				urls = append(urls, u)
			}
		}
		if len(urls) == 0 {
			continue
		}
		s.URLs = urls
		s.Username = strings.TrimSpace(s.Username)
		out = append(out, s)
	}
	c.ICEServers = out
}

// Load lit config.json depuis dataDir. Un fichier absent donne les defauts ;
// les cles heritees inconnues sont ignorees.
func Load(dataDir string) (Config, error) {
	cfg := Default()
	path := filepath.Join(dataDir, FileName)
	data, err := os.ReadFile(path) //nolint:gosec // config.json lu dans le dossier de donnees Relai
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}), &cfg); err != nil {
		return cfg, err
	}
	cfg.Normalize()
	return cfg, nil
}

// Save ecrit config.json atomiquement (fichier temporaire puis renommage).
func Save(dataDir string, cfg Config) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	cfg.Normalize()
	// Les champs de Config sont toujours serialisables : l'erreur de
	// json.MarshalIndent est impossible et ignoree volontairement.
	data, _ := json.MarshalIndent(cfg, "", "  ")
	data = append(data, '\n')
	path := filepath.Join(dataDir, FileName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
