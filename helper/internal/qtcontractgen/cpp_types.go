package qtcontractgen

import (
	"bytes"
	"fmt"
	"strings"
)

var cppPrimitive = map[string]string{
	"bool": "bool", "string": "QString", "int": "int", "int64": "qint64",
	"uint16": "quint16", "uint32": "quint32", "uint64": "quint64", "float64": "double",
}

func resolveRef(s *Schema, ref string) (string, error) {
	msg, ok := s.Messages[ref]
	if !ok {
		return "", fmt.Errorf("ref inconnue %q", ref)
	}
	return msg.CppName, nil
}

func cppFieldType(f Field, s *Schema) (string, error) {
	if f.Type == "object" && f.Ref != "" {
		name, err := resolveRef(s, f.Ref)
		if err != nil {
			return "", err
		}
		if f.OmitEmpty {
			return "std::optional<" + name + ">", nil
		}
		return name, nil
	}
	switch f.Type {
	case "array":
		if f.Items == "string" {
			return "QStringList", nil
		}
		ref := strings.TrimPrefix(f.Items, "ref:")
		name, err := resolveRef(s, ref)
		if err != nil {
			return "", err
		}
		return "QVector<" + name + ">", nil
	case "map":
		return "QMap<QString, QString>", nil
	}
	t, ok := cppPrimitive[f.Type]
	if !ok {
		return "", fmt.Errorf("type C++ inconnu %q", f.Type)
	}
	return t, nil
}

func cppDefault(f Field) string {
	switch f.Type {
	case "bool":
		return " = false"
	case "string", "array", "map", "object":
		return ""
	default:
		if f.Type == "float64" {
			return " = 0.0"
		}
		return " = 0"
	}
}

func writeCppPreamble(b *bytes.Buffer, s *Schema) {
	b.WriteString("// Code genere par helper/cmd/qt-contract-gen depuis docs/contracts/qt-bridge.json.\n")
	b.WriteString("// Ne pas editer manuellement : lancer scripts\\relai.bat contracts.\n")
	b.WriteString("// clang-format off\n")
	b.WriteString("#pragma once\n\n")
	b.WriteString("#include <QJsonArray>\n#include <QJsonObject>\n#include <QJsonValue>\n")
	b.WriteString("#include <QMap>\n#include <QString>\n#include <QStringList>\n#include <QVector>\n")
	b.WriteString("#include <cstdint>\n#include <optional>\n\n")
	b.WriteString("namespace qt_contract {\n\n")
	for _, key := range s.AllKeyNames() {
		fmt.Fprintf(b, "inline constexpr char %s[] = %q;\n", KeyConstName(key), key)
	}
	b.WriteString("\n")
	for _, cmd := range s.Commands {
		fmt.Fprintf(b, "inline constexpr char kCmd%s[] = %q;\n", CmdConstName(cmd.Name), cmd.Name)
	}
	b.WriteString("\n")
}

func writeCppTypes(b *bytes.Buffer, s *Schema) error {
	order, err := s.TopologicalMessages()
	if err != nil {
		return err
	}
	for _, key := range order {
		msg := s.Messages[key]
		fmt.Fprintf(b, "struct %s {\n", msg.CppName)
		for _, f := range msg.Fields {
			t, err := cppFieldType(f, s)
			if err != nil {
				return fmt.Errorf("%s.%s: %w", key, f.JSON, err)
			}
			name := cppFieldName(f.JSON)
			init := cppDefault(f)
			fmt.Fprintf(b, "    %s %s%s;\n", t, name, init)
		}
		b.WriteString("};\n\n")
	}
	return nil
}

func cppFieldName(jsonName string) string {
	return jsonName
}
