package fake

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/bartohehe/coreui/internal/corefile"
	"github.com/bartohehe/coreui/internal/store"
	"github.com/bartohehe/coreui/internal/trace"
	"github.com/bartohehe/coreui/internal/zone"
)

// The generator makes up queries of a home network. Answers follow from the
// current ConfigMap, so an edited zone or Corefile changes the traffic too.
// Unlike in a real cluster, changes take effect at once.

var (
	outside = []string{
		"example.com", "www.example.org", "example.net", "www.wikipedia.org", "deb.debian.org",
		"go.dev", "proxy.golang.org", "registry.npmjs.org", "www.talos.dev", "acme-v02.api.letsencrypt.org",
	}
	outsideMissing = []string{"wpad.example.net", "stary-adres.example.com"}
	// Browsers and TVs look for such names on their own.
	localMissing = []string{"wpad.home.arpa", "telewizor.home.arpa"}
	clients      = []string{
		"192.168.1.38", "192.168.1.50", "192.168.1.101", "192.168.1.102", "192.168.1.105", "192.168.1.108", "192.168.1.113",
	}
)

const upstreamAddress = "192.168.1.1:53"

// podTraffic is what one pod remembers. Store.mu guards it.
type podTraffic struct {
	// cache maps a query to the time its answer expires.
	cache   map[string]time.Time
	metrics map[string]float64 // series name with labels -> value
}

// Logs implements store.Store. Traffic exists only while somebody reads the
// log; the panel does so all the time.
func (s *Store) Logs(ctx context.Context, pod store.Pod, _ time.Time) (io.ReadCloser, error) {
	if !s.exists(pod.Name) {
		return nil, fmt.Errorf("log of pod %s: %w", pod.Name, store.ErrNotFound)
	}
	// What is written to w can be read from r. Closing r makes the next
	// write fail, which ends the goroutine.
	r, w := io.Pipe()
	go func() {
		for {
			select {
			case <-ctx.Done():
				w.CloseWithError(ctx.Err())
				return
			case <-time.After(time.Duration(200+rand.IntN(1800)) * time.Millisecond):
			}
			if !s.exists(pod.Name) {
				_ = w.Close() // a restart replaced the pod
				return
			}
			name, qtype := s.pickQuery()
			line := s.answer(pod.Name, name, qtype, time.Now())
			if line == "" {
				continue
			}
			if _, err := fmt.Fprintf(w, "%s %s\n", time.Now().UTC().Format(time.RFC3339Nano), line); err != nil {
				return
			}
		}
	}()
	return r, nil
}

func (s *Store) exists(pod string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.pods, func(p store.Pod) bool { return p.Name == pod })
}

// pickQuery chooses a name: half of them from the zones and the hosts file,
// most of the rest from the internet.
func (s *Store) pickQuery() (name, qtype string) {
	qtype = "A"
	if rand.IntN(5) == 0 {
		qtype = "AAAA"
	}
	switch n := rand.IntN(100); {
	case n < 5:
		return pick(localMissing), qtype
	case n < 8:
		return pick(outsideMissing), qtype
	case n < 55:
		if names := s.localNames(); len(names) > 0 {
			return pick(names), qtype
		}
	}
	return pick(outside), qtype
}

func (s *Store) localNames() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	blocks, err := corefile.Parse(s.data[store.CorefileKey])
	if err != nil {
		return nil
	}
	var names []string
	for _, f := range corefile.ZoneFiles(blocks) {
		z, err := zone.Parse(f.Zone, s.data[f.Key()])
		if err != nil {
			continue
		}
		for _, r := range z.Records {
			switch {
			case r.Name == "@":
			case strings.HasPrefix(r.Name, "*"):
				names = append(names, "aplikacja"+r.Name[1:]+"."+f.Zone)
			default:
				names = append(names, r.Name+"."+f.Zone)
			}
		}
	}
	for _, h := range corefile.HostsSources(blocks) {
		for _, host := range zone.ParseHosts(s.data[h.Key()]) {
			names = append(names, host.Names...)
		}
	}
	return names
}

func pick(from []string) string { return from[rand.IntN(len(from))] }

