package qtcontractgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"relai/helper/internal/streamspec"
)

type cppOption struct {
	label string
	value string
}

func labelsFor(values []string, labels map[string]string, kind string) ([]cppOption, error) {
	out := make([]cppOption, 0, len(values))
	for _, value := range values {
		label, ok := labels[value]
		if !ok || label == "" {
			return nil, fmt.Errorf("libelle %s manquant pour %q", kind, value)
		}
		out = append(out, cppOption{label: label, value: value})
	}
	return out, nil
}

func intLabelsFor(values []int, labels map[string]string, kind string) ([]cppOption, error) {
	strs := make([]string, len(values))
	for i, v := range values {
		strs[i] = strconv.Itoa(v)
	}
	return labelsFor(strs, labels, kind)
}

func cppQuote(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}

func writeTextOptions(b *bytes.Buffer, name string, opts []cppOption) {
	fmt.Fprintf(b, "inline constexpr StreamTextOption %s[] = {\n", name)
	writeOptionEntries(b, opts, true)
	b.WriteString("};\n\n")
}

func writeIntOptions(b *bytes.Buffer, name string, opts []cppOption) {
	fmt.Fprintf(b, "inline constexpr StreamIntOption %s[] = {\n", name)
	writeOptionEntries(b, opts, false)
	b.WriteString("};\n\n")
}

func writeCodecFpsLimits(b *bytes.Buffer, limits []streamspec.CodecFPSLimit) {
	b.WriteString("inline constexpr StreamCodecFpsLimit kStreamCodecFpsLimits[] = {\n    ")
	for i, limit := range limits {
		entry := "{" + cppQuote(limit.Codec) + ", " + strconv.Itoa(limit.MaxFPS) + "},"
		if i > 0 {
			entry = " " + entry
		}
		b.WriteString(entry)
	}
	b.WriteString("\n};\n\n")
}

func writeOptionEntries(b *bytes.Buffer, opts []cppOption, text bool) {
	prefix := "    "
	line := prefix
	for _, opt := range opts {
		var entry string
		if text {
			entry = "{" + cppQuote(opt.label) + ", " + cppQuote(opt.value) + "},"
		} else {
			entry = "{" + cppQuote(opt.label) + ", " + opt.value + "},"
		}
		if len(line) > len(prefix) && len(line)+1+len(entry) > 120 {
			b.WriteString(strings.TrimRight(line, " ") + "\n")
			line = prefix + entry
			continue
		}
		if len(line) > len(prefix) {
			line += " "
		}
		line += entry
	}
	if len(line) > len(prefix) {
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
}

func generateStreamOptions(s *Schema) ([]byte, error) {
	so := s.StreamOptions
	resOpts, err := labelsFor(streamspec.ResolutionValues(), so.ResolutionLabels, "resolution")
	if err != nil {
		return nil, err
	}
	fpsOpts, err := intLabelsFor(streamspec.FPSValues(), mapIntLabels(streamspec.FPSValues()), "fps")
	if err != nil {
		return nil, err
	}
	codecOpts, err := labelsFor(streamspec.CodecValues(), so.CodecLabels, "codec")
	if err != nil {
		return nil, err
	}
	audioOpts, err := intLabelsFor(streamspec.AudioBitrateValues(), mapIntLabels(streamspec.AudioBitrateValues()), "audioBitrate")
	if err != nil {
		return nil, err
	}
	accOpts, err := intLabelsFor(streamspec.AccessibilityValues(), so.AccessibilityLabels, "accessibility")
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("// Code genere par helper/cmd/qt-contract-gen depuis internal/streamspec et docs/contracts/qt-bridge.json.\n")
	b.WriteString("// Ne pas editer manuellement : lancer scripts\\relai.bat contracts.\n")
	b.WriteString("// clang-format off\n")
	b.WriteString("#pragma once\n\n")
	b.WriteString("struct StreamTextOption {\n    const char* label;\n    const char* value;\n};\n\n")
	b.WriteString("struct StreamIntOption {\n    const char* label;\n    int value;\n};\n\n")
	b.WriteString("struct StreamCodecFpsLimit {\n    const char* codec;\n    int maxFps;\n};\n\n")
	writeTextOptions(&b, "kStreamResolutionOptions", resOpts)
	writeIntOptions(&b, "kStreamFpsOptions", fpsOpts)
	writeTextOptions(&b, "kStreamCodecOptions", codecOpts)
	writeCodecFpsLimits(&b, streamspec.CodecFPSLimits())
	writeIntOptions(&b, "kStreamAudioBitrateOptions", audioOpts)
	writeIntOptions(&b, "kStreamAccessibilityOptions", accOpts)
	b.WriteString("\n")
	writeStreamConstants(&b)
	b.WriteString("// clang-format on\n")
	return b.Bytes(), nil
}

func mapIntLabels(values []int) map[string]string {
	out := make(map[string]string, len(values))
	for _, v := range values {
		out[strconv.Itoa(v)] = strconv.Itoa(v)
	}
	return out
}

func writeStreamConstants(b *bytes.Buffer) {
	fmt.Fprintf(b, "inline constexpr const char* kStreamDefaultName = %s;\n", cppQuote(streamspec.DefaultStreamName))
	fmt.Fprintf(b, "inline constexpr int kStreamNameMaxLength = %d;\n", streamspec.MaxStreamNameRunes)
	fmt.Fprintf(b, "inline constexpr int kStreamViewerLimitMax = %d;\n", streamspec.MaxViewerLimit)
	fmt.Fprintf(b, "inline constexpr int kStreamBitrateMinKbps = %d;\n", streamspec.MinStreamBitrateKbps)
	fmt.Fprintf(b, "inline constexpr int kStreamBitrateMaxKbps = %d;\n", streamspec.MaxStreamBitrateKbps)
	fmt.Fprintf(b, "inline constexpr int kStreamBitrateStepKbps = %d;\n", streamspec.StreamBitrateStepKbps)
	fmt.Fprintf(b, "inline constexpr int kStreamDefaultBitrateKbps = %d;\n", streamspec.DefaultStreamBitrateKbps)
	fmt.Fprintf(b, "inline constexpr int kStreamDefaultFps = %d;\n", streamspec.DefaultFPS)
	fmt.Fprintf(b, "inline constexpr int kStreamMaxFps = %d;\n", streamspec.MaxFPS)
	fmt.Fprintf(b, "inline constexpr int kStreamDefaultAudioBitrateKbps = %d;\n", streamspec.DefaultAudioBitrateKbps)
	fmt.Fprintf(b, "inline constexpr int kStreamAccessibilityMin = %d;\n", streamspec.MinAccessibility)
	fmt.Fprintf(b, "inline constexpr int kStreamAccessibilityMax = %d;\n", streamspec.MaxAccessibility)
	fmt.Fprintf(b, "inline constexpr const char* kStreamDefaultResolution = %s;\n", cppQuote(streamspec.DefaultResolution))
	fmt.Fprintf(b, "inline constexpr const char* kStreamResolutionSource = %s;\n", cppQuote(streamspec.ResolutionSource))
	fmt.Fprintf(b, "inline constexpr const char* kStreamCodecVp8 = %s;\n", cppQuote(streamspec.CodecVP8))
	fmt.Fprintf(b, "inline constexpr const char* kStreamDefaultCodec = %s;\n", cppQuote(streamspec.DefaultVideoCodec))
}
