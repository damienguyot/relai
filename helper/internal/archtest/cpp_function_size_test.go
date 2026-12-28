package archtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const cppMaxFunctionLines = 200

type cppToken struct {
	text    string
	line    int
	literal bool
}

type cppFunctionSpan struct {
	name      string
	startLine int
	endLine   int
}

type cppScope struct {
	kind    string
	fnName  string
	fnStart int
}

func walkCppSourceFiles(root string, fn func(rel, path string)) error {
	for _, rel := range []string{"qt", filepath.Join("plugin", "audio")} {
		dir := filepath.Join(root, rel)
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || (!strings.HasSuffix(path, ".cpp") && !strings.HasSuffix(path, ".h")) {
				return nil
			}
			relPath, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			fn(filepath.ToSlash(relPath), path)
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func TestCppFunctionLineLimit(t *testing.T) {
	root := repoRoot(t)
	err := walkCppSourceFiles(root, func(rel, path string) {
		data, err := os.ReadFile(path) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatalf("lecture %s: %v", rel, err)
		}
		for _, span := range findCppFunctions(string(data)) {
			if n := span.endLine - span.startLine + 1; n > cppMaxFunctionLines {
				t.Errorf("%s:%d: fonction %s fait %d lignes (> %d)", rel, span.startLine, span.name, n,
					cppMaxFunctionLines)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCppFunctionScanner(t *testing.T) {
	src := strings.Join([]string{
		"// commentaire avec { et }",
		"#define MACRO(x) \\",
		"    do { if (x) { } } while (0)",
		"namespace demo {",
		"const char* text = \"une chaine { } et \\\"guillemet\\\"\";",
		"const char* raw = R\"raw({ } )raw\";",
		"class Widget {",
		"public:",
		"    Widget() : value_(0) {}",
		"    void method(int a) const {",
		"        auto lambda = [&](int x) { return x + a; };",
		"        if (a > 0) { lambda(a); }",
		"    }",
		"    int value_;",
		"};",
		"",
		"template <typename T>",
		"bool freeFunction(T value) {",
		"    return value > 0;",
		"}",
		"} // namespace demo",
	}, "\n")
	got := findCppFunctions(src)
	want := map[string][2]int{
		"Widget":       {9, 9},
		"method":       {10, 13},
		"freeFunction": {17, 20},
	}
	if len(got) != len(want) {
		t.Fatalf("fonctions detectees = %+v, attendu %v", got, want)
	}
	for _, span := range got {
		lines, ok := want[span.name]
		if !ok {
			t.Errorf("fonction inattendue %q (%d-%d)", span.name, span.startLine, span.endLine)
			continue
		}
		if span.startLine != lines[0] || span.endLine != lines[1] {
			t.Errorf("%s: lignes %d-%d, attendu %d-%d", span.name, span.startLine, span.endLine, lines[0], lines[1])
		}
		delete(want, span.name)
	}
	for name := range want {
		t.Errorf("fonction %q non detectee", name)
	}
}

func TestCppFunctionScannerDetectsLongFunction(t *testing.T) {
	var b strings.Builder
	b.WriteString("int longFunction() {\n")
	for range cppMaxFunctionLines {
		b.WriteString("    work();\n")
	}
	b.WriteString("}\n")
	spans := findCppFunctions(b.String())
	if len(spans) != 1 {
		t.Fatalf("fonctions detectees = %+v", spans)
	}
	if n := spans[0].endLine - spans[0].startLine + 1; n != cppMaxFunctionLines+2 {
		t.Fatalf("taille detectee = %d, attendu %d", n, cppMaxFunctionLines+2)
	}
}

func isCppIdent(text string) bool {
	if text == "" {
		return false
	}
	for i := range len(text) {
		c := text[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '$' || c >= 0x80 {
			continue
		}
		if i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

func isCppIdentStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '$' || c >= 0x80
}

func isCppIdentPart(c byte) bool {
	return isCppIdentStart(c) || (c >= '0' && c <= '9')
}

func isCppRawPrefix(prefix string) bool {
	switch prefix {
	case "R", "LR", "uR", "u8R", "UR":
		return true
	default:
		return false
	}
}

func skipCppRawString(src string, start int, line *int) int {
	i := start + 1 // apres le guillemet ouvrant
	delimStart := i
	for i < len(src) && src[i] != '(' && src[i] != '\n' && i-delimStart <= 16 {
		i++
	}
	if i >= len(src) || src[i] != '(' {
		return start + 1
	}
	delim := src[delimStart:i]
	closing := ")" + delim + "\""
	offset := strings.Index(src[i+1:], closing)
	if offset < 0 {
		*line += strings.Count(src[start:], "\n")
		return len(src)
	}
	end := i + 1 + offset + len(closing)
	*line += strings.Count(src[start:end], "\n")
	return end
}

func tokenizeCpp(src string) []cppToken {
	var tokens []cppToken
	n := len(src)
	line := 1
	atLineStart := true
	i := 0
	for i < n {
		c := src[i]
		if c == '\n' {
			line++
			i++
			atLineStart = true
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v' {
			i++
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '/' {
			i += 2
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '*' {
			i += 2
			for i+1 < n && (src[i] != '*' || src[i+1] != '/') {
				if src[i] == '\n' {
					line++
				}
				i++
			}
			if i+1 < n {
				i += 2
			} else {
				i = n
			}
			continue
		}
		if atLineStart && c == '#' {
			i++
			for i < n {
				if src[i] == '\\' && i+1 < n && src[i+1] == '\n' {
					line++
					i += 2
					continue
				}
				if src[i] == '\\' && i+2 < n && src[i+1] == '\r' && src[i+2] == '\n' {
					line++
					i += 3
					continue
				}
				if src[i] == '\n' {
					line++
					i++
					break
				}
				i++
			}
			atLineStart = true
			continue
		}
		atLineStart = false
		if c == '"' || c == '\'' {
			quote := c
			tokenLine := line
			start := i
			i++
			for i < n {
				if src[i] == '\\' {
					if i+1 < n && src[i+1] == '\n' {
						line++
					}
					i += 2
					continue
				}
				if src[i] == '\n' {
					line++
				}
				if src[i] == quote {
					i++
					break
				}
				i++
			}
			tokens = append(tokens, cppToken{text: src[start:i], line: tokenLine, literal: true})
			continue
		}
		if isCppIdentStart(c) {
			start := i
			tokenLine := line
			for i < n && isCppIdentPart(src[i]) {
				i++
			}
			word := src[start:i]
			if isCppRawPrefix(word) && i < n && src[i] == '"' {
				i = skipCppRawString(src, i, &line)
				tokens = append(tokens, cppToken{text: `"` + word + `"`, line: tokenLine, literal: true})
				continue
			}
			tokens = append(tokens, cppToken{text: word, line: tokenLine})
			continue
		}
		if c >= '0' && c <= '9' {
			start := i
			tokenLine := line
			for i < n && ((src[i] >= '0' && src[i] <= '9') || (src[i] >= 'a' && src[i] <= 'z') ||
				(src[i] >= 'A' && src[i] <= 'Z') || src[i] == '.' || src[i] == '_') {
				i++
			}
			tokens = append(tokens, cppToken{text: src[start:i], line: tokenLine})
			continue
		}
		tokens = append(tokens, cppToken{text: string(c), line: line})
		i++
	}
	return tokens
}

func stripCppTemplatePrefix(tokens []cppToken) []cppToken {
	if len(tokens) < 2 || tokens[0].text != "template" || tokens[1].text != "<" {
		return tokens
	}
	depth := 0
	for i := 1; i < len(tokens); i++ {
		switch tokens[i].text {
		case "<":
			depth++
		case ">":
			depth--
			if depth == 0 {
				return tokens[i+1:]
			}
		}
	}
	return tokens
}

func stripCppAttributes(tokens []cppToken) []cppToken {
	out := make([]cppToken, 0, len(tokens))
	for i := 0; i < len(tokens); {
		if tokens[i].text == "[" && i+1 < len(tokens) && tokens[i+1].text == "[" {
			j := i + 2
			for j+1 < len(tokens) && (tokens[j].text != "]" || tokens[j+1].text != "]") {
				j++
			}
			if j+1 < len(tokens) {
				i = j + 2
				continue
			}
		}
		if (tokens[i].text == "__declspec" || tokens[i].text == "__attribute__" || tokens[i].text == "alignas") &&
			i+1 < len(tokens) && tokens[i+1].text == "(" {
			depth := 0
			j := i + 1
			for ; j < len(tokens); j++ {
				if tokens[j].text == "(" {
					depth++
				} else if tokens[j].text == ")" {
					depth--
					if depth == 0 {
						j++
						break
					}
				}
			}
			i = j
			continue
		}
		out = append(out, tokens[i])
		i++
	}
	return out
}

func cppClassDefinition(tokens []cppToken) bool {
	if len(tokens) == 0 {
		return false
	}
	switch tokens[0].text {
	case "class", "struct", "union":
	default:
		return false
	}
	ids := 0
	for i := 1; i < len(tokens); i++ {
		switch {
		case tokens[i].text == "(":
			return ids < 2
		case tokens[i].text == ":":
			return true
		case tokens[i].text == "final":
		case isCppIdent(tokens[i].text):
			ids++
		}
	}
	return true
}

func isCppAccessLabel(tokens []cppToken) bool {
	if len(tokens) == 0 {
		return false
	}
	for _, tok := range tokens {
		switch tok.text {
		case "public", "private", "protected", "slots", "signals", "Q_SLOTS", "Q_SIGNALS":
		default:
			return false
		}
	}
	return true
}

var cppNonFunctionKeywords = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true, "else": true, "do": true,
	"try": true, "return": true, "sizeof": true, "alignof": true, "decltype": true, "static_assert": true,
	"requires": true, "co_await": true, "co_return": true, "co_yield": true, "throw": true,
	"using": true, "typedef": true, "namespace": true, "class": true, "struct": true, "union": true,
	"enum": true, "concept": true, "export": true, "module": true, "import": true,
}

var cppNonCalleeKeywords = map[string]bool{
	"decltype": true, "alignas": true, "sizeof": true, "alignof": true, "noexcept": true, "throw": true,
	"requires": true, "if": true, "for": true, "while": true, "switch": true, "catch": true, "return": true,
	"typeid": true, "static_assert": true, "co_await": true,
}

func validCppFunctionName(tokens []cppToken, open int) bool {
	if open == 0 {
		return false
	}
	prev := tokens[open-1]
	if prev.literal {
		return false
	}
	if isCppIdent(prev.text) {
		return !cppNonCalleeKeywords[prev.text]
	}
	switch prev.text {
	case ")", "]", "}":
		return false
	case "operator":
		return true
	}
	for j := open - 1; j >= 0; j-- {
		if tokens[j].text == "operator" {
			return true
		}
		if tokens[j].text == ";" || tokens[j].text == "{" || tokens[j].text == "}" {
			break
		}
		if isCppIdent(tokens[j].text) && tokens[j].text != "operator" {
			break
		}
	}
	return false
}

func cppFunctionName(tokens []cppToken, open int) string {
	for j := open - 1; j >= 0; j-- {
		if tokens[j].text == "operator" {
			if j+1 == open {
				if open+1 < len(tokens) && tokens[open+1].text == ")" {
					return "operator()"
				}
				return "operator"
			}
			var b strings.Builder
			b.WriteString("operator")
			for k := j + 1; k < open; k++ {
				b.WriteString(tokens[k].text)
			}
			return b.String()
		}
		if tokens[j].text == ";" || tokens[j].text == "{" || tokens[j].text == "}" {
			break
		}
	}
	end := open - 1
	start := end
	if start < 0 || !isCppIdent(tokens[start].text) {
		return "<inconnue>"
	}
	if start > 0 && tokens[start-1].text == "~" {
		start--
	}
	for start >= 2 && tokens[start-1].text == "::" && isCppIdent(tokens[start-2].text) {
		start -= 2
	}
	var b strings.Builder
	for k := start; k <= end; k++ {
		b.WriteString(tokens[k].text)
	}
	return b.String()
}

func cppFunctionFromHeader(raw []cppToken) (string, bool) {
	tokens := stripCppAttributes(raw)
	tokens = stripCppTemplatePrefix(tokens)
	if len(tokens) == 0 {
		return "", false
	}
	if cppNonFunctionKeywords[tokens[0].text] {
		return "", false
	}
	if tokens[0].text == "extern" && len(tokens) == 2 && tokens[1].literal {
		return "", false
	}
	hasOperator := false
	hasTopLevelAssign := false
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok.text == "(" {
			if !hasTopLevelAssign && validCppFunctionName(tokens, i) {
				return cppFunctionName(tokens, i), true
			}
			depth := 1
			j := i + 1
			for j < len(tokens) && depth > 0 {
				switch tokens[j].text {
				case "(":
					depth++
				case ")":
					depth--
				}
				j++
			}
			i = j - 1
			continue
		}
		if tok.text == "operator" {
			hasOperator = true
		}
		if tok.text == "=" && !hasOperator {
			hasTopLevelAssign = true
		}
	}
	return "", false
}

func classifyCppBrace(raw []cppToken) (kind, name string, startLine int) {
	if len(raw) == 0 {
		return "block", "", 0
	}
	startLine = raw[0].line
	tokens := stripCppTemplatePrefix(raw)
	if len(tokens) > 0 {
		if tokens[0].text == "namespace" ||
			(tokens[0].text == "inline" && len(tokens) > 1 && tokens[1].text == "namespace") ||
			(tokens[0].text == "extern" && len(tokens) == 2 && tokens[1].literal) {
			return "namespace", "", startLine
		}
		if tokens[0].text == "enum" {
			return "block", "", startLine
		}
	}
	attrs := stripCppAttributes(tokens)
	if len(attrs) == 0 {
		return "block", "", startLine
	}
	if attrs[0].text == "enum" {
		return "block", "", startLine
	}
	if cppClassDefinition(attrs) {
		return "class", "", startLine
	}
	if name, ok := cppFunctionFromHeader(attrs); ok {
		return "function", name, startLine
	}
	return "block", "", startLine
}

func findCppFunctions(src string) []cppFunctionSpan {
	tokens := tokenizeCpp(src)
	var out []cppFunctionSpan
	var stack []cppScope
	var decl []cppToken
	parentKind := func() string {
		if len(stack) == 0 {
			return "file"
		}
		return stack[len(stack)-1].kind
	}
	for _, tok := range tokens {
		switch tok.text {
		case "{":
			parent := parentKind()
			kind := "block"
			name := ""
			startLine := 0
			if parent == "file" || parent == "namespace" || parent == "class" {
				kind, name, startLine = classifyCppBrace(decl)
			}
			stack = append(stack, cppScope{kind: kind, fnName: name, fnStart: startLine})
			decl = nil
		case "}":
			if len(stack) > 0 {
				scope := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if scope.kind == "function" {
					out = append(out, cppFunctionSpan{name: scope.fnName, startLine: scope.fnStart, endLine: tok.line})
				}
			}
			decl = nil
		case ";":
			decl = nil
		case ":":
			if parentKind() == "class" && isCppAccessLabel(decl) {
				decl = nil
				continue
			}
			decl = append(decl, tok)
		default:
			decl = append(decl, tok)
		}
	}
	return out
}
