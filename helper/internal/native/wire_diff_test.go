package native

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// References : implementations d'origine conservees pour les tests
// differentiels (parsers et assemblage de commandes).
func refSplitLines(payload string) []string {
	var out []string
	cur := strings.Builder{}
	flush := func() {
		s := strings.Trim(cur.String(), "\r\n\x00")
		if s == "" {
			return
		}
		s = strings.TrimLeftFunc(s, func(r rune) bool { return r < 32 || r == 127 })
		if s != "" {
			out = append(out, s)
		}
		cur.Reset()
	}
	for i := range len(payload) {
		c := payload[i]
		if c == '\n' || c == '\r' || c == 0 {
			flush()
			continue
		}
		cur.WriteByte(c)
	}
	flush()
	return out
}

func refParseLine(line string) (string, map[string]string) {
	params := map[string]string{}
	parts := strings.Split(line, " ")
	if len(parts) == 0 || parts[0] == "" {
		return "", params
	}
	name := ""
	idx := 0
	if isCommandName(parts[0]) {
		name = parts[0]
		idx = 1
	}
	for _, p := range parts[idx:] {
		if p == "" {
			continue
		}
		k, v, ok := strings.Cut(p, "=")
		if !ok {
			params[unescapeTS3(k)] = ""
			continue
		}
		params[unescapeTS3(k)] = unescapeTS3(v)
	}
	return name, params
}

func refEscapeTS3(s string) string {
	var b strings.Builder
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
				i++
				continue
			}
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

func refBuildCommand(name string, kv ...[2]string) string {
	var b strings.Builder
	b.WriteString(name)
	for _, p := range kv {
		b.WriteByte(' ')
		b.WriteString(p[0])
		if strings.HasPrefix(p[0], "-") && p[1] == "" {
			continue
		}
		b.WriteByte('=')
		b.WriteString(refEscapeTS3(p[1]))
	}
	return b.String()
}

func TestWireDifferential(t *testing.T) {
	alphabet := []string{"a", "Z", "0", "_", " ", "=", "\\", "/", "|", "\r", "\n", "\x00", "\t", "\x01", "\x7f", "é"}
	rng := rand.New(rand.NewSource(42)) //nolint:gosec // RNG deterministe de test, pas un usage cryptographique
	for range 2000 {
		var sb strings.Builder
		n := rng.Intn(40)
		for range n {
			sb.WriteString(alphabet[rng.Intn(len(alphabet))])
		}
		s := sb.String()
		if got, want := splitLines(s), refSplitLines(s); !reflect.DeepEqual(got, want) {
			t.Fatalf("splitLines(%q) = %#v, attendu %#v", s, got, want)
		}
		gn, gp := parseLine(s)
		wn, wp := refParseLine(s)
		if gn != wn || !reflect.DeepEqual(gp, wp) {
			t.Fatalf("parseLine(%q) = %q %#v, attendu %q %#v", s, gn, gp, wn, wp)
		}
	}
	names := []string{"setupstream", "streamsignaling", "cmd_1", "bad|name", "-flag", "x=y"}
	for range 1000 {
		name := names[rng.Intn(len(names))]
		n := rng.Intn(5)
		kv := make([][2]string, n)
		for j := range kv {
			kv[j][0] = alphabet[rng.Intn(len(alphabet))] + alphabet[rng.Intn(len(alphabet))]
			var sb strings.Builder
			for range rng.Intn(20) {
				sb.WriteString(alphabet[rng.Intn(len(alphabet))])
			}
			kv[j][1] = sb.String()
			if j == 0 && strings.HasPrefix(kv[j][0], "-") && rng.Intn(2) == 0 {
				kv[j][1] = ""
			}
		}
		if got, want := buildCommand(name, kv...), refBuildCommand(name, kv...); got != want {
			t.Fatalf("buildCommand(%q, %#v) = %q, attendu %q", name, kv, got, want)
		}
		for _, p := range kv {
			var sb strings.Builder
			writeEscapedTS3(&sb, p[1])
			if got, want := sb.String(), refEscapeTS3(p[1]); got != want {
				t.Fatalf("writeEscapedTS3(%q) = %q, attendu %q", p[1], got, want)
			}
		}
	}
}
