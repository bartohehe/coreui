package traffic

import (
	"net"
	"slices"
	"strings"

	"github.com/bartohehe/coreui/internal/corefile"
)

// setup is what the saved Corefile says about logs and metrics.
type setup struct {
	upstreams []string
	// noLog and noMetrics are the blocks whose queries stay invisible.
	noLog, noMetrics []string
	blocks           int
	// metricsPort is empty when no block exports metrics to other hosts.
	metricsPort string
	// metricsLocal means they are exported, but only inside the pod. That
	// is the default of the prometheus plugin.
	metricsLocal bool
	// upstreamLogged means the log names the upstream of every forwarded
	// query, which takes the metadata plugin and a longer log format.
	upstreamLogged bool
}

func readSetup(text string) (setup, error) {
	blocks, err := corefile.Parse(text)
	if err != nil {
		return setup{}, err
	}
	s := setup{upstreams: []string{}, blocks: len(blocks), upstreamLogged: true}
	for _, b := range blocks {
		label := strings.Join(b.Keys, " ")
		log, metrics, forward, named, metadata := false, false, false, false, false
		for _, p := range b.Plugins {
			switch p.Name {
			case "log":
				log = true
				named = strings.Contains(strings.Join(p.Args, " "), "{/forward/upstream}")
			case "metadata":
				metadata = true
			case "prometheus":
				metrics = true
				s.addMetrics(p.Args)
			case "forward":
				forward = true
				s.addUpstreams(p.Args)
			}
		}
		if log && forward && (!named || !metadata) {
			s.upstreamLogged = false
		}
		if !log {
			s.noLog = append(s.noLog, label)
		}
		if !metrics {
			s.noMetrics = append(s.noMetrics, label)
		}
	}
	return s, nil
}

// addMetrics reads "prometheus [ADDRESS]".
func (s *setup) addMetrics(args []string) {
	addr := "localhost:9153"
	if len(args) > 0 {
		addr = args[0]
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return
	}
	if ip := net.ParseIP(host); host == "localhost" || (ip != nil && ip.IsLoopback()) {
		s.metricsLocal = true
		return
	}
	if s.metricsPort == "" {
		s.metricsPort = port
	}
}

// addUpstreams reads "forward FROM TO...". Only the servers for all names
// count: a forward for one zone is not the way to the internet.
func (s *setup) addUpstreams(args []string) {
	if len(args) < 2 || args[0] != "." {
		return
	}
	for _, to := range args[1:] {
		to = strings.TrimSuffix(to, ":53")
		if !slices.Contains(s.upstreams, to) {
			s.upstreams = append(s.upstreams, to)
		}
	}
}
