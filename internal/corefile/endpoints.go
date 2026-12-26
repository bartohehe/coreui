package corefile

import "net"

// Endpoint is an HTTP address CoreDNS opens for monitoring.
type Endpoint struct {
	Plugin string
	// Addr is the address as CoreDNS uses it, e.g. ":8080".
	Addr string
	Port string
	Path string
	// Local means only the pod itself can reach the address.
	Local bool
}

// endpointPlugins are the plugins with an HTTP address, with the defaults of
// CoreDNS 1.15.0.
var endpointPlugins = []struct{ name, addr, path string }{
	{"health", ":8080", "/health"},
	{"ready", ":8181", "/ready"},
	{"prometheus", "localhost:9153", "/metrics"},
}

// Endpoints lists the monitoring addresses in the order health, ready,
// prometheus. Several blocks usually share one, which is then listed once.
func Endpoints(blocks []Block) []Endpoint {
	var out []Endpoint
	seen := map[string]bool{}
	for _, d := range endpointPlugins {
		for _, b := range blocks {
			for _, p := range b.Plugins {
				if p.Name != d.name {
					continue
				}
				e := Endpoint{Plugin: d.name, Addr: d.addr, Path: d.path}
				if len(p.Args) > 0 {
					e.Addr = p.Args[0]
				}
				host, port, err := net.SplitHostPort(e.Addr)
				if err != nil || seen[d.name+e.Addr] {
					continue // CoreDNS would not start with a bad address
				}
				seen[d.name+e.Addr] = true
				ip := net.ParseIP(host)
				e.Port, e.Local = port, host == "localhost" || (ip != nil && ip.IsLoopback())
				out = append(out, e)
			}
		}
	}
	return out
}
