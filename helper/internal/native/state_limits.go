package native

import "unicode/utf8"

// Bornes de l'etat natif alimente par les notifications du serveur TS6.
// Un serveur hostile peut annoncer un nombre arbitraire de flux, de clients
// ou de demandes de visionnage : sans plafond, les maps et les commandes de
// decouverte croissent jusqu'a epuiser la memoire du processus TS3.
const (
	maxTrackedStreams      = 256
	maxTrackedClients      = 2048
	maxPendingJoinRequests = 256
	maxRemoteIDBytes       = 256
	maxRemoteStreamNameLen = 512
	maxRemoteNicknameLen   = 256
	maxJoinMessageLen      = 1024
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
