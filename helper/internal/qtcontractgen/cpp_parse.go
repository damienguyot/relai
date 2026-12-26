package qtcontractgen

import (
	"bytes"
	"fmt"
	"strings"
)

func parseFuncName(s *Schema, key string) string {
	return "parse" + s.Messages[key].CppName
}

func writeCppParsers(b *bytes.Buffer, s *Schema) error {
	order, err := s.TopologicalMessages()
	if err != nil {
		return err
	}
	for _, key := range order {
		msg := s.Messages[key]
		fmt.Fprintf(b, "inline %s %s(const QJsonObject& o) {\n", msg.CppName, parseFuncName(s, key))
		fmt.Fprintf(b, "    %s out;\n", msg.CppName)
		for _, f := range msg.Fields {
			lines, err := cppParseLines(s, f)
			if err != nil {
				return fmt.Errorf("%s.%s: %w", key, f.JSON, err)
			}
			for _, line := range lines {
				b.WriteString(line)
				b.WriteByte('\n')
			}
		}
		b.WriteString("    return out;\n}\n\n")
	}
	return nil
}

func cppParseLines(s *Schema, f Field) ([]string, error) {
	key := "QLatin1String(" + KeyConstName(f.JSON) + ")"
	field := "out." + cppFieldName(f.JSON)
	if f.Type == "object" && f.Ref != "" {
		if _, err := resolveRef(s, f.Ref); err != nil {
			return nil, err
		}
		call := parseFuncName(s, f.Ref) + "(o.value(" + key + ").toObject())"
		if f.OmitEmpty {
			return []string{
				"    if (o.value(" + key + ").isObject())",
				"        " + field + " = " + call + ";",
			}, nil
		}
		return []string{"    " + field + " = " + call + ";"}, nil
	}
	if f.Type == "array" {
		return cppParseArray(s, f, key, field)
	}
	if f.Type == "map" {
		obj := strings.ReplaceAll(field, ".", "_") + "Obj"
		return []string{
			"    const QJsonObject " + obj + " = o.value(" + key + ").toObject();",
			"    for (auto it = " + obj + ".begin(); it != " + obj + ".end(); ++it)",
			"        " + field + ".insert(it.key(), it.value().toString());",
		}, nil
	}
	expr, err := cppParsePrimitive(f, "o.value("+key+")")
	if err != nil {
		return nil, err
	}
	return []string{"    " + field + " = " + expr + ";"}, nil
}

func cppParseArray(s *Schema, f Field, key, field string) ([]string, error) {
	varName := strings.ReplaceAll(strings.TrimPrefix(field, "out."), ".", "_") + "Array"
	lines := []string{"    const QJsonArray " + varName + " = o.value(" + key + ").toArray();"}
	if f.Items == "string" {
		lines = append(lines, "    for (const QJsonValue& v : "+varName+")")
		lines = append(lines, "        "+field+".append(v.toString());")
		return lines, nil
	}
	ref := strings.TrimPrefix(f.Items, "ref:")
	if _, err := resolveRef(s, ref); err != nil {
		return nil, err
	}
	lines = append(lines, "    for (const QJsonValue& v : "+varName+")")
	lines = append(lines, "        "+field+".append("+parseFuncName(s, ref)+"(v.toObject()));")
	return lines, nil
}

func cppParsePrimitive(f Field, value string) (string, error) {
	switch f.Type {
	case "bool":
		return value + ".toBool()", nil
	case "string":
		return value + ".toString()", nil
	case "int":
		return value + ".toInt()", nil
	case "uint16":
		return "static_cast<quint16>(" + value + ".toInt())", nil
	case "uint32":
		return "static_cast<quint32>(" + value + ".toDouble())", nil
	case "uint64":
		return "static_cast<quint64>(" + value + ".toDouble())", nil
	case "int64":
		return "static_cast<qint64>(" + value + ".toDouble())", nil
	case "float64":
		return value + ".toDouble()", nil
	default:
		return "", fmt.Errorf("type primitif C++ inconnu %q", f.Type)
	}
}

func writerKeys(s *Schema) map[string]bool {
	out := map[string]bool{}
	payloads := map[string]bool{}
	for _, c := range s.Commands {
		if c.Payload != "" {
			payloads[c.Payload] = true
		}
	}
	var add func(string)
	add = func(key string) {
		if out[key] {
			return
		}
		out[key] = true
		msg := s.Messages[key]
		for _, f := range msg.Fields {
			if f.Ref != "" {
				add(f.Ref)
			}
			if strings.HasPrefix(f.Items, "ref:") {
				add(strings.TrimPrefix(f.Items, "ref:"))
			} else if f.Items != "" {
				if _, ok := s.Messages[f.Items]; ok {
					add(f.Items)
				}
			}
		}
	}
	for p := range payloads {
		add(p)
	}
	return out
}

func writeCppWriters(b *bytes.Buffer, s *Schema) error {
	order, err := s.TopologicalMessages()
	if err != nil {
		return err
	}
	writers := writerKeys(s)
	for _, key := range order {
		if !writers[key] {
			continue
		}
		msg := s.Messages[key]
		fmt.Fprintf(b, "inline QJsonObject toJson(const %s& p) {\n", msg.CppName)
		b.WriteString("    QJsonObject obj;\n")
		for _, f := range msg.Fields {
			lines, err := cppWriteLines(s, f)
			if err != nil {
				return fmt.Errorf("%s.%s: %w", key, f.JSON, err)
			}
			for _, line := range lines {
				b.WriteString(line)
				b.WriteByte('\n')
			}
		}
		b.WriteString("    return obj;\n}\n\n")
	}
	return nil
}

func cppWriteLines(s *Schema, f Field) ([]string, error) {
	key := "QLatin1String(" + KeyConstName(f.JSON) + ")"
	field := "p." + cppFieldName(f.JSON)
	if f.Type == "object" && f.Ref != "" {
		return []string{"    obj.insert(" + key + ", toJson(" + field + "));"}, nil
	}
	if f.Type == "array" {
		return cppWriteArray(s, f, key, field)
	}
	if f.Type == "map" {
		return []string{
			"    for (auto it = " + field + ".begin(); it != " + field + ".end(); ++it)",
			"        obj.insert(it.key(), it.value());",
		}, nil
	}
	value := field
	switch f.Type {
	case "uint16", "uint32", "uint64", "int64":
		value = "static_cast<double>(" + field + ")"
	}
	return []string{"    obj.insert(" + key + ", " + value + ");"}, nil
}

func cppWriteArray(s *Schema, f Field, key, field string) ([]string, error) {
	arr := "arr" + upperFirst(strings.TrimPrefix(field, "p."))
	lines := []string{"    QJsonArray " + arr + ";"}
	if f.Items == "string" {
		lines = append(lines, "    for (const QString& item : "+field+")")
		lines = append(lines, "        "+arr+".append(item);")
	} else {
		ref := strings.TrimPrefix(f.Items, "ref:")
		if _, err := resolveRef(s, ref); err != nil {
			return nil, err
		}
		lines = append(lines, "    for (const auto& item : "+field+")")
		lines = append(lines, "        "+arr+".append(toJson(item));")
	}
	lines = append(lines, "    obj.insert("+key+", "+arr+");")
	return lines, nil
}
