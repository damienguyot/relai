// Package qtcontractgen genere les contrats Go et Qt a partir de
// docs/contracts/qt-bridge.json et de internal/streamspec.
package qtcontractgen

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type Schema struct {
	Version       int                 `json:"version"`
	Description   string              `json:"description"`
	Commands      []Command           `json:"commands"`
	StreamOptions StreamOptionsSchema `json:"streamOptions"`
	Messages      map[string]Message  `json:"messages"`
}

type Command struct {
	Name    string `json:"name"`
	Payload string `json:"payload"`
}

type StreamOptionsSchema struct {
	ResolutionLabels    map[string]string `json:"resolutionLabels"`
	CodecLabels         map[string]string `json:"codecLabels"`
	AccessibilityLabels map[string]string `json:"accessibilityLabels"`
}

type Message struct {
	GoName     string  `json:"goName"`
	GenerateGo bool    `json:"generateGo"`
	CppName    string  `json:"cppName"`
	Fields     []Field `json:"fields"`
}

type Field struct {
	JSON      string `json:"json"`
	Go        string `json:"go"`
	Type      string `json:"type"`
	Items     string `json:"items"`
	Ref       string `json:"ref"`
	GoType    string `json:"goType"`
	GoPointer bool   `json:"goPointer"`
	OmitEmpty bool   `json:"omitempty"`
}

func LoadSchema(root string) (*Schema, error) {
	path := filepath.Join(root, "docs", "contracts", "qt-bridge.json")
	data, err := os.ReadFile(path) //nolint:gosec // schema lu sous docs/contracts a la racine du depot
	if err != nil {
		return nil, fmt.Errorf("lire %s: %w", path, err)
	}
	var s Schema
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parser %s: %w", path, err)
	}
	if err := s.Validate(); err != nil {
		return nil, fmt.Errorf("schema %s: %w", path, err)
	}
	return &s, nil
}

func (s *Schema) Validate() error {
	if s.Version != 1 {
		return fmt.Errorf("version %d non supportee", s.Version)
	}
	if len(s.Messages) == 0 || len(s.Commands) == 0 {
		return errors.New("messages et commandes requis")
	}
	cppNames := map[string]bool{}
	goNames := map[string]bool{}
	keyNames := map[string]string{}
	keyConsts := map[string]string{}
	for _, msgKey := range sortedKeys(s.Messages) {
		msg := s.Messages[msgKey]
		if msg.CppName == "" {
			return fmt.Errorf("message %s sans cppName", msgKey)
		}
		if cppNames[msg.CppName] {
			return fmt.Errorf("cppName duplique %s", msg.CppName)
		}
		cppNames[msg.CppName] = true
		if msg.GenerateGo {
			if msg.GoName == "" {
				return fmt.Errorf("message %s sans goName", msgKey)
			}
			if goNames[msg.GoName] {
				return fmt.Errorf("goName duplique %s", msg.GoName)
			}
			goNames[msg.GoName] = true
		}
		for _, f := range msg.Fields {
			if err := validateField(msgKey, f, s.Messages, keyNames, keyConsts); err != nil {
				return err
			}
		}
	}
	if err := s.validateCommands(); err != nil {
		return err
	}
	return s.validateStreamLabels()
}

func validateField(msgKey string, f Field, messages map[string]Message, keyNames, keyConsts map[string]string) error {
	if f.JSON == "" || f.Type == "" {
		return fmt.Errorf("%s: champ JSON ou type vide", msgKey)
	}
	keyNames[f.JSON] = msgKey
	constName := KeyConstName(f.JSON)
	if other, ok := keyConsts[f.JSON]; ok && other != constName {
		return fmt.Errorf("constante %s en collision avec %s", constName, other)
	}
	if other, ok := keyConsts[constName]; ok && other != f.JSON {
		return fmt.Errorf("constante %s en collision entre %q et %q", constName, other, f.JSON)
	}
	keyConsts[f.JSON] = constName
	keyConsts[constName] = f.JSON
	if (f.Type == "object" || f.Type == "array") && f.Ref != "" {
		if _, ok := messages[f.Ref]; !ok {
			return fmt.Errorf("%s.%s: ref %q inconnue", msgKey, f.JSON, f.Ref)
		}
	}
	if f.Type == "array" && f.Items == "" {
		return fmt.Errorf("%s.%s: items manquant", msgKey, f.JSON)
	}
	if f.Type == "array" && strings.HasPrefix(f.Items, "ref:") {
		ref := strings.TrimPrefix(f.Items, "ref:")
		if _, ok := messages[ref]; !ok {
			return fmt.Errorf("%s.%s: items %q inconnue", msgKey, f.JSON, ref)
		}
	}
	switch f.Type {
	case "bool", "string", "int", "int64", "uint16", "uint32", "uint64", "float64", "array", "map", "object":
	default:
		return fmt.Errorf("%s.%s: type %q inconnu", msgKey, f.JSON, f.Type)
	}
	return nil
}

func (s *Schema) validateCommands() error {
	seen := map[string]bool{}
	for _, c := range s.Commands {
		if c.Name == "" || seen[c.Name] {
			return fmt.Errorf("commande vide ou dupliquee %q", c.Name)
		}
		seen[c.Name] = true
		if c.Payload != "" {
			if _, ok := s.Messages[c.Payload]; !ok {
				return fmt.Errorf("commande %s: payload %q inconnu", c.Name, c.Payload)
			}
		}
	}
	return nil
}

func (s *Schema) validateStreamLabels() error {
	// Validation detaillee dans stream_options.go apres lecture de streamspec.
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func KeyConstName(jsonName string) string {
	return "k" + upperFirst(jsonName)
}

func GoKeyConstName(jsonName string) string {
	return "qtKey" + upperFirst(jsonName)
}

func CmdConstName(cmd string) string {
	parts := strings.Split(cmd, "_")
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(upperFirst(p))
	}
	return b.String()
}

func GoCmdConstName(cmd string) string {
	return "qtCmd" + CmdConstName(cmd)
}

func (s *Schema) AllKeyNames() []string {
	seen := map[string]bool{}
	for _, msg := range s.Messages {
		for _, f := range msg.Fields {
			seen[f.JSON] = true
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TopologicalMessages retourne les messages tries de facon deterministe, les
// types references avant leurs utilisateurs.
func (s *Schema) TopologicalMessages() ([]string, error) {
	keys := sortedKeys(s.Messages)
	visited := map[string]int{}
	var out []string
	var visit func(string) error
	visit = func(key string) error {
		switch visited[key] {
		case 1:
			return fmt.Errorf("cycle de references autour de %s", key)
		case 2:
			return nil
		}
		visited[key] = 1
		msg := s.Messages[key]
		for _, f := range msg.Fields {
			deps := []string{}
			if f.Ref != "" {
				deps = append(deps, f.Ref)
			}
			if strings.HasPrefix(f.Items, "ref:") {
				deps = append(deps, strings.TrimPrefix(f.Items, "ref:"))
			} else if f.Items != "" && f.Type == "array" {
				if _, ok := s.Messages[f.Items]; ok {
					deps = append(deps, f.Items)
				}
			}
			for _, d := range deps {
				if err := visit(d); err != nil {
					return err
				}
			}
		}
		visited[key] = 2
		out = append(out, key)
		return nil
	}
	for _, key := range keys {
		if err := visit(key); err != nil {
			return nil, err
		}
	}
	return out, nil
}
