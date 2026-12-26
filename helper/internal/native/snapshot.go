package native

// StreamItem est un flux visible dans la liste de l'interface.
type StreamItem struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	Name          string `json:"name,omitempty"`
	ClientID      uint16 `json:"clientId,omitempty"`
	Streamer      string `json:"streamer,omitempty"`
	Accessibility int    `json:"accessibility,omitempty"`
}

// RequestItem est une demande de visionnage presentee a l'utilisateur.
type RequestItem struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Snapshot est la projection de l'etat d'une session TS6 vers l'interface.
type Snapshot struct {
	Connected            bool
	SelfClientID         uint16
	StatusLine           string
	Streams              []StreamItem
	Requests             []RequestItem
	ViewingID            string
	PublishActive        bool
	PublishPaused        bool
	PublishStartedAt     int64
	PublishName          string
	PublishAccessibility int
	PublishViewerLimit   int
	PublishBitrate       int
	PublishFPS           int
	PublishResolution    string
	PublishCodec         string
	PublishHardware      bool
	PublishAudio         bool
	PublishViewers       []string
	ViewName             string
	ViewStatus           string
	PublishStatus        string
	AudioMuted           bool
	FramesIn             uint64
	FramesOut            uint64
	PublishDebug         bool
}
