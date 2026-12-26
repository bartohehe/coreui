package zone

import (
	"maps"
	"net/netip"
	"testing"
)

func TestDeviceNames(t *testing.T) {
	const soa = "$TTL 60\n@ IN SOA ns1 host 1 2 3 4 5\n"
	parse := func(origin, text string) *Zone {
		z, err := Parse(origin, soa+text)
		if err != nil {
			t.Fatal(err)
		}
		return z
	}
	home := parse("home.arpa", `@ A 192.168.1.2
m920q A 192.168.1.38
second A 192.168.1.38
* A 192.168.1.240
tv A 192.168.1.20
printer A 192.168.1.50
v6 AAAA fd00::1
alias CNAME m920q
`)
	reverse := parse("1.168.192.in-addr.arpa", "20 PTR salon.home.arpa.\n")
	reverse6 := parse("ip6.arpa", "2.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.d.f PTR nas.home.arpa.\nx PTR bad.\n")
	hosts := []Host{{IP: netip.MustParseAddr("192.168.1.50"), Names: []string{"drukarka.home.arpa", "hp"}}}

	got := map[string]string{}
	for ip, name := range DeviceNames([]*Zone{home, reverse, reverse6}, hosts) {
		got[ip.String()] = name
	}
	want := map[string]string{
		"192.168.1.2":  "home.arpa",
		"192.168.1.38": "m920q.home.arpa",
		"192.168.1.20": "salon.home.arpa",    // PTR before A
		"192.168.1.50": "drukarka.home.arpa", // hosts before A
		"fd00::1":      "v6.home.arpa",
		"fd00::2":      "nas.home.arpa",
	}
	if !maps.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}
