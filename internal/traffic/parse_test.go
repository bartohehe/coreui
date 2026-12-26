package traffic

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseLine(t *testing.T) {
	const query = `[INFO] 192.168.1.20:51234 - 4242 "A IN router.home.arpa. udp 34 false 512" `
	tests := []struct {
		name, line string
		want       Query
	}{
		{
			"authoritative answer", query + `NOERROR qr,aa,rd 66 0.000151s -`,
			Query{Client: "192.168.1.20", Name: "router.home.arpa", Type: "A", Proto: "udp", Rcode: "NOERROR", Authoritative: true, Milliseconds: 0.151, Source: SourceLocal},
		},
		{
			"upstream named in the log", `[INFO] 192.168.1.21:5353 - 1 "AAAA IN example.com. tcp 40 true 1232" NOERROR qr,rd,ra 90 0.0123s 192.168.1.1:53`,
			Query{Client: "192.168.1.21", Name: "example.com", Type: "AAAA", Proto: "tcp", Rcode: "NOERROR", Milliseconds: 12.3, Source: SourceUpstream},
		},
		{
			"an upstream may be authoritative and fast", query + `NOERROR qr,aa,rd,ra 90 0.0002s [fd00::1]:53`,
			Query{Client: "192.168.1.20", Name: "router.home.arpa", Type: "A", Proto: "udp", Rcode: "NOERROR", Authoritative: true, Milliseconds: 0.2, Source: SourceUpstream},
		},
		{
			"cache, because forward was not used", query + `NOERROR qr,rd,ra 90 0.005s -`,
			Query{Client: "192.168.1.20", Name: "router.home.arpa", Type: "A", Proto: "udp", Rcode: "NOERROR", Milliseconds: 5, Source: SourceCache},
		},
		{
			"default format, fast: probably the cache", query + `NOERROR qr,rd,ra 90 0.00004s`,
			Query{Client: "192.168.1.20", Name: "router.home.arpa", Type: "A", Proto: "udp", Rcode: "NOERROR", Milliseconds: 0.04, Source: SourceCache, Guessed: true},
		},
		{
			"default format, slow: probably the upstream", query + `NXDOMAIN qr,rd,ra 90 0.018s`,
			Query{Client: "192.168.1.20", Name: "router.home.arpa", Type: "A", Proto: "udp", Rcode: "NXDOMAIN", Milliseconds: 18, Source: SourceUpstream, Guessed: true},
		},
		{
			"failure CoreDNS made itself", query + `SERVFAIL qr,rd 34 0.0001s -`,
			Query{Client: "192.168.1.20", Name: "router.home.arpa", Type: "A", Proto: "udp", Rcode: "SERVFAIL", Milliseconds: 0.1, Source: SourceLocal},
		},
		{
			"combined format, IPv6 client, root, no flags", `[INFO] [fe80::1%eth0]:40000 - 7 "NS IN . udp 17 false 512" NOERROR - 0 0.002s "0" -`,
			Query{Client: "fe80::1%eth0", Name: ".", Type: "NS", Proto: "udp", Rcode: "NOERROR", Milliseconds: 2, Source: SourceCache},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseLine(tt.line, true)
			got.Milliseconds = float64(int(got.Milliseconds*1e6+0.5)) / 1e6
			if !ok || got != tt.want {
				t.Errorf("ok = %v\n got %+v\nwant %+v", ok, got, tt.want)
			}
		})
	}
}

func TestParseLineSkipsOtherLines(t *testing.T) {
	for _, line := range []string{
		"",
		"CoreDNS-1.15.0",
		`[INFO] plugin/reload: Running configuration SHA512 = 1b2c`,
		`[ERROR] plugin/errors: 2 example.com. A: read udp 10.0.0.1:1->192.168.1.1:53: i/o timeout`,
		`[INFO] 192.168.1.20:51234 - 4242 "A IN router.home.arpa. udp 34 false 512" - - 0 -`,
	} {
		if q, ok := ParseLine(line, true); ok {
			t.Errorf("%q gave %+v", line, q)
		}
	}
}

// Without the metadata plugin the log says "-" even for forwarded queries.
func TestParseLineWithoutMetadata(t *testing.T) {
	q, ok := ParseLine(`[INFO] 192.168.1.20:51234 - 1 "A IN example.com. udp 34 false 512" NOERROR qr,rd,ra 66 0.02s -`, false)
	if !ok || q.Source != SourceUpstream || !q.Guessed {
		t.Errorf("ok = %v, %+v", ok, q)
	}
}

