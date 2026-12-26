package media

import (
	"math"
	"sync"
	"time"
)

const (
	statsBitrateBucketMs = 100
	statsBitrateBuckets  = 20 // fenetre glissante de 2 s
	statsFrameWindow     = 120
	statsDecodeWindow    = 60
	statsInputQueue      = 64
	statsTLSVersion      = "DTLS 1.2"
)

// VideoInfo regroupe les statistiques de la piste video en cours de visionnage.
// Les tailles sont en octets bruts (le formatage KB/MB/GB est fait cote Qt).
type VideoInfo struct {
	Decoder              string  `json:"decoder"`
	TLSVersion           string  `json:"tlsVersion"`
	BitrateKbps          float64 `json:"bitrateKbps"`
	PacketLossPct        float64 `json:"packetLossPct"`
	FrameTimeAvgMs       float64 `json:"frameTimeAvgMs"`
	FrameTimeJitterMs    float64 `json:"frameTimeJitterMs"`
	RetransmitPct        float64 `json:"retransmitPct"`
	DecodeTimeMs         float64 `json:"decodeTimeMs"`
	PacketsReceived      uint64  `json:"packetsReceived"`
	BytesReceived        uint64  `json:"bytesReceived"`
	PacketsRetransmitted uint64  `json:"packetsRetransmitted"`
	BytesRetransmitted   uint64  `json:"bytesRetransmitted"`

	// Champs internes de diagnostic, non exposes a Qt.
	FramesDecoded      uint64  `json:"-"`
	TimeToFirstFrameMs float64 `json:"-"`
	LostPackets        uint64  `json:"-"`
	PLICount           uint64  `json:"-"`
}

type viewMetrics struct {
	mu sync.Mutex

	start       time.Time
	firstPacket time.Time
	lastPacket  time.Time

	packetsReceived      uint64
	bytesReceived        uint64
	packetsRetransmitted uint64
	bytesRetransmitted   uint64
	lost                 uint64
	pliCount             uint64

	bitrateSlots [statsBitrateBuckets]int64
	bitrateBytes [statsBitrateBuckets]uint64

	decoder    string
	tlsVersion string

	lastFrame          time.Time
	haveFrame          bool
	firstFrame         time.Time
	framesDecoded      uint64
	frameIntervals     [statsFrameWindow]float64
	frameIntervalIdx   int
	frameIntervalCount int

	inputTimes  [statsInputQueue]time.Time
	inputHead   int
	inputCount  int
	decodeTimes [statsDecodeWindow]float64
	decodeIdx   int
	decodeCount int
}

func newViewMetrics() *viewMetrics {
	return newViewMetricsAt(time.Now())
}

func newViewMetricsAt(now time.Time) *viewMetrics {
	return &viewMetrics{start: now, tlsVersion: statsTLSVersion}
}

// SetDecoder enregistre le decodeur affiche (ffmpeg + codec).
func (m *viewMetrics) SetDecoder(codec string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.decoder = "ffmpeg (" + codec + ")"
	m.mu.Unlock()
}

func (m *viewMetrics) OnPacket(now time.Time, payloadBytes int, retransmitted bool) {
	m.onPacket(now, payloadBytes, retransmitted, 0, false)
}

// OnPacketWithLost met a jour les compteurs paquet et les pertes sous un seul
// verrou (chemin chaud : un paquet RTP par appel).
func (m *viewMetrics) OnPacketWithLost(now time.Time, payloadBytes int, retransmitted bool, lost uint64) {
	m.onPacket(now, payloadBytes, retransmitted, lost, true)
}

