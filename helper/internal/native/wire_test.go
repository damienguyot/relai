package native

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitLinesEdgeCases(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"  ", []string{"  "}},
		{"a\nb\rc\x00d", []string{"a", "b", "c", "d"}},
		{"\x01\x02command x=1\n\n\x03\x04second y=2", []string{"command x=1", "second y=2"}},
		{"line with trailing control\t", []string{"line with trailing control\t"}},
	}
	for _, tc := range cases {
		got := splitLines(tc.in)
		if len(tc.want) == 0 && len(got) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("splitLines(%q) = %#v, attendu %#v", tc.in, got, tc.want)
		}
	}
}

func TestParseLineEdgeCases(t *testing.T) {
	cases := []struct {
		line string
		name string
		want map[string]string
	}{
		{"", "", map[string]string{}},
		{"notifyclientupdated clid=25 name=hello\\sworld", "notifyclientupdated", map[string]string{"clid": "25", "name": "hello world"}},
		{"notifyclientupdated  clid=25   flag  k=v=w", "notifyclientupdated", map[string]string{"clid": "25", "flag": "", "k": "v=w"}},
		{" leading=1 second=2", "", map[string]string{}},
		{"path a=1", "path", map[string]string{"a": "1"}},
		{"bad|name x=1", "", map[string]string{"bad|name": "", "x": "1"}},
	}
	for _, tc := range cases {
		name, params := parseLine(tc.line)
		if name != tc.name || !reflect.DeepEqual(params, tc.want) {
			t.Errorf("parseLine(%q) = %q %#v, attendu %q %#v", tc.line, name, params, tc.name, tc.want)
		}
	}
}

func TestNextRecordSplitting(t *testing.T) {
	cases := []struct {
		line string
		recs []string
	}{
		{"notifyclientupdated clid=25 client_is_streaming=1", []string{"notifyclientupdated clid=25 client_is_streaming=1"}},
		{"cmd a=1|b=2|c=3", []string{"cmd a=1", "b=2", "c=3"}},
		{`cmd name=a\pb|x=1`, []string{`cmd name=a\pb`, "x=1"}},
		{"cmd a=1||b=2|", []string{"cmd a=1", "", "b=2", ""}},
	}
	for _, tc := range cases {
		var got []string
		rec, rest, more := nextRecord(tc.line)
		for {
			got = append(got, rec)
			if !more {
				break
			}
			rec, rest, more = nextRecord(rest)
		}
		if len(got) != len(tc.recs) {
			t.Fatalf("nextRecord(%q) = %q, attendu %q", tc.line, got, tc.recs)
		}
		for i := range got {
			if got[i] != tc.recs[i] {
				t.Fatalf("nextRecord(%q)[%d] = %q, attendu %q", tc.line, i, got[i], tc.recs[i])
			}
		}
	}
}

func FuzzNextRecord(f *testing.F) {
	f.Add("notifycliententerview clid=30 client_is_streaming=1|clid=34 client_is_streaming=0")
	f.Add("a|b||c|")
	f.Add(`name=a\pb|x=1`)
	f.Fuzz(func(t *testing.T, line string) {
		if len(line) > 4096 {
			line = line[:4096]
		}
		var rebuilt strings.Builder
		rec, rest, more := nextRecord(line)
		first := true
		for {
			if !first {
				rebuilt.WriteByte('|')
			}
			rebuilt.WriteString(rec)
			first = false
			if !more {
				break
			}
			rec, rest, more = nextRecord(rest)
		}
		if rebuilt.String() != line {
			t.Fatalf("reconstruction %q != %q", rebuilt.String(), line)
		}
	})
}

func TestBuildCommandEscaping(t *testing.T) {
	got := buildCommand("streamsignaling",
		[2]string{"id", "stream-1"},
		[2]string{"json", `{"cmd":"x","v":"a b|c"}`},
		[2]string{"-flag", ""},
	)
	want := `streamsignaling id=stream-1 json={"cmd":"x","v":"a\sb\pc"} -flag`
	if got != want {
		t.Fatalf("buildCommand = %q, attendu %q", got, want)
	}
}
