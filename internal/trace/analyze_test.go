package trace

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fixture returns the ConfigMap of the fake store.
func fixture(t *testing.T) map[string]string {
	t.Helper()
	dir := filepath.Join("..", "store", "fake", "fixture")
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		data[f.Name()] = string(b)
	}
	return data
}

const labCorefile = `lab.test:53 {
    file /etc/coredns/db.lab.test
    forward . 1.1.1.1
}

other.test:53 {
    minimal
    hosts {
        10.9.9.9 api.other.test
    }
}

missing.test:53 {
    file /etc/coredns/db.missing.test
}
`

const labZone = `$ORIGIN lab.test.
$TTL 600
@      IN SOA ns1 hostmaster 1 3600 600 604800 60
@      IN NS  ns1
ns1    IN A   10.0.0.1
sub    IN NS  ns.sub
ns.sub IN A   10.0.0.2
*.wild IN A   10.0.0.3
a.b.c  IN A   10.0.0.4
ext    IN CNAME www.example.com.
cross  IN CNAME api.other.test.
loop   IN CNAME loop
mx     IN MX  10 mail
mail   IN A   10.0.0.5
`

// steps formats the chain as "plugin:reason" for the steps that ran.
func steps(a Analysis) string {
	var out []string
	for _, s := range a.Steps {
		if s.State != StateSkip {
			out = append(out, s.Plugin+":"+s.Reason)
		}
	}
	return strings.Join(out, " ")
}

// compact joins records with single spaces instead of tabs.
func compact(rrs []string) []string {
	out := make([]string, len(rrs))
	for i, rr := range rrs {
		out[i] = strings.Join(strings.Fields(rr), " ")
	}
	return out
}

