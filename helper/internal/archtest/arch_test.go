// Garde-fous d'architecture executes par go test. Les regles refletent
// docs/ARCHITECTURE.md et ne doivent etre assouplies qu'avec une decision
// documentee (ADR / pool de taches).
package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func helperRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller")
	}
	// helper/internal/archtest/arch_test.go -> helper
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func repoRoot(t *testing.T) string {
	t.Helper()
	return filepath.Clean(filepath.Join(helperRoot(t), ".."))
}

func internalImportsOf(t *testing.T, path string) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	var out []string
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		if strings.HasPrefix(p, "relai/helper/") {
			out = append(out, strings.TrimPrefix(p, "relai/helper/"))
		}
	}
	return out
}

func importAlias(imp *ast.ImportSpec) string {
	path, err := strconv.Unquote(imp.Path.Value)
	if err != nil {
		return ""
	}
	if imp.Name != nil {
		return imp.Name.Name
	}
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[i+1:]
	}
	return path
}

func walkGoFiles(root string, includeTests bool, fn func(rel, path string)) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "vendor", "bin", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if !includeTests && strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		fn(filepath.ToSlash(rel), path)
		return nil
	})
}

func TestCppFileLineLimit(t *testing.T) {
	root := repoRoot(t)
	err := walkCppSourceFiles(root, func(rel, path string) {
		data, err := os.ReadFile(path) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatalf("lecture %s: %v", rel, err)
		}
		if n := strings.Count(string(data), "\n") + 1; n > 1000 {
			t.Errorf("%s: %d lignes > 1000", rel, n)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGoFunctionLineLimit(t *testing.T) {
	root := helperRoot(t)
	err := walkGoFiles(root, true, func(rel, path string) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			start := fset.Position(fn.Pos()).Line
			end := fset.Position(fn.End()).Line
			if n := end - start + 1; n > 200 {
				t.Errorf("%s:%d: fonction %s fait %d lignes (> 200)", rel, start, fn.Name.Name, n)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Seul cmd/ts3plugin/sessions.go peut appeler config.Load/config.Save, y
// compris via un import aliase ou un dot-import.
func TestConfigPersistenceHasSingleOwner(t *testing.T) {
	root := helperRoot(t)
	const owner = "cmd/ts3plugin/sessions.go"
	err := walkGoFiles(root, false, func(rel, path string) {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		aliases := map[string]bool{}
		dot := false
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil || p != "relai/helper/internal/config" {
				continue
			}
			alias := importAlias(imp)
			if alias == "." {
				dot = true
			} else {
				aliases[alias] = true
			}
		}
		if len(aliases) == 0 && !dot {
			return
		}
		checkName := func(name string) {
			if (name == "Load" || name == "Save") && rel != owner {
				t.Errorf("%s: config.%s interdit hors proprietaire %s", rel, name, owner)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && aliases[id.Name] {
					checkName(sel.Sel.Name)
				}
			} else if dot {
				if id, ok := call.Fun.(*ast.Ident); ok {
					checkName(id.Name)
				}
			}
			return true
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Tout type, fonction, constante ou variable exporte de internal/protocol doit
// etre reference dans du code de production hors du paquet (resolution des
// imports/alias, pas de recherche de sous-chaine).
func TestProtocolHasNoDeadExportedTypes(t *testing.T) {
	root := helperRoot(t)
	protoDir := filepath.Join(root, "internal", "protocol")
	declared := map[string]bool{}
	err := walkGoFiles(protoDir, false, func(rel, path string) {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok && d.Tok != token.TYPE {
						if vs, ok := spec.(*ast.ValueSpec); ok {
							for _, n := range vs.Names {
								if n.IsExported() {
									declared[n.Name] = true
								}
							}
						}
						continue
					}
					if ok && ts.Name.IsExported() {
						declared[ts.Name.Name] = true
					}
				}
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.IsExported() {
					declared[d.Name.Name] = true
				}
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	err = walkGoFiles(root, false, func(rel, path string) {
		if strings.HasPrefix(rel, "internal/protocol/") {
			return
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		aliases := map[string]bool{}
		dot := false
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil || p != "relai/helper/internal/protocol" {
				continue
			}
			alias := importAlias(imp)
			if alias == "." {
				dot = true
			} else {
				aliases[alias] = true
			}
		}
		if len(aliases) == 0 && !dot {
			return
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && aliases[id.Name] && declared[x.Sel.Name] {
					used[x.Sel.Name] = true
				}
			case *ast.Ident:
				if dot && declared[x.Name] {
					used[x.Name] = true
				}
			}
			return true
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	for name := range declared {
		if !used[name] {
			t.Errorf("symbole exporte inutilise dans internal/protocol : %s", name)
		}
	}
}

// Un seul module (internal/appdirs) connait les noms des dossiers de donnees
// utilisateur, herites compris, et resout os.UserConfigDir.
func TestUserDataPathsHaveSingleOwner(t *testing.T) {
	root := helperRoot(t)
	legacyNames := map[string]bool{
		"ts3-screenshare": true,
		"TS6Share":        true,
		"ts6share":        true,
	}
	err := walkGoFiles(root, false, func(rel, path string) {
		if strings.HasPrefix(rel, "internal/appdirs/") {
			return
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		osAliases := map[string]bool{}
		osDot := false
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil || p != "os" {
				continue
			}
			alias := importAlias(imp)
			if alias == "." {
				osDot = true
			} else {
				osAliases[alias] = true
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					return true
				}
				if v, err := strconv.Unquote(x.Value); err == nil && legacyNames[v] {
					t.Errorf("%s: nom de dossier herite en dur %q (proprietaire: internal/appdirs)", rel, v)
				}
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && osAliases[id.Name] && x.Sel.Name == "UserConfigDir" {
					t.Errorf("%s: os.UserConfigDir interdit hors internal/appdirs", rel)
				}
			case *ast.CallExpr:
				if osDot {
					if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "UserConfigDir" {
						t.Errorf("%s: UserConfigDir interdit hors internal/appdirs", rel)
					}
				}
			}
			return true
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Le point d'entree scripts\relai.bat (scripts\lib\relai.ps1) doit centraliser
// le chemin de donnees, le pose de dev_dir et les noms de marqueurs de markers.go.
func TestDevScriptsSharePathsAndMarkers(t *testing.T) {
	goSrc, err := os.ReadFile(filepath.Join(helperRoot(t), "cmd", "ts3plugin", "markers.go"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, m := range regexp.MustCompile(`(markerDev(?:Dir|QtReload|Update))\s*=\s*"([^"]+)"`).FindAllStringSubmatch(string(goSrc), -1) {
		want[m[1]] = m[2]
	}
	if len(want) != 3 {
		t.Fatalf("constantes markerDev* introuvables: %v", want)
	}
	ps, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "lib", "relai.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(ps)
	appdirsSrc, err := os.ReadFile(filepath.Join(helperRoot(t), "internal", "appdirs", "appdirs.go"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`DataDirName\s*=\s*"([^"]+)"`).FindStringSubmatch(string(appdirsSrc))
	if m == nil {
		t.Fatal("DataDirName introuvable dans appdirs.go")
	}
	dataDirName := m[1]
	if !strings.Contains(src, "Join-Path $env:APPDATA '"+dataDirName+"'") ||
		!strings.Contains(src, `'dist\`+dataDirName+`'`) {
		t.Errorf("relai.ps1 doit centraliser $env:APPDATA\\%s et dist\\%s", dataDirName, dataDirName)
	}
	for key, value := range want {
		if !strings.Contains(src, "'"+value+"'") {
			t.Errorf("relai.ps1 ne pose pas le marqueur %s (%q)", key, value)
		}
	}
	for _, old := range []string{"dev-env.bat", "dev-marker.bat", "dev-qt.bat", "dev-reload.bat"} {
		if _, err := os.Stat(filepath.Join(repoRoot(t), "scripts", old)); err == nil {
			t.Errorf("scripts/%s doit etre remplace par scripts/relai.bat", old)
		}
	}
}

// Les marqueurs Qt lus par le C++ (qt_probe, qt_shot_dialogs) doivent porter
// le meme nom que les constantes Go de cmd/ts3plugin/markers.go.
func TestQtMarkerNamesMatchGo(t *testing.T) {
	goSrc, err := os.ReadFile(filepath.Join(helperRoot(t), "cmd", "ts3plugin", "markers.go"))
	if err != nil {
		t.Fatal(err)
	}
	qtSrc := readQtProductionSources(t)
	re := regexp.MustCompile(`markerQt(Probe|ShotDialogs)\s*=\s*"([^"]+)"`)
	matches := re.FindAllStringSubmatch(string(goSrc), -1)
	if len(matches) != 2 {
		t.Fatalf("constantes markerQt* introuvables dans markers.go: %v", matches)
	}
	for _, m := range matches {
		name := m[2]
		if !strings.Contains(qtSrc, `"`+name+`"`) {
			t.Errorf("marqueur Qt Go %q introuvable dans qt/", name)
		}
	}
}

// Le pont media -> native est une interface Go typee : aucune commande
// textuelle ni serialisation JSON ne doit reapparaitre dans internal/media.
func TestMediaBridgeIsTyped(t *testing.T) {
	root := helperRoot(t)
	err := walkGoFiles(filepath.Join(root, "internal", "media"), false, func(rel, path string) {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err == nil && p == "encoding/json" {
				t.Errorf("%s: encoding/json interdit dans media (pont type Host)", rel)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Garde-fou cible sur les valeurs du domaine dupliquees : le nom de flux par
// defaut et les debits canoniques ne peuvent vivre que dans
// internal/streamspec/spec.go.
func TestPublishDefaultsHaveSingleOwner(t *testing.T) {
	root := helperRoot(t)
	bannedStrings := map[string]bool{
		"Partage d'ecran": true,
	}
	bannedInts := map[int64]bool{
		2_500_000:  true,
		1_500_000:  true,
		3_000_000:  true,
		500_000:    true,
		20_000_000: true,
	}
	err := walkGoFiles(root, false, func(rel, path string) {
		if rel == "internal/streamspec/spec.go" {
			return
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok {
				return true
			}
			switch lit.Kind {
			case token.STRING:
				if v, err := strconv.Unquote(lit.Value); err == nil && bannedStrings[v] {
					t.Errorf("%s: nom de flux par defaut en dur %q (proprietaire: internal/streamspec/spec.go)", rel, v)
				}
			case token.INT:
				raw := strings.ReplaceAll(lit.Value, "_", "")
				if v, err := strconv.ParseInt(raw, 10, 64); err == nil && bannedInts[v] {
					t.Errorf("%s: debit par defaut en dur %d (proprietaire: internal/streamspec/spec.go)", rel, v)
				}
			}
			return true
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Le chemin trame video encodee -> file bornee -> piste WebRTC et ses compteurs
// doivent rester uniques (video_pump.go) pour eviter une derive entre capture
// ffmpeg et capture native.
func TestCapturePipelineHasSingleOwner(t *testing.T) {
	root := helperRoot(t)
	owners := map[string]bool{
		"video_pump.go":   true,
		"video_sender.go": true,
	}
	banned := []string{
		"newVideoSendQueue(",
		"videoTrack.WriteSample(",
		".encodedFrames.Add(",
		".sentFrames.Add(",
		".sentBytes.Add(",
		".frameTimeUs.Add(",
		".pausedFrames.Add(",
		".droppedFrames.Add(",
	}
	err := walkGoFiles(filepath.Join(root, "internal", "media"), false, func(rel, path string) {
		if owners[rel] {
			return
		}
		data, err := os.ReadFile(path) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := string(data)
		for _, token := range banned {
			if strings.Contains(text, token) {
				t.Errorf("%s: %q interdit hors video_pump.go/video_sender.go", rel, token)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// La lecture des compteurs de publication et le calcul des deltas doivent
// rester uniques (publish_counters.go) pour le journal debug et les stats.
func TestPublishCountersHaveSingleOwner(t *testing.T) {
	root := helperRoot(t)
	owners := map[string]bool{
		"publish_counters.go": true,
		"manager.go":          true,
	}
	banned := []string{
		"attempt.native.stats()",
		"attempt.enc.capturedFrames.Load()",
		".encodedFrames.Load()",
		".sentFrames.Load()",
		".sentBytes.Load()",
		".frameTimeUs.Load()",
		".pausedFrames.Load()",
		".droppedFrames.Load()",
		".audioPackets.Load()",
		"m.framesIn.Load()",
	}
	err := walkGoFiles(filepath.Join(root, "internal", "media"), false, func(rel, path string) {
		if owners[rel] {
			return
		}
		data, err := os.ReadFile(path) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := string(data)
		for _, token := range banned {
			if strings.Contains(text, token) {
				t.Errorf("%s: %q interdit hors publish_counters.go/manager.go", rel, token)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// La correspondance source de capture -> protocole -> type TS6 doit rester
// unique : pas de fonction sourceString/sourceCode locale dans media/native.
func TestPublishSourceMappingHasSingleOwner(t *testing.T) {
	root := helperRoot(t)
	banned := []string{"func sourceString(", "func sourceCode("}
	err := walkGoFiles(root, false, func(rel, path string) {
		if strings.HasPrefix(rel, "internal/archtest/") {
			return
		}
		data, err := os.ReadFile(path) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := string(data)
		for _, token := range banned {
			if strings.Contains(text, token) {
				t.Errorf("%s: %q interdit (proprietaire: protocol.PublishSource / media.publishSource)", rel, token)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Les valeurs effectives FPS/debit du moteur ne doivent pas etre redefinies
// localement : elles passent par streamspec.NormalizeFPS/NormalizeBitrate/
// NormalizeAudioBitrate.
func TestEffectiveMediaDefaultsHaveSingleOwner(t *testing.T) {
	root := helperRoot(t)
	banned := []string{
		"if fps <= 0",
		"if bitrate <= 0",
		"if bitrateKbps <= 0",
		"fps = DefaultFPS",
		"fps = streamspec.DefaultFPS",
		"bitrate = DefaultVideoBitrate",
		"bitrate = streamspec.DefaultEngineBitrateBps",
		"bitrateKbps = DefaultAudioBitrateKbps",
		"bitrateKbps = streamspec.DefaultAudioBitrateKbps",
	}
	err := walkGoFiles(filepath.Join(root, "internal", "media"), false, func(rel, path string) {
		data, err := os.ReadFile(path) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := string(data)
		for _, token := range banned {
			if strings.Contains(text, token) {
				t.Errorf("%s: %q interdit (proprietaire: internal/streamspec)", rel, token)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Le marqueur stdout de --list-apps doit rester identique entre le binaire
// audio C++ et le parseur Go.
func TestAudioAppMarkerContract(t *testing.T) {
	goPath := filepath.Join(helperRoot(t), "internal", "media", "audio_mix.go")
	f, err := parser.ParseFile(token.NewFileSet(), goPath, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	prefix := ""
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range vs.Names {
			if name.Name != "audioAppLinePrefix" || i >= len(vs.Values) {
				continue
			}
			if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if v, err := strconv.Unquote(lit.Value); err == nil {
					prefix = v
				}
			}
		}
		return true
	})
	if prefix == "" {
		t.Fatal("audioAppLinePrefix introuvable dans audio_mix.go")
	}
	cpp, err := os.ReadFile(filepath.Join(repoRoot(t), "plugin", "audio", "relai-audio.cpp"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cpp), `"`+prefix) {
		t.Errorf("marqueur audio Go %q absent de plugin/audio/relai-audio.cpp", prefix)
	}
}

func TestNoForbiddenImports(t *testing.T) {
	root := helperRoot(t)
	allowed := map[string]map[string]bool{
		"internal/protocol":   {},
		"internal/appdirs":    {},
		"internal/streamspec": {},
		"internal/config":     {"internal/streamspec": true},
		"internal/media":      {"internal/protocol": true, "internal/appdirs": true, "internal/streamspec": true},
		"internal/desktop":    {"internal/media": true},
		// internal/config fournit le type Config ; seul sessions.go fait les I/O.
		"internal/native": {"internal/config": true, "internal/media": true, "internal/protocol": true},
	}
	err := walkGoFiles(root, false, func(rel, path string) {
		if strings.HasPrefix(rel, "internal/ui/") {
			t.Errorf("package internal/ui interdit (UI canonique = Qt) : %s", rel)
		}
		pkgDir := filepath.ToSlash(filepath.Dir(rel))
		imports := internalImportsOf(t, path)
		if strings.HasPrefix(pkgDir, "internal/") && !strings.HasPrefix(rel, "internal/archtest/") {
			for _, imp := range imports {
				if strings.HasPrefix(imp, "cmd/") || strings.HasPrefix(imp, "qt") || imp == "internal/ui" {
					t.Errorf("%s: import interdit %q", rel, imp)
				}
			}
			if allowedPkgs, ok := allowed[pkgDir]; ok {
				for _, imp := range imports {
					if !allowedPkgs[imp] {
						t.Errorf("%s: import interne non autorise %q (autorisés: %v)", rel, imp, allowedPkgs)
					}
				}
			}
		}
		data, err := os.ReadFile(path) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err == nil {
			if n := strings.Count(string(data), "\n") + 1; n > 1000 {
				t.Errorf("%s: %d lignes > 1000", rel, n)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}