func (m *viewMetrics) onPacket(now time.Time, payloadBytes int, retransmitted bool, lost uint64, setLost bool) {
	if m == nil {
		return
	}
	if payloadBytes < 0 {
		payloadBytes = 0
	}
	m.mu.Lock()
	if m.start.IsZero() {
		m.start = now
	}
	if m.firstPacket.IsZero() {
		m.firstPacket = now
	}
	m.lastPacket = now
	n := uint64(payloadBytes)
	m.packetsReceived++
	m.bytesReceived += n
	if retransmitted {
		m.packetsRetransmitted++
		m.bytesRetransmitted += n
	}
	if setLost {
		m.lost = lost
	}
	slot := now.UnixNano() / int64(statsBitrateBucketMs*time.Millisecond)
	idx := int(slot % statsBitrateBuckets)
	if idx < 0 {
		idx += statsBitrateBuckets
	}
	if m.bitrateSlots[idx] != slot {
		m.bitrateSlots[idx] = slot
		m.bitrateBytes[idx] = 0
	}
	m.bitrateBytes[idx] += n
	m.mu.Unlock()
}

func (m *viewMetrics) SetLost(lost uint64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.lost = lost
	m.mu.Unlock()
}

func (m *viewMetrics) OnPLI() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.pliCount++
	m.mu.Unlock()
}

// OnInputFrame note l'instant ou une image complete part vers le decodeur.
func (m *viewMetrics) OnInputFrame(now time.Time) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.inputCount == len(m.inputTimes) {
		m.inputHead = (m.inputHead + 1) % len(m.inputTimes)
		m.inputCount--
	}
	idx := (m.inputHead + m.inputCount) % len(m.inputTimes)
	m.inputTimes[idx] = now
	m.inputCount++
	m.mu.Unlock()
}

// OnDecodedFrame note une image decodee : latence entree -> BMP et intervalle
// entre images pour la fluctuation frametime.
func (m *viewMetrics) OnDecodedFrame(now time.Time) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.firstFrame.IsZero() {
		m.firstFrame = now
	}
	m.framesDecoded++
	if m.haveFrame {
		dt := now.Sub(m.lastFrame).Seconds() * 1000
		if dt > 0 {
			m.frameIntervals[m.frameIntervalIdx] = dt
			m.frameIntervalIdx = (m.frameIntervalIdx + 1) % len(m.frameIntervals)
			if m.frameIntervalCount < len(m.frameIntervals) {
				m.frameIntervalCount++
			}
		}
	}
	m.lastFrame = now
	m.haveFrame = true
	if m.inputCount > 0 {
		ts := m.inputTimes[m.inputHead]
		m.inputHead = (m.inputHead + 1) % len(m.inputTimes)
		m.inputCount--
		lat := now.Sub(ts).Seconds() * 1000
		if lat < 0 {
			lat = 0
		}
		m.decodeTimes[m.decodeIdx] = lat
		m.decodeIdx = (m.decodeIdx + 1) % len(m.decodeTimes)
		if m.decodeCount < len(m.decodeTimes) {
			m.decodeCount++
		}
	}
	m.mu.Unlock()
}

// ElapsedMs retourne le temps ecoule depuis la creation des metriques.
func (m *viewMetrics) ElapsedMs(now time.Time) float64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.start.IsZero() {
		return 0
	}
	return now.Sub(m.start).Seconds() * 1000
}

func (m *viewMetrics) Snapshot() VideoInfo {
	return m.snapshotAt(time.Now())
}

