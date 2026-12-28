package native

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"relai/helper/internal/config"
	"relai/helper/internal/media"
	"relai/helper/internal/protocol"
)

// SendFunc envoie une ligne de commande TS3 sur la session existante.
// Retourne 0 si la commande a ete mise en file par le client TS3.
type SendFunc func(line string) int

// Options configure une session native. Preferences est fourni par le
// proprietaire des preferences (hostRouter) : App ne lit ni n'ecrit config.json.
type Options struct {
	Send        SendFunc
	Logger      *slog.Logger
	Debug       bool
	DebugFunc   func() bool
	Preferences config.Config
	// OnStreamStarted est appele pour un nouveau flux distant et apres la
	// confirmation serveur de notre propre partage (setupstream).
	OnStreamStarted func()
	// OnStreamStopped est appele quand un flux distant se termine ou apres
	// l'arret confirme de notre propre partage.
	OnStreamStopped func()
}

// Notifier recoit les demandes de rafraichissement de l'interface (etat ou
// image video) depuis une session.
type Notifier interface {
	Notify()
	NotifyFrame()
}

type cmdResult struct {
	notes []map[string]string
	err   error
}

type pendingCmd struct {
	waitNote string
	hasErr   bool
	err      error
	notes    []map[string]string
	ch       chan cmdResult
}

type joinReq struct {
	streamID  string
	viewer    protocol.Viewer
	message   string
	requestID string
	// slotReserved compte ce spectateur dans la limite de spectateurs des
	// l'acceptation, avant son ajout a pubPeers, pour que des demandes
	// simultanees ne depassent pas la limite.
	slotReserved bool
}

type watchResult struct {
	offer string
	name  string
	err   error
}

type App struct {
	mu                sync.Mutex
	send              SendFunc
	logger            *slog.Logger
	prefs             config.Config
	media             *media.Manager
	ui                Notifier
	onStreamStarted   func()
	onStreamStoppedCB func()

	connected bool
	selfID    uint16
	streams   map[string]protocol.Stream
	clients   map[uint16]string
	streaming map[uint16]bool
	asked     map[uint16]bool

	nextRC    atomic.Uint32
	pending   map[uint32]*pendingCmd
	watchWait map[string]chan watchResult

	parserPool    chan *packetWorkspace
	notifyBatch   int
	notifyPending bool

	joinReqs  map[string]joinReq
	joinOrder []string
	joinLook  map[string]joinReq
	joinSeq   int64

	pubStreamID    string
	pubPeers       map[string]uint16
	pubAccess      int
	pubViewerLimit int
	viewStreamID   string
	viewPeer       uint16
	viewName       string
	viewReady      bool
}

func toMediaICEServers(in []config.ICEServer) []media.ICEServer {
	out := make([]media.ICEServer, 0, len(in))
	for _, s := range in {
		out = append(out, media.ICEServer{URLs: s.URLs, Username: s.Username, Credential: s.Credential})
	}
	return out
}

func New(opt Options) *App {
	logger := opt.Logger
	if logger == nil {
		logger = slog.Default()
	}
	prefs := opt.Preferences
	prefs.Normalize()
	parserPool := make(chan *packetWorkspace, packetWorkspacePoolSize)
	parserPool <- newPacketWorkspace()
	a := &App{
		send:              opt.Send,
		logger:            logger,
		prefs:             prefs,
		onStreamStarted:   opt.OnStreamStarted,
		onStreamStoppedCB: opt.OnStreamStopped,
		streams:           map[string]protocol.Stream{},
		clients:           map[uint16]string{},
		streaming:         map[uint16]bool{},
		asked:             map[uint16]bool{},
		pending:           map[uint32]*pendingCmd{},
		watchWait:         map[string]chan watchResult{},
		joinReqs:          map[string]joinReq{},
		joinLook:          map[string]joinReq{},
		pubPeers:          map[string]uint16{},
		parserPool:        parserPool,
	}
	a.media = media.New(media.Options{
		Host:       mediaHost{a},
		OnChange:   a.onMediaChange,
		OnFrame:    a.onFrame,
		Logger:     logger,
		ICEServers: func() []media.ICEServer { return toMediaICEServers(a.Preferences().ICEServers) },
		Debug:      opt.Debug,
		DebugFunc:  opt.DebugFunc,
	})
	a.media.SetAudioVolume(prefs.Volume)
	return a
}

// Configure applique de nouvelles preferences a la session (volume de lecture
// effectif et options utilisees lors d'un partage). Aucune ecriture disque.
func (a *App) Configure(prefs config.Config) {
	prefs.Normalize()
	a.mu.Lock()
	a.prefs = prefs
	a.mu.Unlock()
	a.media.SetAudioVolume(prefs.Volume)
}

