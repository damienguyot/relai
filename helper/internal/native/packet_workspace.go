package native

// packetWorkspace regroupe les buffers de parsing reutilises d'un paquet a
// l'autre : tranche de lignes et deux maps (la premiere ligne et les
// enregistrements groupes heritent alternativement de la precedente).
type packetWorkspace struct {
	lines []string
	maps  [2]map[string]string
}

const packetWorkspacePoolSize = 4

func newPacketWorkspace() *packetWorkspace {
	return &packetWorkspace{
		lines: make([]string, 0, 16),
		maps:  [2]map[string]string{make(map[string]string, 16), make(map[string]string, 16)},
	}
}

// acquirePacketWorkspace emprunte un espace libre sans bloquer : les paquets
// d'une session sont traites sequentiellement, le pool couvre aussi des appels
// concurrents exceptionnels sans creer de contention ni de fuite.
func (a *App) acquirePacketWorkspace() *packetWorkspace {
	if a.parserPool != nil {
		select {
		case ws := <-a.parserPool:
			return ws
		default:
		}
	}
	return newPacketWorkspace()
}

func (a *App) releasePacketWorkspace(ws *packetWorkspace) {
	if ws == nil {
		return
	}
	// Efface les references aux sous-chaines du payload avant de rendre
	// l'espace au pool (les en-tetes string du tableau doivent etre zeroes,
	// tronquer la tranche ne suffit pas pour le GC).
	clear(ws.lines)
	ws.lines = ws.lines[:0]
	if ws.maps[0] != nil {
		clear(ws.maps[0])
	}
	if ws.maps[1] != nil {
		clear(ws.maps[1])
	}
	if a.parserPool == nil {
		return
	}
	select {
	case a.parserPool <- ws:
	default:
	}
}