func (m *viewMetrics) snapshotAt(now time.Time) VideoInfo {
	if m == nil {
		return VideoInfo{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	info := VideoInfo{
		Decoder:              m.decoder,
		TLSVersion:           m.tlsVersion,
		PacketsReceived:      m.packetsReceived,
		BytesReceived:        m.bytesReceived,
		PacketsRetransmitted: m.packetsRetransmitted,
		BytesRetransmitted:   m.bytesRetransmitted,
		FramesDecoded:        m.framesDecoded,
		LostPackets:          m.lost,
		PLICount:             m.pliCount,
	}
	if info.Decoder == "" {
		info.Decoder = "ffmpeg (en attente)"
	}
	if info.TLSVersion == "" {
		info.TLSVersion = statsTLSVersion
	}
	if total := m.packetsReceived + m.lost; total > 0 {
		info.PacketLossPct = float64(m.lost) / float64(total) * 100
	}
	if m.packetsReceived > 0 {
		info.RetransmitPct = float64(m.packetsRetransmitted) / float64(m.packetsReceived) * 100
	}

	// Debit sur la fenetre glissante de 2 s (ou depuis le premier paquet).
	bucketNs := int64(statsBitrateBucketMs * time.Millisecond)
	currentSlot := now.UnixNano() / bucketNs
	var windowBytes uint64
	for i := range statsBitrateBuckets {
		slot := m.bitrateSlots[i]
		if slot == 0 || slot > currentSlot || currentSlot-slot >= int64(statsBitrateBuckets) {
			continue
		}
		windowBytes += m.bitrateBytes[i]
	}
	if !m.firstPacket.IsZero() {
		window := now.Sub(m.firstPacket)
		if window <= 0 {
			window = time.Duration(statsBitrateBucketMs) * time.Millisecond
		}
		maxWindow := time.Duration(statsBitrateBuckets*statsBitrateBucketMs) * time.Millisecond
		if window > maxWindow {
			window = maxWindow
		}
		info.BitrateKbps = float64(windowBytes) * 8 / 1000 / window.Seconds()
	}

	if m.frameIntervalCount > 0 {
		var sum float64
		for i := range m.frameIntervalCount {
			sum += m.frameIntervals[i]
		}
		avg := sum / float64(m.frameIntervalCount)
		var sq float64
		for i := range m.frameIntervalCount {
			d := m.frameIntervals[i] - avg
			sq += d * d
		}
		info.FrameTimeAvgMs = avg
		info.FrameTimeJitterMs = math.Sqrt(sq / float64(m.frameIntervalCount))
	}
	if m.decodeCount > 0 {
		var sum float64
		for i := range m.decodeCount {
			sum += m.decodeTimes[i]
		}
		info.DecodeTimeMs = sum / float64(m.decodeCount)
	}
	if !m.firstFrame.IsZero() && !m.start.IsZero() {
		info.TimeToFirstFrameMs = m.firstFrame.Sub(m.start).Seconds() * 1000
	}
	return info
}

// VideoInfo retourne les statistiques de la session de visionnage active.
func (m *Manager) VideoInfo() VideoInfo {
	m.mu.Lock()
	v := m.view
	m.mu.Unlock()
	if v == nil || v.metrics == nil {
		return VideoInfo{}
	}
	return v.metrics.Snapshot()
}

// logViewStartup trace un echantillon toutes les 2 s pendant les 30 premieres
// secondes d'un visionnage (niveau Debug) pour diagnostiquer les ralentissements
// de demarrage.
var viewStartupInterval = 2 * time.Second

func (m *Manager) logViewStartup(s *viewSession) {
	ticker := time.NewTicker(viewStartupInterval)
	defer ticker.Stop()
	for range 15 {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
		if s.metrics == nil {
			return
		}
		now := time.Now()
		info := s.metrics.Snapshot()
		m.logger.Debug("visionnage stats",
			"t_ms", int64(s.metrics.ElapsedMs(now)),
			"paquets", info.PacketsReceived, "octets", info.BytesReceived,
			"pertes", info.LostPackets, "retrans_paquets", info.PacketsRetransmitted,
			"retrans_octets", info.BytesRetransmitted, "pli", info.PLICount,
			"images", info.FramesDecoded, "first_frame_ms", int64(info.TimeToFirstFrameMs),
			"bitrate_kbps", int64(info.BitrateKbps),
			"frametime_ms", int64(info.FrameTimeAvgMs),
			"jitter_ms", int64(info.FrameTimeJitterMs),
			"decode_ms", int64(info.DecodeTimeMs))
	}
}
