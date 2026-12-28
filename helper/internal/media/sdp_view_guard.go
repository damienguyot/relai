package media

import (
	"errors"
	"strings"
)

// validateViewOfferSDP limite l'offre distante a une piste video et une piste
// audio : Pion alloue un tampon SRTP de 1 Mio par piste non lue, et les pistes
// surnumeraires refusees par admitTrack ne sont jamais drainees.
func validateViewOfferSDP(offer string) error {
	videos, audios := 0, 0
	for _, line := range strings.Split(offer, "\n") {
		line = strings.TrimSuffix(line, "\r")
		switch {
		case strings.HasPrefix(line, "m=video "):
			videos++
		case strings.HasPrefix(line, "m=audio "):
			audios++
		case strings.HasPrefix(line, "m="):
			return errors.New("offre SDP avec section media non supportee")
		}
	}
	if videos > 1 || audios > 1 {
		return errors.New("offre SDP avec trop de pistes media")
	}
	return nil
}