func TestAnalyze(t *testing.T) {
	home := fixture(t)
	lab := map[string]string{"Corefile": labCorefile, "db.lab.test": labZone}

	tests := []struct {
		name, qname, qtype string
		data               map[string]string
		block              string
		steps              string
		by                 string
		kind               Kind
		rcode              string
		aa                 bool
		answer             []string
		authority          []string
		additional         []string
		freshTTL           uint32
		zone, rel          string
	}{
		{
			name: "A record in the zone", qname: "router.home.arpa", qtype: "A", data: home,
			block: "home.arpa:53",
			steps: "metadata:metadata errors:errors log:log cache:cache hosts:hosts_fallthrough file:file_answer",
			by:    "file", kind: KindAnswer, rcode: "NOERROR", aa: true,
			answer:    []string{"router.home.arpa. 300 IN A 192.168.1.1"},
			authority: []string{"home.arpa. 300 IN NS ns1.home.arpa."},
			freshTTL:  300,
		},
		{
			name: "CNAME inside the zone", qname: "mymind.home.arpa.", qtype: "A", data: home,
			block: "home.arpa:53",
			steps: "metadata:metadata errors:errors log:log cache:cache hosts:hosts_fallthrough file:file_cname",
			by:    "file", kind: KindCNAME, rcode: "NOERROR", aa: true,
			answer: []string{
				"mymind.home.arpa. 300 IN CNAME m920q.home.arpa.",
				"m920q.home.arpa. 300 IN A 192.168.1.38",
			},
			authority: []string{"home.arpa. 300 IN NS ns1.home.arpa."},
			freshTTL:  300,
		},
		{
			name: "CNAME asked for itself", qname: "MyMind.Home.Arpa", qtype: "CNAME", data: home,
			block: "home.arpa:53",
			steps: "metadata:metadata errors:errors log:log cache:cache hosts:hosts_fallthrough file:file_answer",
			by:    "file", kind: KindAnswer, rcode: "NOERROR", aa: true,
			answer:    []string{"mymind.home.arpa. 300 IN CNAME m920q.home.arpa."},
			authority: []string{"home.arpa. 300 IN NS ns1.home.arpa."},
			freshTTL:  300,
		},
		{
			name: "answer from hosts", qname: "drukarka.home.arpa", qtype: "A", data: home,
			block: "home.arpa:53",
			steps: "metadata:metadata errors:errors log:log cache:cache hosts:hosts_answer",
			by:    "hosts", kind: KindAnswer, rcode: "NOERROR", aa: true,
			answer:   []string{"drukarka.home.arpa. 300 IN A 192.168.1.50"},
			freshTTL: 300,
		},
		{
			name: "hosts knows the name, but not as AAAA", qname: "drukarka.home.arpa", qtype: "AAAA", data: home,
			block: "home.arpa:53",
			steps: "metadata:metadata errors:errors log:log cache:cache hosts:hosts_nodata",
			by:    "hosts", kind: KindNoData, rcode: "NOERROR", aa: true,
			freshTTL: 5,
		},
		{
			name: "NXDOMAIN", qname: "nieistnieje.home.arpa", qtype: "A", data: home,
			block: "home.arpa:53",
			steps: "metadata:metadata errors:errors log:log cache:cache hosts:hosts_fallthrough file:file_nxdomain",
			by:    "file", kind: KindNXDomain, rcode: "NXDOMAIN", aa: true,
			authority: []string{"home.arpa. 300 IN SOA ns1.home.arpa. hostmaster.home.arpa. 2026122001 3600 600 604800 60"},
			freshTTL:  300,
			zone:      "home.arpa", rel: "nieistnieje",
		},
		{
			name: "NODATA", qname: "router.home.arpa", qtype: "MX", data: home,
			block: "home.arpa:53",
			steps: "metadata:metadata errors:errors log:log cache:cache hosts:hosts_fallthrough file:file_nodata",
			by:    "file", kind: KindNoData, rcode: "NOERROR", aa: true,
			authority: []string{"home.arpa. 300 IN SOA ns1.home.arpa. hostmaster.home.arpa. 2026122001 3600 600 604800 60"},
			freshTTL:  300,
		},
		{
			name: "name outside every zone goes to forward", qname: "github.com", qtype: "AAAA", data: home,
			block: ".:53",
			steps: "metadata:metadata errors:errors log:log cache:cache forward:forward",
			by:    "forward", kind: KindForward,
		},
		{
			name: "wildcard in a block without cache", qname: "grafana.k8s.home.arpa", qtype: "A", data: home,
			block: "k8s.home.arpa:53",
			steps: "metadata:metadata errors:errors log:log file:file_wildcard",
			by:    "file", kind: KindAnswer, rcode: "NOERROR", aa: true,
			answer:    []string{"grafana.k8s.home.arpa. 60 IN A 192.168.1.240"},
			authority: []string{"k8s.home.arpa. 60 IN NS ns1.k8s.home.arpa."},
		},
		{
			name: "SOA of the zone", qname: "home.arpa", qtype: "SOA", data: home,
			block: "home.arpa:53",
			steps: "metadata:metadata errors:errors log:log cache:cache hosts:hosts_fallthrough file:file_answer",
			by:    "file", kind: KindAnswer, rcode: "NOERROR", aa: true,
			answer:    []string{"home.arpa. 300 IN SOA ns1.home.arpa. hostmaster.home.arpa. 2026122001 3600 600 604800 60"},
			authority: []string{"home.arpa. 300 IN NS ns1.home.arpa."},
			freshTTL:  300,
		},
		{
			name: "NS of the zone with the address of the server", qname: "home.arpa", qtype: "NS", data: home,
			block: "home.arpa:53",
			steps: "metadata:metadata errors:errors log:log cache:cache hosts:hosts_fallthrough file:file_answer",
			by:    "file", kind: KindAnswer, rcode: "NOERROR", aa: true,
			answer:     []string{"home.arpa. 300 IN NS ns1.home.arpa."},
			additional: []string{"ns1.home.arpa. 300 IN A 192.168.1.241"},
			freshTTL:   300,
		},
		{
			name: "delegation", qname: "x.sub.lab.test", qtype: "A", data: lab,
			block: "lab.test:53", steps: "file:file_referral",
			by: "file", kind: KindReferral, rcode: "NOERROR",
			authority:  []string{"sub.lab.test. 600 IN NS ns.sub.lab.test."},
			additional: []string{"ns.sub.lab.test. 600 IN A 10.0.0.2"},
		},
		{
			name: "empty non-terminal", qname: "c.lab.test", qtype: "A", data: lab,
			block: "lab.test:53", steps: "file:file_nodata",
			by: "file", kind: KindNoData, rcode: "NOERROR", aa: true,
			authority: []string{"lab.test. 600 IN SOA ns1.lab.test. hostmaster.lab.test. 1 3600 600 604800 60"},
		},
		{
			name: "CNAME to another zone of the same server", qname: "cross.lab.test", qtype: "A", data: lab,
			block: "lab.test:53", steps: "file:file_cname_external",
			by: "file", kind: KindCNAME, rcode: "NOERROR", aa: true,
			answer: []string{
				"cross.lab.test. 600 IN CNAME api.other.test.",
				"api.other.test. 3600 IN A 10.9.9.9",
			},
			authority: []string{"lab.test. 600 IN NS ns1.lab.test."},
		},
		{
			name: "CNAME to a name no block serves", qname: "ext.lab.test", qtype: "A", data: lab,
			block: "lab.test:53", steps: "file:file_cname_external",
			by: "file", kind: KindCNAME, rcode: "NOERROR", aa: true,
			answer:    []string{"ext.lab.test. 600 IN CNAME www.example.com."},
			authority: []string{"lab.test. 600 IN NS ns1.lab.test."},
		},
		{
			name: "CNAME pointing to itself", qname: "loop.lab.test", qtype: "A", data: lab,
			block: "lab.test:53", steps: "file:file_servfail",
			by: "file", kind: KindFailure, rcode: "SERVFAIL",
		},
		{
			name: "MX with the address of the mail server", qname: "mx.lab.test", qtype: "MX", data: lab,
			block: "lab.test:53", steps: "file:file_answer",
			by: "file", kind: KindAnswer, rcode: "NOERROR", aa: true,
			answer:     []string{"mx.lab.test. 600 IN MX 10 mail.lab.test."},
			authority:  []string{"lab.test. 600 IN NS ns1.lab.test."},
			additional: []string{"mail.lab.test. 600 IN A 10.0.0.5"},
		},
		{
			name: "hosts without fallthrough fails for unknown names", qname: "nope.other.test", qtype: "A", data: lab,
			block: "other.test:53", steps: "minimal:minimal hosts:hosts_servfail",
			by: "hosts", kind: KindFailure, rcode: "SERVFAIL",
		},
		{
			name: "zone file missing from the ConfigMap", qname: "a.missing.test", qtype: "A", data: lab,
			block: "missing.test:53", steps: "file:file_missing",
			by: "file", kind: KindFailure, rcode: "SERVFAIL",
		},
		{
			name: "no block for the name", qname: "example.org", qtype: "A", data: lab,
			kind: KindRefused, rcode: "REFUSED",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := NewAnalyzer(tt.data["Corefile"], tt.data)
			if err != nil {
				t.Fatal(err)
			}
			got := a.Analyze(tt.qname, tt.qtype)
			p := got.Prediction
			block := ""
			if got.Block != nil {
				block = got.Block.Label
			}
			if block != tt.block {
				t.Errorf("block = %q, want %q", block, tt.block)
			}
			if s := steps(got); s != tt.steps {
				t.Errorf("steps:\n got %s\nwant %s", s, tt.steps)
			}
			if p.By != tt.by || p.Kind != tt.kind || p.Rcode != tt.rcode || p.Authoritative != tt.aa {
				t.Errorf("prediction = %s %s %s aa=%v, want %s %s %s aa=%v", p.By, p.Kind, p.Rcode, p.Authoritative, tt.by, tt.kind, tt.rcode, tt.aa)
			}
			for _, sec := range []struct {
				name      string
				got, want []string
			}{{"answer", p.Answer, tt.answer}, {"authority", p.Authority, tt.authority}, {"additional", p.Additional, tt.additional}} {
				if g := compact(sec.got); !slices.Equal(g, sec.want) && len(g)+len(sec.want) > 0 {
					t.Errorf("%s:\n got %q\nwant %q", sec.name, g, sec.want)
				}
			}
			if p.FreshTTL != tt.freshTTL {
				t.Errorf("fresh TTL = %d, want %d", p.FreshTTL, tt.freshTTL)
			}
			if p.Zone != tt.zone || p.Rel != tt.rel {
				t.Errorf("record to add = %q in %q, want %q in %q", p.Rel, p.Zone, tt.rel, tt.zone)
			}
		})
	}
}

