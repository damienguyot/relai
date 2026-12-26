package media

import "strings"

// alignAnswerOrigin recopie la ligne o= de l'offre dans la reponse SDP.
// Le client TS6 officiel compare la version de session (3e champ de o=,
// convertie en uint64) de la reponse a celle de son offre en vol et ignore
// silencieusement la reponse si elles different. Pion ecrit un timestamp
// comme version ; la reponse doit reprendre l'origine de l'offre.
func alignAnswerOrigin(answerSDP, offerSDP string) string {
	origin := findOriginLine(offerSDP)
	if origin == "" {
		return answerSDP
	}
	segments := strings.SplitAfter(answerSDP, "\n")
	replaced := false
	for i, seg := range segments {
		content := strings.TrimRight(seg, "\r\n")
		if !strings.HasPrefix(content, "o=") {
			continue
		}
		ending := seg[len(content):]
		segments[i] = origin + ending
		replaced = true
		break
	}
	if !replaced {
		return answerSDP
	}
	return strings.Join(segments, "")
}

func findOriginLine(sdp string) string {
	for _, line := range strings.SplitAfter(sdp, "\n") {
		content := strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(content, "o=") {
			return content
		}
	}
	return ""
}
