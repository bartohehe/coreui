package zone

import (
	"net/netip"
	"strings"

	"github.com/miekg/dns"
)

// DeviceNames maps addresses to names, to tell who sent a query. A PTR
// record says it best, then the hosts file, then A and AAAA records. When
// an address has several names of the same kind, the first one wins.
func DeviceNames(zones []*Zone, hosts []Host) map[netip.Addr]string {
	names := map[netip.Addr]string{}
	add := func(ip netip.Addr, name string) {
		if _, taken := names[ip]; !taken {
			names[ip] = strings.TrimSuffix(name, ".")
		}
	}
	for _, z := range zones {
		// The panel does not edit PTR, so these are among the other records.
		for _, rr := range z.Preserved {
			if ptr, ok := rr.(*dns.PTR); ok {
				if ip, ok := reverseAddr(ptr.Hdr.Name); ok {
					add(ip, ptr.Ptr)
				}
			}
		}
	}
	for _, h := range hosts {
		if len(h.Names) > 0 {
			add(h.IP, h.Names[0])
		}
	}
	for _, z := range zones {
		for _, r := range z.Records {
			if (r.Type != "A" && r.Type != "AAAA") || strings.HasPrefix(r.Name, "*") {
				continue
			}
			ip, err := netip.ParseAddr(r.Value)
			if err != nil {
				continue
			}
			if r.Name == "@" {
				add(ip, z.Origin)
			} else {
				add(ip, r.Name+"."+z.Origin)
			}
		}
	}
	return names
}

// reverseAddr turns "20.1.168.192.in-addr.arpa." into 192.168.1.20. For
// IPv6 the name has 32 hexadecimal digits before ip6.arpa.
func reverseAddr(name string) (netip.Addr, bool) {
	name = strings.ToLower(name)
	if rest, ok := strings.CutSuffix(name, ".in-addr.arpa."); ok {
		p := strings.Split(rest, ".")
		if len(p) != 4 {
			return netip.Addr{}, false
		}
		ip, err := netip.ParseAddr(p[3] + "." + p[2] + "." + p[1] + "." + p[0])
		return ip, err == nil
	}
	rest, ok := strings.CutSuffix(name, ".ip6.arpa.")
	if !ok {
		return netip.Addr{}, false
	}
	digits := strings.Split(rest, ".")
	if len(digits) != 32 {
		return netip.Addr{}, false
	}
	var b strings.Builder
	for i := range digits {
		if i > 0 && i%4 == 0 {
			b.WriteByte(':')
		}
		b.WriteString(digits[len(digits)-1-i])
	}
	ip, err := netip.ParseAddr(b.String())
	return ip, err == nil
}
