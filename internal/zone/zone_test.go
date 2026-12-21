package zone

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const sample = `$ORIGIN home.arpa.
$TTL 1h

@ IN SOA ns1.home.arpa. hostmaster.home.arpa. (
    2026122001 ; serial
    3600 600 604800 60 )

@       IN NS    ns1
ns1     IN A     192.168.1.241
Router  IN A     192.168.1.1
gw      IN CNAME router
short   60 IN A  192.168.1.9
blog    IN CNAME example.com.
@       IN MX    10 mail.example.com.
@       IN TXT   "v=spf1; -all" "second"
_ssh._tcp IN SRV 0 5 22 ns1
@       IN CAA   0 issue "ca.test"
`

func ttl(n uint32) *uint32 { return &n }

func mustParse(t *testing.T, text string) *Zone {
	t.Helper()
	z, err := Parse("home.arpa", text)
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func TestParse(t *testing.T) {
	z := mustParse(t, sample)
	want := []Record{
		{Name: "@", Type: "NS", Value: "ns1"},
		{Name: "ns1", Type: "A", Value: "192.168.1.241"},
		{Name: "router", Type: "A", Value: "192.168.1.1"},
		{Name: "gw", Type: "CNAME", Value: "router"},
		{Name: "short", Type: "A", Value: "192.168.1.9", TTL: ttl(60)},
		{Name: "blog", Type: "CNAME", Value: "example.com."},
		{Name: "@", Type: "MX", Value: "10 mail.example.com."},
		{Name: "@", Type: "TXT", Value: `"v=spf1; -all" "second"`},
		{Name: "_ssh._tcp", Type: "SRV", Value: "0 5 22 ns1"},
	}
	if !reflect.DeepEqual(z.Records, want) {
		t.Errorf("records:\ngot  %+v\nwant %+v", z.Records, want)
	}
	if z.DefaultTTL != 3600 || z.SOA.Serial != 2026122001 {
		t.Errorf("DefaultTTL %d, serial %d", z.DefaultTTL, z.SOA.Serial)
	}
	if len(z.Preserved) != 1 || !strings.Contains(z.Preserved[0].String(), "ca.test") {
		t.Errorf("preserved: %v", z.Preserved)
	}
	if !slices.Equal(z.Losses, []Loss{LossComments}) {
		t.Errorf("losses: %v", z.Losses)
	}
}

func TestParseErrors(t *testing.T) {
	soa := "@ 60 IN SOA ns1 admin 1 2 3 4 5\n"
	tests := map[string]string{
		"no SOA":            "$TTL 60\nns1 IN A 192.168.1.1\n",
		"two SOA":           soa + soa,
		"SOA of other zone": "other.test. 60 IN SOA ns1 admin 1 2 3 4 5\n",
		"include":           soa + "$INCLUDE /etc/passwd\n",
		"syntax":            soa + "ns1 IN A not-an-address\n",
		"open parenthesis":  "@ 60 IN SOA ns1 admin ( 1 2 3 4 5\n",
	}
	for name, text := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse("home.arpa", text); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestDefaultTTLWithoutDirective(t *testing.T) {
	z := mustParse(t, "@ 120 IN SOA ns1 admin 1 2 3 4 5\na 120 IN A 1.1.1.1\nb 60 IN A 1.1.1.2\n")
	if z.DefaultTTL != 120 || z.Records[0].TTL != nil || z.Records[1].TTL == nil {
		t.Errorf("default %d, records %+v", z.DefaultTTL, z.Records)
	}
}

func TestLosses(t *testing.T) {
	soa := "@ 60 IN SOA ns1 admin 1 2 3 4 5\n"
	tests := []struct {
		name, text string
		want       []Loss
	}{
		{"none", soa, nil},
		{"semicolon in quotes", soa + `a IN TXT "x;y"` + "\n", nil},
		{"escaped quote", soa + `a IN TXT "x\";y"` + "\n", nil},
		{"comment", soa + "; note\n", []Loss{LossComments}},
		{"generate", soa + "$GENERATE 1-3 host$ A 192.168.1.$\n", []Loss{LossGenerate}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if z := mustParse(t, tt.text); !slices.Equal(z.Losses, tt.want) {
				t.Errorf("got %v, want %v", z.Losses, tt.want)
			}
		})
	}
}

// parse → render → parse must give the same zone, and rendering again must
// give the same text.
func TestRoundTrip(t *testing.T) {
	first := mustParse(t, sample)
	text, err := first.Render()
	if err != nil {
		t.Fatal(err)
	}
	second := mustParse(t, text)
	if !reflect.DeepEqual(first.Records, second.Records) {
		t.Errorf("records changed:\n%+v\n%+v", first.Records, second.Records)
	}
	if first.SOA.String() != second.SOA.String() || first.DefaultTTL != second.DefaultTTL {
		t.Error("SOA or default TTL changed")
	}
	if len(second.Preserved) != 1 || first.Preserved[0].String() != second.Preserved[0].String() {
		t.Errorf("preserved records changed: %v", second.Preserved)
	}
	if len(second.Losses) != 0 {
		t.Errorf("a rendered file must not lose anything on the next save: %v", second.Losses)
	}
	again, err := second.Render()
	if err != nil {
		t.Fatal(err)
	}
	if again != text {
		t.Errorf("rendering is not stable:\n%s\n---\n%s", text, again)
	}
}

func TestRenderFormat(t *testing.T) {
	z := mustParse(t, "$TTL 60\n@ IN SOA ns1 admin 7 2 3 4 5\n")
	if err := z.SetRecords([]Record{
		{Name: "ns1", Type: "A", Value: "192.168.1.241"},
		{Name: "gw", Type: "CNAME", Value: "ns1", TTL: ttl(0)},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := z.Render()
	if err != nil {
		t.Fatal(err)
	}
	want := `$ORIGIN home.arpa.
$TTL 60

@                           IN SOA    ns1.home.arpa. admin.home.arpa. 7 2 3 4 5

ns1                         IN A      192.168.1.241
gw                   0      IN CNAME  ns1.home.arpa.
`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestNextSerial(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 23, 0, 0, 0, time.UTC) }
	tests := []struct {
		name    string
		current uint32
		now     time.Time
		want    uint32
	}{
		{"first save of the day", 2026122007, day(21), 2026122101},
		{"second save of the day", 2026122101, day(21), 2026122102},
		{"the 100th save runs into the next day", 2026122199, day(21), 2026122200},
		{"and the next day continues from there", 2026122200, day(22), 2026122201},
		{"small counter", 7, day(21), 2026122101},
		{"serial from the future", 2027010101, day(21), 2027010102},
		{"new year", 2026123199, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), 2027010101},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NextSerial(tt.current, tt.now); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

// The cases are shared with the frontend's validation.
func TestValidation(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/validation.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Zone     string
		Existing []Record
		Cases    []struct {
			Case    string
			Record  json.RawMessage
			Problem Problem
		}
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, tt := range file.Cases {
		t.Run(tt.Case, func(t *testing.T) {
			var rec Record
			if err := json.Unmarshal(tt.Record, &rec); err != nil {
				t.Fatal(err)
			}
			z, err := Parse(file.Zone, "$TTL 3600\n@ IN SOA ns1 admin 1 2 3 4 5\n")
			if err != nil {
				t.Fatal(err)
			}
			err = z.SetRecords(append(slices.Clone(file.Existing), rec))

			var got Problem
			var invalid *Invalid
			if errors.As(err, &invalid) {
				got = invalid.Problem
				if invalid.Index != len(file.Existing) {
					t.Errorf("wrong record blamed: %d", invalid.Index)
				}
			}
			if got != tt.Problem {
				t.Errorf("got problem %q, want %q", got, tt.Problem)
			}
			if err == nil {
				if _, err := z.Render(); err != nil {
					t.Errorf("accepted, but cannot be rendered: %v", err)
				}
			}
		})
	}
}

func TestCNAMENextToPreservedRecord(t *testing.T) {
	z := mustParse(t, "$TTL 60\n@ IN SOA ns1 admin 1 2 3 4 5\nx IN CAA 0 issue \"ca.test\"\n")
	err := z.SetRecords([]Record{{Name: "x", Type: "CNAME", Value: "y"}})
	var invalid *Invalid
	if !errors.As(err, &invalid) || invalid.Problem != ProblemOtherRecords {
		t.Errorf("got %v", err)
	}
}

func TestParseHosts(t *testing.T) {
	got := ParseHosts("# comment\n192.168.1.50 Drukarka.home.arpa. drukarka # inline\nfd00::5 v6.home.arpa\nbroken line\n192.168.1.51\n")
	if len(got) != 2 || got[0].IP.String() != "192.168.1.50" || !slices.Equal(got[0].Names, []string{"drukarka.home.arpa", "drukarka"}) {
		t.Errorf("got %+v", got)
	}
}
