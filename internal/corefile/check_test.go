package corefile

import (
	"slices"
	"strings"
	"testing"
)

func TestPluginOrder(t *testing.T) {
	if len(rank) != 62 {
		t.Errorf("got %d plugins, want the 62 of CoreDNS %s", len(rank), PluginsVersion)
	}
	// Pairs whose order decides how the panel explains a query.
	for _, pair := range [][2]string{
		{"metadata", "log"}, {"errors", "log"}, {"log", "cache"}, {"rewrite", "cache"}, {"acl", "cache"},
		{"cache", "hosts"}, {"hosts", "file"}, {"file", "forward"}, {"loop", "forward"},
	} {
		if !Known(pair[0]) || !Known(pair[1]) || rank[pair[0]] >= rank[pair[1]] {
			t.Errorf("%s must run before %s", pair[0], pair[1])
		}
	}
	for name := range supporting {
		if !Known(name) {
			t.Errorf("supporting plugin %s is not in plugin.cfg", name)
		}
	}
}

func TestChain(t *testing.T) {
	tests := []struct {
		name, body string
		want       string // names in order: * moved, ? unknown, () supporting
	}{
		{"already in order", "errors\nlog\ncache\nforward . 1.1.1.1", "errors log cache forward"},
		{"written below", "forward . 1.1.1.1\ncache\nlog", "log* cache* forward"},
		{"only one moved", "errors\nfile db\nhosts", "errors hosts* file"},
		{"supporting plugins never count as moved", "forward . 1.1.1.1\nreload\nprometheus", "(reload) (prometheus) forward"},
		{"unknown comes last", "foo\nerrors", "errors foo?"},
		{"same plugin twice", "file db.b b\nfile db.a a", "file file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks, err := Parse(".:53 {\n" + tt.body + "\n}\n")
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, s := range blocks[0].Chain() {
				name := s.Name
				if s.Supporting {
					name = "(" + name + ")"
				}
				if s.Moved {
					name += "*"
				}
				if !s.Known {
					name += "?"
				}
				got = append(got, name)
			}
			if strings.Join(got, " ") != tt.want {
				t.Errorf("got %v, want %s", got, tt.want)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name, text string
		want       []Problem
	}{
		{"fine", "home.arpa:53 {\n errors\n}\n.:53 {\n errors\n}\n", nil},
		{"no braces", "home.arpa\nerrors\n", nil},
		{"empty", "# nothing\n", []Problem{{Code: ProblemEmpty}}},
		{"only a snippet", "(common) {\n errors\n}\n", []Problem{{Code: ProblemEmpty}}},
		{"unknown plugins", ".:53 {\n errors\n foo\n bar\n}\n", []Problem{{ProblemUnknown, 3, "foo"}, {ProblemUnknown, 4, "bar"}}},
		{"first block not closed", "a.test {\n errors\n\n.:53 {\n errors\n}\n", []Problem{{Code: ProblemUnclosed, Line: 1}}},
		{"last block not closed", "a.test {\n errors\n}\n.:53 {\n errors\n", []Problem{{Code: ProblemUnclosed, Line: 4}}},
		{"extra brace", ".:53 {\n errors\n}\n}\n", []Problem{{Code: ProblemExtraBrace, Line: 4}}},
		{"brace in a comment", ".:53 {\n errors # }\n}\n", nil},
		{"file import", ".:53 {\n import /etc/passwd\n}\n", []Problem{{ProblemImport, 2, "/etc/passwd"}}},
		{"same address twice", ".:53 {\n errors\n}\n\ndns://. {\n log\n}\n", []Problem{{ProblemDuplicate, 5, "dns://."}}},
		{"same zone on another port", ".:53 {\n errors\n}\n.:54 {\n errors\n}\n", nil},
		{"same zone over tls", ".:53 {\n errors\n}\ntls://.:53 {\n errors\n}\n", nil},
		{"same address with bind", ".:53 {\n bind lo\n}\n.:53 {\n bind eth0\n}\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, got := Check(tt.text); !slices.Equal(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCheckReportsTheParsersLine(t *testing.T) {
	_, got := Check("a.test, {\n errors\n}\n")
	if len(got) != 1 || got[0].Code != ProblemSyntax || got[0].Line != 1 || got[0].Detail == "" {
		t.Errorf("got %+v", got)
	}
}