// answer counts one query in the metrics of the pod and returns its log
// line, or "" when the Corefile does not log it.
func (s *Store) answer(pod, name, qtype string, now time.Time) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	text := s.data[store.CorefileKey]
	analyzer, err := trace.NewAnalyzer(text, s.data)
	if err != nil {
		return ""
	}
	an := analyzer.Analyze(name, qtype)
	blocks, err := corefile.Parse(text)
	if err != nil || an.Block == nil {
		return ""
	}
	i := slices.IndexFunc(blocks, func(b corefile.Block) bool { return b.Line == an.Block.Line })
	if i < 0 {
		return ""
	}
	plugins := map[string]corefile.Plugin{}
	for _, p := range blocks[i].Plugins {
		plugins[p.Name] = p
	}

	t := s.traffic[pod]
	if t == nil {
		t = &podTraffic{cache: map[string]time.Time{}, metrics: map[string]float64{}}
		s.traffic[pod] = t
	}

	p := an.Prediction
	rcode, flags, upstream := p.Rcode, "qr,rd", "-"
	seconds := 0.00005 + rand.Float64()*0.0002
	key := name + " " + qtype
	hit := p.Cache > 0 && now.Before(t.cache[key])
	if p.Kind == trace.KindForward {
		flags = "qr,rd,ra"
		rcode = "NOERROR"
		if slices.Contains(outsideMissing, name) || strings.HasSuffix(name, ".arpa") {
			rcode = "NXDOMAIN"
		}
		if !hit {
			upstream = upstreamAddress
			seconds = 0.006 + rand.ExpFloat64()*0.014
			if rand.IntN(60) == 0 {
				rcode = "SERVFAIL"
			}
		}
	}
	if p.Authoritative {
		flags = "qr,aa,rd"
	}
	if p.Cache > 0 && !hit && rcode != "SERVFAIL" {
		t.cache[key] = now.Add(time.Duration(p.Cache) * time.Second)
	}

	zoneLabel := `server="dns://:53",view="",zone="` + an.Block.Zone + `"`
	if _, ok := plugins["prometheus"]; ok {
		t.metrics[`coredns_dns_requests_total{family="1",proto="udp",`+zoneLabel+`,type="`+qtype+`"}`]++
		t.metrics[`coredns_dns_responses_total{plugin="`+p.By+`",rcode="`+rcode+`",`+zoneLabel+`}`]++
	}
	switch {
	case hit:
		t.metrics[`coredns_cache_hits_total{`+zoneLabel+`,type="success"}`]++
	case p.Cache > 0:
		t.metrics[`coredns_cache_misses_total{`+zoneLabel+`}`]++
	}
	if upstream != "-" {
		labels := `{proxy_name="forward",rcode="` + rcode + `",to="` + upstream + `"}`
		t.metrics["coredns_proxy_request_duration_seconds_count"+labels]++
		t.metrics["coredns_proxy_request_duration_seconds_sum"+labels] += seconds
	}

	log, ok := plugins["log"]
	if !ok {
		return ""
	}
	line := fmt.Sprintf(`[INFO] %s:%d - %d "%s IN %s. udp %d false 512" %s %s %d %.9fs`,
		pick(clients), 32768+rand.IntN(28000), rand.IntN(65536), qtype, name, len(name)+18, rcode, flags, len(name)+34, seconds)
	if strings.Contains(strings.Join(log.Args, " "), "{/forward/upstream}") {
		if _, ok := plugins["metadata"]; !ok {
			upstream = "-"
		}
		line += " " + upstream
	}
	return line
}

// Get implements store.Store. As in the real server, only a plugin that
// listens on the asked port answers.
func (s *Store) Get(_ context.Context, pod store.Pod, port, path string) (int, io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	blocks, err := corefile.Parse(s.data[store.CorefileKey])
	if err != nil {
		return 0, nil, fmt.Errorf("pod %s: %w", pod.Name, err)
	}
	listening := slices.ContainsFunc(corefile.Endpoints(blocks), func(e corefile.Endpoint) bool {
		return !e.Local && e.Port == port && e.Path == path
	})
	if !listening {
		return 0, nil, fmt.Errorf("pod %s: %w", pod.Name, errors.New("connection refused"))
	}
	body := "OK"
	if path == "/metrics" {
		body = s.metricsText(pod.Name)
	}
	return http.StatusOK, io.NopCloser(strings.NewReader(body)), nil
}

// metricsText must be called with the lock held.
func (s *Store) metricsText(pod string) string {
	var b strings.Builder
	if t := s.traffic[pod]; t != nil {
		for _, name := range slices.Sorted(maps.Keys(t.metrics)) {
			fmt.Fprintf(&b, "%s %g\n", name, t.metrics[name])
		}
	}
	return b.String()
}
