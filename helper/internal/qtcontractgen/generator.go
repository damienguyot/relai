package qtcontractgen

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

type File struct {
	RelPath string
	Content []byte
}

const (
	goRelPath         = "helper/cmd/ts3plugin/qt_contract_generated.go"
	cppRelPath        = "qt/qt_contract_generated.h"
	streamOptionsPath = "qt/stream_options_generated.h"
)

func Generate(root string) ([]File, error) {
	s, err := LoadSchema(root)
	if err != nil {
		return nil, err
	}
	goSrc, err := generateGo(s)
	if err != nil {
		return nil, err
	}
	cppHeader, err := generateCpp(s)
	if err != nil {
		return nil, err
	}
	streamHeader, err := generateStreamOptions(s)
	if err != nil {
		return nil, err
	}
	return []File{
		{RelPath: goRelPath, Content: goSrc},
		{RelPath: cppRelPath, Content: cppHeader},
		{RelPath: streamOptionsPath, Content: streamHeader},
	}, nil
}

func generateCpp(s *Schema) ([]byte, error) {
	var b bytes.Buffer
	writeCppPreamble(&b, s)
	if err := writeCppTypes(&b, s); err != nil {
		return nil, err
	}
	if err := writeCppParsers(&b, s); err != nil {
		return nil, err
	}
	if err := writeCppWriters(&b, s); err != nil {
		return nil, err
	}
	b.WriteString("} // namespace qt_contract\n")
	b.WriteString("// clang-format on\n")
	return b.Bytes(), nil
}

func Check(root string) ([]string, error) {
	files, err := Generate(root)
	if err != nil {
		return nil, err
	}
	var stale []string
	for _, f := range files {
		path := filepath.Join(root, filepath.FromSlash(f.RelPath))
		existing, err := os.ReadFile(path) //nolint:gosec // lecture d un fichier genere sous la racine du depot
		if err != nil || !bytes.Equal(existing, f.Content) {
			stale = append(stale, f.RelPath)
		}
	}
	return stale, nil
}

func Write(root string) error {
	files, err := Generate(root)
	if err != nil {
		return err
	}
	for _, f := range files {
		path := filepath.Join(root, filepath.FromSlash(f.RelPath))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return fmt.Errorf("mkdir %s: %w", path, err)
		}
		if err := os.WriteFile(path, f.Content, 0o600); err != nil {
			return fmt.Errorf("ecrire %s: %w", path, err)
		}
	}
	return nil
}
