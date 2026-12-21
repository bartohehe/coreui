package zone

import (
	"net/netip"
	"strings"
)

// Host is one line of a hosts file.
type Host struct {
	IP netip.Addr `json:"ip"`
	// Names are lowercase and have no trailing dot.
	Names []string `json:"names"`
}

// ParseHosts reads a file in /etc/hosts format. Lines it does not understand
// are skipped, which is also what the hosts plugin does.
func ParseHosts(text string) []Host {
	var out []Host
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "#")
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		ip, err := netip.ParseAddr(fields[0])
		if err != nil {
			continue
		}
		h := Host{IP: ip}
		for _, name := range fields[1:] {
			h.Names = append(h.Names, strings.ToLower(strings.TrimSuffix(name, ".")))
		}
		out = append(out, h)
	}
	return out
}
