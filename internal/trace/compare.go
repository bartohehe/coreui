package trace

import (
	"slices"
	"strings"

	"github.com/miekg/dns"
)

// Comparison says where the real response differs from the prediction.
type Comparison struct {
	// Same is true when the rcode, the aa flag and the answer section match.
	Same bool `json:"same"`
	// Rcode and Authoritative are nil when they match or cannot be compared.
	Rcode         *Diff `json:"rcode"`
	Authoritative *Diff `json:"authoritative"`
	// Missing are predicted answer records the server did not send, Extra
	// the records it sent beyond the prediction. TTLs do not count.
	Missing []string `json:"missing"`
	Extra   []string `json:"extra"`
	Cache   Cache    `json:"cache"`
	// Age is how many seconds the cache has held the response, for CacheHit.
	Age uint32 `json:"age"`
}

// Diff is one value that differs.
type Diff struct {
	Predicted string `json:"predicted"`
	Actual    string `json:"actual"`
}

// Cache says whether the response came from the cache plugin.
type Cache string

// The values of Cache.
const (
	CacheNone    Cache = "none"    // no cache plugin on the way
	CacheHit     Cache = "hit"     // the TTL is lower than a fresh answer has
	CacheMiss    Cache = "miss"    // the TTL is that of a fresh answer
	CacheUnknown Cache = "unknown" // nothing to tell it by
)

// Compare puts the prediction next to the real response.
func Compare(p Prediction, r *Response) Comparison {
	c := Comparison{Missing: []string{}, Extra: []string{}, Cache: cacheState(p, r)}
	if c.Cache == CacheHit {
		c.Age = p.FreshTTL - lowestTTL(r.msg)
	}
	if p.Rcode != "" && p.Rcode != r.Rcode {
		c.Rcode = &Diff{Predicted: p.Rcode, Actual: r.Rcode}
	}
	if p.Kind != KindRefused && p.Authoritative != r.msg.Authoritative {
		c.Authoritative = &Diff{Predicted: yesNo(p.Authoritative), Actual: yesNo(r.msg.Authoritative)}
	}
	if p.Kind != KindForward {
		predicted, actual := keys(p.rrs.answer), keys(r.msg.Answer)
		for _, k := range predicted {
			if !slices.Contains(actual, k) {
				c.Missing = append(c.Missing, k)
			}
		}
		if !p.Partial {
			for _, k := range actual {
				if !slices.Contains(predicted, k) {
					c.Extra = append(c.Extra, k)
				}
			}
		}
	}
	c.Same = c.Rcode == nil && c.Authoritative == nil && len(c.Missing)+len(c.Extra) == 0
	return c
}

func cacheState(p Prediction, r *Response) Cache {
	switch {
	case p.Cache == 0:
		return CacheNone
	case p.FreshTTL == 0 || len(r.msg.Answer)+len(r.msg.Ns) == 0:
		return CacheUnknown
	}
	switch low := lowestTTL(r.msg); {
	case low < p.FreshTTL:
		return CacheHit
	case low == p.FreshTTL:
		// Or a hit less than a second old, which looks the same.
		return CacheMiss
	default:
		return CacheUnknown
	}
}

// lowestTTL looks at the answer and authority sections, which the cache
// counts down together.
func lowestTTL(m *dns.Msg) uint32 {
	low := ^uint32(0)
	for _, rr := range append(slices.Clone(m.Answer), m.Ns...) {
		low = min(low, rr.Header().Ttl)
	}
	return low
}

// keys writes records without TTL and with lowercase owner names, so that
// they can be compared as text: "a.home.arpa. IN A 192.168.1.2".
func keys(rrs []dns.RR) []string {
	out := make([]string, 0, len(rrs))
	for _, rr := range rrs {
		c := dns.Copy(rr)
		c.Header().Name = strings.ToLower(c.Header().Name)
		f := strings.Fields(c.String())
		out = append(out, strings.Join(slices.Delete(f, 1, 2), " ")) // f[1] is the TTL
	}
	return out
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