// Preferences retourne une copie des preferences appliquees a la session.
func (a *App) Preferences() config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.prefs
}

func (a *App) AttachUI(u Notifier) {
	a.mu.Lock()
	a.ui = u
	a.mu.Unlock()
}

func (a *App) Close() {
	if a.media != nil {
		a.media.Close()
	}
}

func (a *App) onMediaChange() { a.notifyUI() }
func (a *App) onFrame() {
	a.mu.Lock()
	u := a.ui
	a.mu.Unlock()
	if u != nil {
		u.NotifyFrame()
	}
}

func (a *App) notifyUI() {
	a.mu.Lock()
	u := a.ui
	if u == nil {
		a.mu.Unlock()
		return
	}
	if a.notifyBatch > 0 {
		a.notifyPending = true
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	u.Notify()
}

// beginNotifyBatch/endNotifyBatch coalescent les notifications emises pendant
// le traitement d'un paquet TS3 (ex. 50 notifycliententerview groupes) en un
// seul etat pousse a l'interface. Les notifications hors paquet restent
// immediates ; un paquet concurrent ou reentrant partage le compteur.
func (a *App) beginNotifyBatch() {
	a.mu.Lock()
	a.notifyBatch++
	a.mu.Unlock()
}

func (a *App) endNotifyBatch() {
	a.mu.Lock()
	if a.notifyBatch > 0 {
		a.notifyBatch--
	}
	if a.notifyBatch > 0 {
		a.mu.Unlock()
		return
	}
	pending := a.notifyPending
	a.notifyPending = false
	u := a.ui
	a.mu.Unlock()
	if pending && u != nil {
		u.Notify()
	}
}

func (a *App) logInfo(msg string, args ...any) { a.logger.Info(msg, args...) }
func (a *App) logWarn(msg string, args ...any) { a.logger.Warn(msg, args...) }

// OnConnected initialise l'etat pour une session TS3 etablie. Les clients
// deja visibles annonces avant la connexion (notifycliententerview) sont
// conserves et leurs flux sont demandes par requeststreaminfo.
func (a *App) OnConnected(selfID uint16) {
	a.mu.Lock()
	wasConnected := a.connected
	a.connected = true
	a.selfID = selfID
	if wasConnected {
		a.clients = map[uint16]string{}
		a.streaming = map[uint16]bool{}
		a.streams = map[string]protocol.Stream{}
		a.failPendingLocked(errors.New("session reconnectee"))
		a.failWatchWaitLocked(errors.New("session reconnectee"))
	}
	a.asked = map[uint16]bool{}
	a.clearPublishStateLocked()
	a.clearViewStateLocked()
	pending := make([]uint16, 0, len(a.streaming))
	for clid, on := range a.streaming {
		if on && clid != selfID {
			pending = append(pending, clid)
		}
	}
	a.mu.Unlock()
	a.logInfo("session TS3 connectee", "self", selfID)
	for _, clid := range pending {
		a.discover(clid)
	}
	a.notifyUI()
}

// OnDisconnected nettoie tout a la deconnexion TS3.
func (a *App) OnDisconnected() {
	a.mu.Lock()
	a.connected = false
	a.selfID = 0
	disconnectedErr := errors.New("deconnecte")
	a.failPendingLocked(disconnectedErr)
	a.failWatchWaitLocked(disconnectedErr)
	a.streams = map[string]protocol.Stream{}
	a.clients = map[uint16]string{}
	a.streaming = map[uint16]bool{}
	a.asked = map[uint16]bool{}
	a.clearPublishStateLocked()
	a.clearViewStateLocked()
	a.mu.Unlock()
	a.media.Reset()
	a.notifyUI()
}

func isResolved(p *pendingCmd) bool {
	return p.hasErr && (p.waitNote == "" || p.err != nil || len(p.notes) > 0)
}

// OnPacket traite le payload d'un paquet de commandes TS3 (plusieurs lignes).
func (a *App) OnPacket(payload string) {
	ws := a.acquirePacketWorkspace()
	a.beginNotifyBatch()
	defer func() {
		a.releasePacketWorkspace(ws)
		a.endNotifyBatch()
	}()
	// Une ligne courte d'un paquet volumineux (plusieurs lignes separees par
	// \n/\r/\0) pointe dans le tampon complet du paquet : detacher les valeurs
	// des que le paquet depasse la borne, pas seulement la ligne courante.
	detach := len(payload) > maxStoredLineBytes
	ws.lines = splitLinesInto(payload, ws.lines[:0])
	for _, line := range ws.lines {
		a.onLine(ws, line, detach)
	}
}

func (a *App) onLine(ws *packetWorkspace, line string, detach bool) {
	rec, rest, more := nextRecord(line)
	name, params := parseLineInto(ws.maps[0], rec)
	if detach {
		params = cloneParamValues(params)
	}
	if name == "error" {
		a.onErrorLine(params)
		return
	}
	if !strings.HasPrefix(name, "notify") {
		return
	}
	a.onNotification(name, params)
	// Ligne TS3 batchee : chaque enregistrement suivant herite du nom de la
	// commande et des champs omis par le serveur (ex. notifycliententerview
	// groupe tous les clients visibles, avec un client_is_streaming distinct
	// par enregistrement). Les deux maps alternent pour ne pas ecraser la map
	// precedente pendant la copie des champs herites.
	prev := params
	nextIdx := 1
	for more {
		rec, rest, more = nextRecord(rest)
		if rec == "" {
			continue
		}
		rp := parseParamsInto(ws.maps[nextIdx], rec)
		if detach {
			rp = cloneParamValues(rp)
		}
		for k, v := range prev {
			if _, ok := rp[k]; !ok {
				rp[k] = v
			}
		}
		a.onNotification(name, rp)
		prev = rp
		nextIdx ^= 1
	}
}

func (a *App) onErrorLine(params map[string]string) {
	rcStr := params["return_code"]
	if rcStr == "" {
		return
	}
	rc, err := strconv.ParseUint(rcStr, 10, 32)
	if err != nil {
		return
	}
	a.mu.Lock()
	p := a.pending[uint32(rc)]
	if p == nil {
		a.mu.Unlock()
		return
	}
	p.hasErr = true
	if id := truncateUTF8Bytes(params["id"], maxRemoteIDBytes); id != "" && id != "0" {
		msg := truncateUTF8Bytes(params["msg"], maxRemoteMessageLen)
		p.err = fmt.Errorf("erreur TS6 %s: %s", id, msg)
	}
	if isResolved(p) {
		delete(a.pending, uint32(rc))
		ch := p.ch
		res := cmdResult{notes: p.notes, err: p.err}
		a.mu.Unlock()
		select {
		case ch <- res:
		default:
		}
		return
	}
	a.mu.Unlock()
}

func (a *App) onNotificationWithRC(name string, params map[string]string) {
	rcStr := params["return_code"]
	if rcStr == "" {
		return
	}
	rc, err := strconv.ParseUint(rcStr, 10, 32)
	if err != nil {
		return
	}
	a.mu.Lock()
	p := a.pending[uint32(rc)]
	if p == nil || p.waitNote != name {
		a.mu.Unlock()
		return
	}
	// La map de parsing peut etre reutilisee au paquet suivant : les notes
	// conservees pour la commande en attente en prennent une copie, dans une
	// borne fixe (une seule note suffit a resoudre setupstream).
	if len(p.notes) < maxPendingCommandNotes {
		note := make(map[string]string, len(params))
		for k, v := range params {
			note[k] = v
		}
		p.notes = append(p.notes, note)
	}
	if isResolved(p) {
		delete(a.pending, uint32(rc))
		ch := p.ch
		res := cmdResult{notes: p.notes, err: p.err}
		a.mu.Unlock()
		select {
		case ch <- res:
		default:
		}
		return
	}
	a.mu.Unlock()
}

// sendCmd envoie une commande avec return_code et attend la ligne error
// corrlee. waitNote permet d'exiger en plus une notification correlee.
func (a *App) sendCmd(line, waitNote string, timeout time.Duration) ([]map[string]string, error) {
	rc := a.nextRC.Add(1)
	p := &pendingCmd{waitNote: waitNote, ch: make(chan cmdResult, 1)}
	a.mu.Lock()
	if !a.connected {
		a.mu.Unlock()
		return nil, errors.New("non connecte")
	}
	a.pending[rc] = p
	a.mu.Unlock()
	full := line + " return_code=" + strconv.FormatUint(uint64(rc), 10)
	if code := a.send(full); code != 0 {
		a.mu.Lock()
		delete(a.pending, rc)
		a.mu.Unlock()
		return nil, fmt.Errorf("envoi commande TS3 impossible (code %d)", code)
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case res := <-p.ch:
		return res.notes, res.err
	case <-timer.C:
		a.mu.Lock()
		delete(a.pending, rc)
		a.mu.Unlock()
		return nil, fmt.Errorf("delai depasse (%s)", strings.Fields(line)[0])
	}
}
