// Package native implements the TS6 stream protocol directly on the
// TeamSpeak 3 client session, without a second client connection.
package native

import (
	"strings"
	"unicode/utf8"
)

// splitLines decoupe un payload de paquet commande (plusieurs lignes separees
// par \n, \r ou octet nul) et retire les octets de controle de tete. Les lignes
// sont des sous-chaines du payload (aucune copie).
func splitLines(payload string) []string {
	return splitLinesInto(payload, nil)
}

// splitLinesInto reutilise la tranche out (remise a longueur zero) pour eviter
// une allocation par paquet lorsque l'appelant possede un espace de travail.
func splitLinesInto(payload string, out []string) []string {
	out = out[:0]
	start := 0
	for i := 0; i <= len(payload); i++ {
		if i != len(payload) && payload[i] != '\n' && payload[i] != '\r' && payload[i] != 0 {
			continue
		}
		if i > start {
			s := strings.TrimLeftFunc(payload[start:i], func(r rune) bool { return r < 32 || r == 127 })
			if s != "" {
				if out == nil {
					out = make([]string, 0, 4)
				}
				out = append(out, s)
			}
		}
		start = i + 1
	}
	return out
}

// nextRecord extrait l'enregistrement suivant d'une ligne TS3 a plusieurs
// enregistrements separes par '|'. TS3 echappe le pipe litteral en \p, donc
// tout '|' brut separe deux enregistrements.
func nextRecord(line string) (rec, rest string, more bool) {
	if i := strings.IndexByte(line, '|'); i >= 0 {
		return line[:i], line[i+1:], true
	}
	return line, "", false
}

// parseLine lit une ligne de commande TS3 en nom et parametres desechappes.
// Le decoupage manuel evite la tranche de strings.Split ; la map est
// pre-dimensionnee pour 16 parametres (les notifications TS3 en comptent
// souvent plus de 8).
func parseLine(line string) (name string, params map[string]string) {
	return parseLineInto(make(map[string]string, 16), line)
}

// parseLineInto ecrit le resultat dans dst (vide au prealable), ou l'alloue si
// dst est nil. Le contrat est synchrone : l'appelant ne doit pas conserver dst
// au-dela du traitement courant s'il provient d'un espace de travail reutilise.
func parseLineInto(dst map[string]string, line string) (name string, params map[string]string) {
	if dst == nil {
		dst = make(map[string]string, 16)
	} else {
		clear(dst)
	}
	params = dst
	if line == "" || line[0] == ' ' {
		return "", params
	}
	end := 0
	for end < len(line) && line[end] != ' ' {
		end++
	}
	pos := 0
	if isCommandName(line[:end]) {
		name = line[:end]
		pos = end
	}
	return name, parseParamsAt(dst, line, pos)
}

// parseParamsAt analyse les couples cle=valeur a partir de pos dans s sans
// vider dst (l'appelant choisit d'effacer ou de conserver les champs herites).
func parseParamsAt(dst map[string]string, s string, pos int) map[string]string {
	n := len(s)
	for pos < n {
		for pos < n && s[pos] == ' ' {
			pos++
		}
		if pos >= n {
			break
		}
		start := pos
		for pos < n && s[pos] != ' ' {
			pos++
		}
		tok := s[start:pos]
		if eq := strings.IndexByte(tok, '='); eq >= 0 {
			dst[unescapeTS3(tok[:eq])] = unescapeTS3(tok[eq+1:])
		} else {
			dst[unescapeTS3(tok)] = ""
		}
	}
	return dst
}

// parseParamsInto analyse une suite de parametres sans nom de commande (cas
// des enregistrements groupes TS3 apres le premier), en vidant dst au prealable.
func parseParamsInto(dst map[string]string, s string) map[string]string {
	if dst == nil {
		dst = make(map[string]string, 16)
	} else {
		clear(dst)
	}
	return parseParamsAt(dst, s, 0)
}

func isCommandName(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}

func unescapeTS3(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	// Boucle C classique : i est avance manuellement dans le corps apres un
	// caractere d'echappement, incompatible avec une range loop.
	for i := 0; i < len(s); i++ { //nolint:intrange // i avance dans le corps
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case '\\':
			b.WriteByte('\\')
		case '/':
			b.WriteByte('/')
		case 's':
			b.WriteByte(' ')
		case 'p':
			b.WriteByte('|')
		case 'a':
			b.WriteByte('\a')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'v':
			b.WriteByte('\v')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// writeEscapedTS3 ecrit s echappee directement dans b (evite une allocation
// intermediaire par valeur dans buildCommand).
func writeEscapedTS3(b *strings.Builder, s string) {
	for i := 0; i < len(s); {
		c := s[i]
		switch c {
		case '\\':
			b.WriteString(`\\`)
			i++
		case '/':
			b.WriteString(`\/`)
			i++
		case ' ':
			b.WriteString(`\s`)
			i++
		case '|':
			b.WriteString(`\p`)
			i++
		case '\a':
			b.WriteString(`\a`)
			i++
		case '\b':
			b.WriteString(`\b`)
			i++
		case '\f':
			b.WriteString(`\f`)
			i++
		case '\n':
			b.WriteString(`\n`)
			i++
		case '\r':
			b.WriteString(`\r`)
			i++
		case '\t':
			b.WriteString(`\t`)
			i++
		case '\v':
			b.WriteString(`\v`)
			i++
		default:
			if c < 0x20 {
				_, sz := utf8.DecodeRuneInString(s[i:])
				if sz < 1 {
					sz = 1
				}
				i += sz
				continue
			}
			b.WriteByte(c)
			i++
		}
	}
}

// buildCommand assemble une commande avec ses parametres dans l'ordre fourni.
func buildCommand(name string, kv ...[2]string) string {
	var b strings.Builder
	b.Grow(len(name) + len(kv)*16)
	b.WriteString(name)
	for _, p := range kv {
		b.WriteByte(' ')
		b.WriteString(p[0])
		if strings.HasPrefix(p[0], "-") && p[1] == "" {
			continue
		}
		b.WriteByte('=')
		writeEscapedTS3(&b, p[1])
	}
	return b.String()
}
