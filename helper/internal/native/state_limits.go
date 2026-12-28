package native

import (
	"strings"
	"unicode/utf8"
)

// Bornes de l'etat natif alimente par les notifications du serveur TS6.
// Un serveur hostile peut annoncer un nombre arbitraire de flux, de clients
// ou de demandes de visionnage : sans plafond, les maps et les commandes de
// decouverte croissent jusqu'a epuiser la memoire du processus TS3.
const (
	maxTrackedStreams      = 256
	maxTrackedClients      = 2048
	maxPendingJoinRequests = 256
	// Plafond dur de spectateurs simultanes d'un partage local, au-dessus de la
	// limite produit maximale (1000) : borne les PeerConnections et goroutines.
	maxPublishViewers      = 1024
	maxRemoteIDBytes       = 256
	maxRemoteStreamNameLen = 512
	maxRemoteNicknameLen   = 256
	maxJoinMessageLen      = 1024
	maxRemoteMessageLen    = 1024
	maxWatchOfferBytes     = 16 << 10
	// Nombres de notifications correlees conservees pour une commande en attente.
	maxPendingCommandNotes = 8
	// Charge utile JSON maximale d'une notification streamsignaling.
	maxSignalingJSONBytes = 64 << 10
	// Au-dela de cette taille de paquet, les valeurs stockees sont clonees
	// pour ne pas retenir la charge utile complete via une sous-chaine Go.
	maxStoredLineBytes = 4096
)

// truncateUTF8Bytes coupe s a max octets sans casser un caractere UTF-8.
func truncateUTF8Bytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	i := max
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i]
}

// cloneParamValues detache les cles et valeurs d'une notification volumineuse
// de son tampon d'origine : sans cela, conserver un pseudo, un nom court ou
// une note correlee retiendrait toute la charge utile jusqu'a sa suppression.
func cloneParamValues(params map[string]string) map[string]string {
	out := make(map[string]string, len(params))
	for k, v := range params {
		out[strings.Clone(k)] = strings.Clone(v)
	}
	return out
}
