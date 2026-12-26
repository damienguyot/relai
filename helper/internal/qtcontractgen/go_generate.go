package qtcontractgen

import (
	"bytes"
	"fmt"
	"go/format"
	"sort"
	"strings"
)

var goPrimitive = map[string]string{
	"bool": "bool", "string": "string", "int": "int", "int64": "int64",
	"uint16": "uint16", "uint32": "uint32", "uint64": "uint64", "float64": "float64",
}

func goFieldType(f Field) (string, error) {
	base := f.GoType
	if base == "" {
		switch f.Type {
		case "array":
			switch f.Items {
			case "string":
				base = "[]string"
			default:
				return "", fmt.Errorf("array Go sans goType pour items %q", f.Items)
			}
		case "map":
			base = "map[string]string"
		default:
			t, ok := goPrimitive[f.Type]
			if !ok {
				return "", fmt.Errorf("type Go inconnu %q", f.Type)
			}
			base = t
		}
	}
	if f.GoPointer {
		if strings.HasPrefix(base, "*") {
			return base, nil
		}
		base = "*" + base
	}
	return base, nil
}

func goImports(s *Schema) []string {
	seen := map[string]bool{}
	for _, msg := range s.Messages {
		if !msg.GenerateGo {
			continue
		}
		for _, f := range msg.Fields {
			switch {
			case strings.Contains(f.GoType, "native."):
				seen["relai/helper/internal/native"] = true
			case strings.Contains(f.GoType, "config."):
				seen["relai/helper/internal/config"] = true
			case strings.Contains(f.GoType, "media."):
				seen["relai/helper/internal/media"] = true
			case strings.Contains(f.GoType, "desktop."):
				seen["relai/helper/internal/desktop"] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for path := range seen {
		out = append(out, path)
	}
	sort.Strings(out)
	return out
}

func generateGo(s *Schema) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code genere par helper/cmd/qt-contract-gen depuis docs/contracts/qt-bridge.json.\n")
	b.WriteString("// Ne pas editer manuellement : lancer scripts\\relai.bat contracts.\n\n")
	b.WriteString("package main\n\n")
	imports := goImports(s)
	if len(imports) > 0 {
		b.WriteString("import (\n")
		for _, imp := range imports {
			fmt.Fprintf(&b, "\t%q\n", imp)
		}
		b.WriteString(")\n\n")
	}
	b.WriteString("const (\n")
	for _, key := range s.AllKeyNames() {
		fmt.Fprintf(&b, "\t%s = %q\n", GoKeyConstName(key), key)
	}
	for _, cmd := range s.Commands {
		fmt.Fprintf(&b, "\t%s = %q\n", GoCmdConstName(cmd.Name), cmd.Name)
	}
	b.WriteString(")\n\n")
	for _, key := range sortedKeys(s.Messages) {
		msg := s.Messages[key]
		if !msg.GenerateGo {
			continue
		}
		if err := writeGoStruct(&b, key, msg); err != nil {
			return nil, err
		}
	}
	formatted, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("gofmt contrat Go: %w\n%s", err, b.String())
	}
	return formatted, nil
}

func writeGoStruct(b *bytes.Buffer, key string, msg Message) error {
	fmt.Fprintf(b, "type %s struct {\n", msg.GoName)
	for _, f := range msg.Fields {
		if f.Go == "" {
			return fmt.Errorf("%s.%s: champ go manquant", key, f.JSON)
		}
		t, err := goFieldType(f)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", key, f.JSON, err)
		}
		tag := "json:\"" + f.JSON
		if f.OmitEmpty {
			tag += ",omitempty"
		}
		tag += "\""
		fmt.Fprintf(b, "\t%s %s `%s`\n", f.Go, t, tag)
	}
	b.WriteString("}\n\n")
	return nil
}