func TestAnalyzeSkipsPluginsAfterTheAnswer(t *testing.T) {
	a, err := NewAnalyzer(labCorefile, map[string]string{"db.lab.test": labZone})
	if err != nil {
		t.Fatal(err)
	}
	got := a.Analyze("mail.lab.test", "A")
	if len(got.Steps) != 2 || got.Steps[1].Plugin != "forward" || got.Steps[1].State != StateSkip {
		t.Errorf("steps = %+v, want forward skipped", got.Steps)
	}
	if !got.Prediction.Certain {
		t.Error("prediction should be certain")
	}
}

func TestAnalyzeUncertain(t *testing.T) {
	tests := []struct{ name, corefile, reason string }{
		{"rewrite", ".:53 {\n rewrite name a.test b.test\n forward . 1.1.1.1\n}\n", "not_modeled"},
		{"hosts file outside the ConfigMap", ".:53 {\n hosts /data/extra.hosts {\n  fallthrough\n }\n forward . 1.1.1.1\n}\n", "hosts_unknown_file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := NewAnalyzer(tt.corefile, nil)
			if err != nil {
				t.Fatal(err)
			}
			got := a.Analyze("a.test", "A")
			if got.Prediction.Certain {
				t.Error("prediction should not be certain")
			}
			if got.Steps[0].Reason != tt.reason || got.Prediction.By != "forward" {
				t.Errorf("steps = %+v, by = %q", got.Steps, got.Prediction.By)
			}
		})
	}
}

func TestAnalyzeRejectsBrokenCorefile(t *testing.T) {
	if _, err := NewAnalyzer(".:53 {\n nosuchplugin\n}\n", nil); err == nil {
		t.Error("want an error for an unknown plugin")
	}
}
