package corefile

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseKeepsFileOrderAndOptions(t *testing.T) {
	blocks, err := Parse(`# comment
home.arpa:53 {
    log
    errors
    hosts /etc/coredns/static.hosts {
        ttl 60
        fallthrough
    }
    file /etc/coredns/db.home.arpa
}
`)
	if err != nil {
		t.Fatal(err)
	}
	want := []Block{{
		Keys: []string{"home.arpa:53"},
		Line: 2,
		Plugins: []Plugin{
			{Name: "log", Line: 3},
			{Name: "errors", Line: 4},
			{Name: "hosts", Args: []string{"/etc/coredns/static.hosts"}, Line: 5, Options: []Option{
				{Name: "ttl", Args: []string{"60"}},
				{Name: "fallthrough"},
			}},
			{Name: "file", Args: []string{"/etc/coredns/db.home.arpa"}, Line: 9},
		},
	}}
	if !reflect.DeepEqual(blocks, want) {
		t.Errorf("got  %+v\nwant %+v", blocks, want)
	}
}

func TestParseImports(t *testing.T) {
	t.Run("snippet", func(t *testing.T) {
		blocks, err := Parse("(common) {\n    errors\n}\n.:53 {\n    import common\n}\n")
		if err != nil {
			t.Fatal(err)
		}
		if len(blocks) != 1 || len(blocks[0].Plugins) != 1 || blocks[0].Plugins[0].Name != "errors" {
			t.Errorf("snippet was not expanded: %+v", blocks)
		}
	})
	t.Run("file", func(t *testing.T) {
		_, err := Parse(".:53 {\n    errors\n    import /etc/passwd\n}\n")
		if err == nil || !strings.Contains(err.Error(), "line 3: import") {
			t.Errorf("want an error naming line 3, got %v", err)
		}
	})
}

func TestParseImportCannotBeDisguisedAsSnippet(t *testing.T) {
	for _, text := range []string{
		".:53 {\n    log (/etc/passwd)\n    import /etc/passwd\n}\n",
		".:53 {\n    import {$HOME}\n}\n",
		"import /etc/passwd\n",
	} {
		if _, err := Parse(text); err == nil || !strings.Contains(err.Error(), "import: ") {
			t.Errorf("Parse(%q) = %v, want the import to be refused", text, err)
		}
	}
}

func TestParseSyntaxError(t *testing.T) {
	if _, err := Parse(".:53 {\n    errors\n"); err == nil {
		t.Error("a missing closing brace must be an error")
	}
}

func TestZoneFiles(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []ZoneFile
	}{
		{
			name: "zone from the block",
			text: "dns://Home.Arpa.:53 {\n    file /zones/db.home.arpa\n}",
			want: []ZoneFile{{"home.arpa", "/zones/db.home.arpa"}},
		},
		{
			name: "zone from the argument",
			text: ".:53 {\n    file /zones/db.a a.test. b.test {\n        reload 30s\n    }\n}",
			want: []ZoneFile{{"a.test", "/zones/db.a"}, {"b.test", "/zones/db.a"}},
		},
		{
			name: "file used twice in one block",
			text: ".:53 {\n    file /zones/db.a a.test\n    file /zones/db.b b.test\n}",
			want: []ZoneFile{{"a.test", "/zones/db.a"}, {"b.test", "/zones/db.b"}},
		},
		{
			name: "several addresses, no port",
			text: "a.test, b.test {\n    file db\n}",
			want: []ZoneFile{{"a.test", "db"}, {"b.test", "db"}},
		},
		{name: "no file plugin", text: ".:53 {\n    forward . 1.1.1.1\n}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks, err := Parse(tt.text)
			if err != nil {
				t.Fatal(err)
			}
			if got := ZoneFiles(blocks); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestZoneFileKey(t *testing.T) {
	if got := (ZoneFile{Path: "/etc/coredns/db.home.arpa"}).Key(); got != "db.home.arpa" {
		t.Errorf("Key() = %q", got)
	}
}

func TestHostsSources(t *testing.T) {
	blocks, err := Parse(".:53 {\n    hosts /etc/coredns/static.hosts {\n        ttl 60\n        192.168.1.5 a.test b.test\n        fallthrough\n    }\n}\nb.test {\n    hosts\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	got := HostsSources(blocks)
	if len(got) != 2 || got[0].Key() != "static.hosts" || got[1].Key() != "" {
		t.Fatalf("got %+v", got)
	}
	if !strings.Contains(got[0].Inline, "192.168.1.5 a.test b.test\n") {
		t.Errorf("inline entries: %q", got[0].Inline)
	}
}

func TestEnvironmentIsNotExpanded(t *testing.T) {
	t.Setenv("UPSTREAM", "wrong")
	blocks, err := Parse("{$ZONE}:53 {\n    forward . {$UPSTREAM} {%OTHER%}\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(blocks[0].Plugins[0].Args, " "); got != ". {$UPSTREAM} {%OTHER%}" || blocks[0].Keys[0] != "{$ZONE}:53" {
		t.Errorf("keys %q, args %q", blocks[0].Keys, got)
	}
}