const metricsText = `# HELP coredns_dns_requests_total Counter of DNS requests made per zone, protocol and family.
# TYPE coredns_dns_requests_total counter
coredns_dns_requests_total{family="1",proto="udp",server="dns://:53",type="A",view="",zone="."} 10
coredns_dns_requests_total{family="1",proto="tcp",server="dns://:53",type="A",view="",zone="home.arpa."} 5
coredns_dns_responses_total{plugin="file",rcode="NOERROR",server="dns://:53",view="",zone="a\"},b"} 12 1766700000000
coredns_dns_responses_total{plugin="",rcode="NXDOMAIN",server="dns://:53",view="",zone="."} 3
coredns_cache_hits_total{server="dns://:53",type="success",view="",zones="."} 6
coredns_cache_hits_total{server="dns://:53",type="denial",view="",zones="."} 1
coredns_cache_misses_total{server="dns://:53",view="",zones="."} 3
coredns_proxy_request_duration_seconds_bucket{proxy_name="forward",rcode="NOERROR",to="192.168.1.1:53",le="+Inf"} 4
coredns_proxy_request_duration_seconds_sum{proxy_name="forward",rcode="NOERROR",to="192.168.1.1:53"} 0.08
coredns_proxy_request_duration_seconds_count{proxy_name="forward",rcode="NOERROR",to="192.168.1.1:53"} 4
coredns_proxy_request_duration_seconds_count{proxy_name="grpc",rcode="NOERROR",to="192.168.1.2:53"} 9
go_goroutines 21
coredns_broken{x=1} 5
`

func TestReadCounters(t *testing.T) {
	c, err := readCounters(strings.NewReader(metricsText))
	if err != nil {
		t.Fatal(err)
	}
	if c.requests != 15 || c.cacheHits != 7 || c.cacheMisses != 3 || c.upstream != 4 || c.upstreamSecond != 0.08 {
		t.Errorf("counters = %+v", c)
	}
	if want := map[string]float64{"NOERROR": 12, "NXDOMAIN": 3}; !maps.Equal(c.rcodes, want) {
		t.Errorf("rcodes = %v, want %v", c.rcodes, want)
	}

	old, _ := readCounters(strings.NewReader("coredns_forward_request_duration_seconds_sum{to=\"1.1.1.1:53\"} 2\n" +
		"coredns_forward_request_duration_seconds_count{to=\"1.1.1.1:53\"} 8\n"))
	if old.upstream != 8 || old.upstreamSecond != 2 {
		t.Errorf("old metric names: %+v", old)
	}
}

func TestRates(t *testing.T) {
	start := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	at := func(sec int, requests, hits, misses, upstream, seconds float64) (time.Time, counters) {
		return start.Add(time.Duration(sec) * time.Second), counters{
			requests: requests, cacheHits: hits, cacheMisses: misses, upstream: upstream, upstreamSecond: seconds,
			rcodes: map[string]float64{"NOERROR": requests},
		}
	}
	var a series
	a = a.add(at(0, 1000, 0, 0, 0, 0))
	if r := rates(map[string]series{"a": a}); r != nil {
		t.Errorf("one sample gives no rate, got %+v", r)
	}
	a = a.add(at(30, 1010, 3, 1, 2, 0.05))
	r := rates(map[string]series{"a": a})
	if r.Requests != 20 || *r.CacheHits != 0.75 || r.Upstream != 4 || *r.UpstreamMs != 25 || r.Rcodes["NOERROR"] != 20 {
		t.Errorf("half a minute is scaled up: %+v", r)
	}

	// Two minutes later only the last minute counts.
	for sec := 35; sec <= 150; sec += 5 {
		a = a.add(at(sec, 1010, 3, 1, 2, 0.05))
	}
	r = rates(map[string]series{"a": a})
	if r.Requests != 0 || r.CacheHits != nil || r.UpstreamMs != nil || len(a) != 13 {
		t.Errorf("quiet minute: %+v, %d samples", r, len(a))
	}

	// A restarted container must not give negative numbers.
	a = a.add(at(155, 4, 0, 0, 0, 0))
	if len(a) != 1 {
		t.Errorf("history after a restart has %d samples, want 1", len(a))
	}
}

func TestReadSetup(t *testing.T) {
	s, err := readSetup(`home.arpa:53 {
    log
    prometheus
    forward sub.home.arpa 10.0.0.1
}
.:53 {
    prometheus :9253
    forward . 1.1.1.1:53 9.9.9.9 tls://8.8.8.8
}
`)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.noLog, []string{".:53"}) || len(s.noMetrics) != 0 || s.metricsPort != "9253" || !s.metricsLocal {
		t.Errorf("setup = %+v", s)
	}
	if want := []string{"1.1.1.1", "9.9.9.9", "tls://8.8.8.8"}; !slices.Equal(s.upstreams, want) {
		t.Errorf("upstreams = %v, want %v", s.upstreams, want)
	}
}
