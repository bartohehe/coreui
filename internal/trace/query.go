package trace

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/miekg/dns"
)

// Response is what the real server answered.
type Response struct {
	Server string `json:"server"`
	Rcode  string `json:"rcode"`
	// Flags are the header flags as dig prints them, e.g. ["qr", "aa", "rd"].
	Flags      []string `json:"flags"`
	Answer     []string `json:"answer"`
	Authority  []string `json:"authority"`
	Additional []string `json:"additional"`
	// Milliseconds is the round trip time.
	Milliseconds float64 `json:"milliseconds"`
	// TCP is true when the UDP answer was truncated and the query repeated
	// over TCP.
	TCP bool `json:"tcp"`

	msg *dns.Msg
}

// QueryTimeout is how long one query may take.
const QueryTimeout = 2 * time.Second

// Query asks the DNS server at addr (host:port) the way dig does: one
// recursive query without EDNS.
func Query(ctx context.Context, addr, name, qtype string) (*Response, error) {
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), dns.StringToType[qtype])

	c := &dns.Client{Timeout: QueryTimeout}
	in, rtt, err := c.ExchangeContext(ctx, m, addr)
	tcp := false
	if err == nil && in.Truncated {
		c.Net, tcp = "tcp", true
		in, rtt, err = c.ExchangeContext(ctx, m, addr)
	}
	if err != nil {
		return nil, err
	}
	return newResponse(addr, in, rtt, tcp), nil
}

func newResponse(addr string, in *dns.Msg, rtt time.Duration, tcp bool) *Response {
	var flags []string
	for _, f := range []struct {
		on   bool
		name string
	}{
		{in.Response, "qr"}, {in.Authoritative, "aa"}, {in.Truncated, "tc"},
		{in.RecursionDesired, "rd"}, {in.RecursionAvailable, "ra"},
		{in.AuthenticatedData, "ad"}, {in.CheckingDisabled, "cd"},
	} {
		if f.on {
			flags = append(flags, f.name)
		}
	}
	extra := slices.DeleteFunc(slices.Clone(in.Extra), func(rr dns.RR) bool { return rr.Header().Rrtype == dns.TypeOPT })
	return &Response{
		Server:       addr,
		Rcode:        rcodeName(in.Rcode),
		Flags:        flags,
		Answer:       texts(in.Answer),
		Authority:    texts(in.Ns),
		Additional:   texts(extra),
		Milliseconds: float64(rtt) / float64(time.Millisecond),
		TCP:          tcp,
		msg:          in,
	}
}

func rcodeName(rcode int) string {
	if s, ok := dns.RcodeToString[rcode]; ok {
		return s
	}
	return "RCODE" + strconv.Itoa(rcode)
}
