package traffic

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"time"
)

// counters are the metrics of one pod that the panel uses. They only grow
// until the pod restarts.
type counters struct {
	requests       float64
	cacheHits      float64
	cacheMisses    float64
	upstream       float64 // queries sent to an upstream
	upstreamSecond float64 // time spent waiting for them
	rcodes         map[string]float64
}

// readCounters reads the text format of Prometheus. Many series belong to
// one number, one per server block, protocol and so on, so they are summed.
func readCounters(r io.Reader) (counters, error) {
	c := counters{rcodes: map[string]float64{}}
	// CoreDNS dropped the coredns_forward_* names in favor of
	// coredns_proxy_*. The old ones count only when the new are absent.
	var oldCount, oldSum float64
	hasNew := false

	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "coredns_") {
			continue // comments and metrics of the Go runtime
		}
		name, labels, v, ok := parseSample(line)
		if !ok {
			continue
		}
		switch name {
		case "coredns_dns_requests_total":
			c.requests += v
		case "coredns_dns_responses_total":
			c.rcodes[labels["rcode"]] += v
		case "coredns_cache_hits_total":
			c.cacheHits += v
		case "coredns_cache_misses_total":
			c.cacheMisses += v
		case "coredns_proxy_request_duration_seconds_count":
			if labels["proxy_name"] == "forward" {
				c.upstream, hasNew = c.upstream+v, true
			}
		case "coredns_proxy_request_duration_seconds_sum":
			if labels["proxy_name"] == "forward" {
				c.upstreamSecond += v
			}
		case "coredns_forward_request_duration_seconds_count":
			oldCount += v
		case "coredns_forward_request_duration_seconds_sum":
			oldSum += v
		}
	}
	if !hasNew {
		c.upstream, c.upstreamSecond = oldCount, oldSum
	}
	return c, sc.Err()
}

// parseSample splits a line such as
//
//	coredns_dns_responses_total{rcode="NOERROR",zone="."} 12
func parseSample(line string) (name string, labels map[string]string, value float64, ok bool) {
	labels = map[string]string{}
	end := strings.IndexAny(line, "{ ")
	if end < 0 {
		return "", nil, 0, false
	}
	name, rest := line[:end], line[end:]
	if rest[0] == '{' {
		rest = rest[1:]
		for {
			rest = strings.TrimLeft(rest, ", ")
			if after, closed := strings.CutPrefix(rest, "}"); closed {
				rest = after
				break
			}
			key, after, found := strings.Cut(rest, "=")
			if !found {
				return "", nil, 0, false
			}
			// The value is quoted with the escapes \\, \" and \n, which are
			// also valid in Go.
			quoted, err := strconv.QuotedPrefix(after)
			if err != nil {
				return "", nil, 0, false
			}
			labels[key], _ = strconv.Unquote(quoted)
			rest = after[len(quoted):]
		}
	}
	// A timestamp may follow the value.
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", nil, 0, false
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	return name, labels, value, err == nil
}

// Rates are numbers per minute, summed over all pods.
type Rates struct {
	Requests float64 `json:"requests"`
	// CacheHits is the share of queries the cache answered, 0 to 1. nil
	// when no query went through a cache.
	CacheHits *float64 `json:"cacheHits"`
	Upstream  float64  `json:"upstream"`
	// UpstreamMs is the mean answer time, nil without queries.
	UpstreamMs *float64           `json:"upstreamMs"`
	Rcodes     map[string]float64 `json:"rcodes"`
}

// window is how far back the rates look.
const window = time.Minute

type sample struct {
	at time.Time
	counters
}

// series are the recent samples of one pod, oldest first.
type series []sample

// add appends a sample and forgets those the window no longer needs.
func (s series) add(at time.Time, c counters) series {
	if n := len(s); n > 0 && c.requests < s[n-1].requests {
		s = nil // the container restarted and counts from zero
	}
	s = append(s, sample{at, c})
	for len(s) > 2 && at.Sub(s[1].at) >= window {
		s = s[1:]
	}
	return s
}

// rates compares the newest sample of every pod with its oldest. It returns
// nil until some pod has two samples. During the first minute the numbers
// are scaled up from a shorter time.
func rates(pods map[string]series) *Rates {
	r := Rates{Rcodes: map[string]float64{}}
	var hits, misses, seconds float64
	ready := false
	for _, s := range pods {
		if len(s) < 2 {
			continue
		}
		ready = true
		first, last := s[0], s[len(s)-1]
		perMinute := float64(time.Minute) / float64(last.at.Sub(first.at))
		r.Requests += (last.requests - first.requests) * perMinute
		r.Upstream += (last.upstream - first.upstream) * perMinute
		seconds += (last.upstreamSecond - first.upstreamSecond) * perMinute
		hits += (last.cacheHits - first.cacheHits) * perMinute
		misses += (last.cacheMisses - first.cacheMisses) * perMinute
		for rcode, v := range last.rcodes {
			if d := v - first.rcodes[rcode]; d > 0 {
				r.Rcodes[rcode] += d * perMinute
			}
		}
	}
	if !ready {
		return nil
	}
	if hits+misses > 0 {
		share := hits / (hits + misses)
		r.CacheHits = &share
	}
	if r.Upstream > 0 {
		ms := seconds / r.Upstream * 1000
		r.UpstreamMs = &ms
	}
	return &r
}
