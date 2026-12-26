package qtcontractgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validSchema() *Schema {
	return &Schema{
		Version: 1,
		Messages: map[string]Message{
			"state": {
				CppName:    "State",
				GoName:     "State",
				GenerateGo: true,
				Fields: []Field{
					{JSON: "name", Type: "string"},
					{JSON: "items", Type: "array", Items: "string"},
					{JSON: "child", Type: "object", Ref: "state"},
				},
			},
		},
		Commands: []Command{{Name: "ping"}},
	}
}

func TestSchemaValidateSuccessAndErrors(t *testing.T) {
	if err := validSchema().Validate(); err != nil {
		t.Fatalf("schema valide refuse: %v", err)
	}
	cases := []struct {
		name string
		edit func(*Schema)
		want string
	}{
		{"version", func(s *Schema) { s.Version = 2 }, "version"},
		{"messages vides", func(s *Schema) { s.Messages = nil }, "messages"},
		{"commandes vides", func(s *Schema) { s.Commands = nil }, "messages"},
		{"cppName manquant", func(s *Schema) {
			s.Messages["state"] = Message{GenerateGo: false}
		}, "cppName"},
		{"cppName duplique", func(s *Schema) {
			s.Messages["other"] = Message{CppName: "State"}
		}, "duplique"},
		{"goName manquant", func(s *Schema) {
			s.Messages["state"] = Message{CppName: "State", GenerateGo: true}
		}, "goName"},
		{"goName duplique", func(s *Schema) {
			s.Messages["other"] = Message{CppName: "Other", GoName: "State", GenerateGo: true}
		}, "duplique"},
		{"champ vide", func(s *Schema) {
			s.Messages["state"] = Message{CppName: "State", Fields: []Field{{Type: "string"}}}
		}, "champ JSON"},
		{"type vide", func(s *Schema) {
			s.Messages["state"] = Message{CppName: "State", Fields: []Field{{JSON: "a"}}}
		}, "champ JSON"},
		{"const collision", func(s *Schema) {
			s.Messages["state"] = Message{CppName: "State", Fields: []Field{{JSON: "foo", Type: "string"}, {JSON: "Foo", Type: "string"}}}
		}, "collision"},
		{"ref inconnue", func(s *Schema) {
			s.Messages["state"] = Message{CppName: "State", Fields: []Field{{JSON: "c", Type: "object", Ref: "absent"}}}
		}, "inconnue"},
		{"items manquant", func(s *Schema) {
			s.Messages["state"] = Message{CppName: "State", Fields: []Field{{JSON: "a", Type: "array"}}}
		}, "items manquant"},
		{"items ref inconnue", func(s *Schema) {
			s.Messages["state"] = Message{CppName: "State", Fields: []Field{{JSON: "a", Type: "array", Items: "ref:absent"}}}
		}, "inconnue"},
		{"type inconnu", func(s *Schema) {
			s.Messages["state"] = Message{CppName: "State", Fields: []Field{{JSON: "a", Type: "date"}}}
		}, "inconnu"},
		{"commande vide", func(s *Schema) { s.Commands = []Command{{Name: ""}} }, "commande"},
		{"commande dupliquee", func(s *Schema) { s.Commands = []Command{{Name: "a"}, {Name: "a"}} }, "commande"},
		{"payload inconnu", func(s *Schema) { s.Commands = []Command{{Name: "a", Payload: "absent"}} }, "payload"},
	}
	for _, tc := range cases {
		s := validSchema()
		tc.edit(s)
		err := s.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: err=%v, attendu contient %q", tc.name, err, tc.want)
		}
	}
}

func TestLoadSchemaSuccessAndReadErrors(t *testing.T) {
	if _, err := LoadSchema(t.TempDir()); err == nil {
		t.Fatal("LoadSchema sans fichier doit echouer")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "contracts")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "qt-bridge.json")
	if err := os.WriteFile(path, []byte("{invalide"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSchema(root); err == nil {
		t.Fatal("JSON invalide doit echouer")
	}
	valid := `{"version":1,"messages":{"m":{"cppName":"M","fields":[]}},"commands":[{"name":"c"}]}`
	if err := os.WriteFile(path, []byte(valid), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := LoadSchema(root); err != nil || s.Version != 1 || len(s.Commands) != 1 {
		t.Fatalf("LoadSchema valide = %+v err=%v", s, err)
	}
}
