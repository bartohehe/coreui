// Package traffic turns the query log and the metrics of the CoreDNS pods
// into what the panel shows live: single queries and rates per minute.
package traffic

import (
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Query is one line of the CoreDNS query log.
type Query struct {
	// ID grows with every query this panel process has read.
	ID   uint64    `json:"id"`
	Time time.Time `json:"time"`
	Pod  string    `json:"pod"`
	// Client is the address the query came from, without the port.
	Client string `json:"client"`
	// Name has no trailing dot, except for the root itself.
	Name  string `json:"name"`
	Type  string `json:"type"`
	Proto string `json:"proto"`
	Rcode string `json:"rcode"`
	// Authoritative is the aa flag.
	Authoritative bool    `json:"authoritative"`
	Milliseconds  float64 `json:"milliseconds"`
	Source        Source  `json:"source"`
	// Guessed means the log does not name the upstream, so Source was
	// worked out from how long the answer took.
	Guessed bool `json:"guessed"`
	// Live is false for lines from before the panel was listening.
	Live bool `json:"live"`
}

// Source says where an answer came from.
type Source string

// The values of Source.
const (
	SourceLocal    Source = "local"    // a zone, the hosts file, or an error CoreDNS made itself
	SourceCache    Source = "cache"    // an upstream answer kept in the cache
	SourceUpstream Source = "upstream" // the forward plugin asked another server
)

// logLine matches the {common} format of the log plugin, which is
//
//	{remote}:{port} - {>id} "{type} {class} {name} {proto} {size} {>do} {>bufsize}" {rcode} {>rflags} {rsize} {duration}
//
// followed by the quoted opcode of the {combined} format and by the value
// of {/forward/upstream}, both optional.
var logLine = regexp.MustCompile(`^\[INFO\] (\S+):\d+ - \d+ "(\S+) \S+ (\S+) (\S+) \d+ \S+ \S+" (\S+) (\S+) \S+ ([0-9.]+)s(?: "\d+")?(?: (\S+))?$`)

// ParseLine reads one log line. ok is false for everything that is not a
// query, such as errors and start messages. hasMetadata tells whether the
// Corefile enables the metadata plugin.
func ParseLine(line string, hasMetadata bool) (q Query, ok bool) {
	m := logLine.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return Query{}, false
	}
	seconds, err := strconv.ParseFloat(m[7], 64)
	if err != nil {
		return Query{}, false
	}
	q = Query{
		Client:       strings.Trim(m[1], "[]"), // IPv6 addresses are in brackets
		Type:         m[2],
		Name:         strings.TrimSuffix(m[3], "."),
		Proto:        m[4],
		Rcode:        m[5],
		Milliseconds: seconds * 1000,
	}
	if q.Name == "" {
		q.Name = "."
	}
	for f := range strings.SplitSeq(m[6], ",") {
		q.Authoritative = q.Authoritative || f == "aa"
	}
	q.Source, q.Guessed = source(q, m[8], hasMetadata)
	return q, true
}

// guessLimit separates the cache from an upstream when the log does not
// name the upstream. A cached answer takes microseconds, another server
// practically never less than this.
const guessLimit = 1.0 // milliseconds

// source decides where the answer came from. upstream is the value of
// {/forward/upstream}: an address, "-" when forward was not used, or ""
// when the log format does not have it. Without the metadata plugin CoreDNS
// always writes "-", so hasMetadata says whether that can be trusted.
//
// An authoritative answer counts as local even when the cache kept it: the
// log looks the same in both cases.
func source(q Query, upstream string, hasMetadata bool) (s Source, guessed bool) {
	if _, err := netip.ParseAddrPort(upstream); err == nil {
		return SourceUpstream, false
	}
	if q.Authoritative {
		return SourceLocal, false
	}
	known := upstream == "-" && hasMetadata
	if !known && q.Milliseconds >= guessLimit {
		return SourceUpstream, true
	}
	if q.Rcode == "SERVFAIL" || q.Rcode == "REFUSED" {
		return SourceLocal, !known
	}
	return SourceCache, !known
}

// splitTime cuts off the timestamp Kubernetes puts in front of each line.
func splitTime(line string) (time.Time, string, bool) {
	stamp, rest, _ := strings.Cut(line, " ")
	t, err := time.Parse(time.RFC3339Nano, stamp)
	return t, rest, err == nil
}
