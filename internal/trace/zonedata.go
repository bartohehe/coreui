package trace

import (
	"errors"
	"strings"

	"github.com/miekg/dns"
)

// zoneData is a zone file loaded the way the file plugin keeps it: the SOA
// and NS records of the apex apart from all other records.
type zoneData struct {
	origin string // lowercase, with the trailing dot
	soa    *dns.SOA
	ns     []dns.RR
	// names maps an owner name (lowercase, trailing dot) to its records.
	names map[string][]dns.RR
}

// lookupResult mirrors file.Result in CoreDNS.
type lookupResult int

const (
	resultSuccess lookupResult = iota
	resultNameError
	resultDelegation
	resultNoData
	resultServerFailure
)

// lookup is what the file plugin answers for one zone.
type lookup struct {
	answer, ns, extra []dns.RR
	result            lookupResult
	// external is set when a CNAME leads to a name the zone does not have.
	// CoreDNS then asks itself about that name and adds what it gets.
	external string
	// wildcard is the owner name of the wildcard that produced the answer.
	wildcard string
}

func loadZone(origin, text string) (*zoneData, error) {
	z := &zoneData{origin: dns.CanonicalName(origin), names: map[string][]dns.RR{}}
	zp := dns.NewZoneParser(strings.NewReader(text), z.origin, "")
	zp.SetIncludeAllowed(false)
	for rr, ok := zp.Next(); ok; rr, ok = zp.Next() {
		h := rr.Header()
		h.Name = dns.CanonicalName(h.Name)
		if !dns.IsSubDomain(z.origin, h.Name) {
			// CoreDNS refuses to load such a zone; the zone package reports it
			// when the file is edited, so here it is enough to skip it.
			continue
		}
		switch {
		case h.Rrtype == dns.TypeSOA && h.Name == z.origin:
			z.soa = rr.(*dns.SOA)
		case h.Rrtype == dns.TypeNS && h.Name == z.origin:
			z.ns = append(z.ns, rr)
		default:
			z.names[h.Name] = append(z.names[h.Name], rr)
		}
	}
	if err := zp.Err(); err != nil {
		return nil, err
	}
	if z.soa == nil {
		return nil, errors.New("the zone has no SOA record")
	}
	return z, nil
}

func (z *zoneData) contains(name string) bool { return dns.IsSubDomain(z.origin, name) }

// typed returns the records of one type at a name.
func (z *zoneData) typed(name string, qtype uint16) []dns.RR {
	var out []dns.RR
	for _, rr := range z.names[name] {
		if rr.Header().Rrtype == qtype {
			out = append(out, rr)
		}
	}
	return out
}

// hasDescendant reports whether some name lies strictly below name. Such a
// name without records of its own is an "empty non-terminal".
func (z *zoneData) hasDescendant(name string) bool {
	for n := range z.names {
		if n != name && dns.IsSubDomain(name, n) {
			return true
		}
	}
	return false
}

// lookup follows Zone.Lookup in plugin/file/lookup.go of CoreDNS 1.15.0,
// without DNSSEC and DNAME.
func (z *zoneData) lookup(qname string, qtype uint16) lookup {
	soa := []dns.RR{z.soa}
	if qname == z.origin {
		switch qtype {
		case dns.TypeSOA:
			return lookup{answer: soa, ns: z.ns, result: resultSuccess}
		case dns.TypeNS:
			return lookup{answer: z.ns, extra: z.addresses(z.ns), result: resultSuccess}
		}
	}

	// Walk from the apex down to qname. A name with NS records on the way
	// is a delegation; a missing name may be covered by a wildcard.
	var wildcard string
	found := false
	for _, name := range below(z.origin, qname) {
		if _, ok := z.names[name]; !ok {
			found = false
			parent := name[strings.IndexByte(name, '.')+1:]
			if w := "*." + parent; z.names[w] != nil || z.hasDescendant(w) {
				wildcard = w
			}
			continue
		}
		found = true
		if ns := z.typed(name, dns.TypeNS); ns != nil && !(qtype == dns.TypeDS && name == qname) {
			return lookup{ns: ns, extra: z.addresses(ns), result: resultDelegation}
		}
	}
	if qname == z.origin {
		found = z.names[qname] != nil
	}

	if found {
		if cname := z.typed(qname, dns.TypeCNAME); cname != nil && qtype != dns.TypeCNAME {
			return z.chase(cname, qtype)
		}
		rrs := z.typed(qname, qtype)
		if rrs == nil {
			return lookup{ns: soa, result: resultNoData}
		}
		return lookup{answer: rrs, ns: z.ns, extra: z.additional(rrs), result: resultSuccess}
	}

	if wildcard != "" && !z.closerEmptyNonTerminal(qname, wildcard) {
		if z.names[wildcard] == nil {
			return lookup{ns: soa, result: resultNoData}
		}
		if cname := z.synthesize(wildcard, qname, dns.TypeCNAME); cname != nil && qtype != dns.TypeCNAME {
			l := z.chase(cname, qtype)
			l.wildcard = wildcard
			return l
		}
		rrs := z.synthesize(wildcard, qname, qtype)
		if rrs == nil {
			return lookup{ns: soa, result: resultNoData, wildcard: wildcard}
		}
		return lookup{answer: rrs, ns: z.ns, extra: z.additional(rrs), result: resultSuccess, wildcard: wildcard}
	}

	// A name with names below it exists, even without records of its own.
	if z.hasDescendant(qname) {
		return lookup{ns: soa, result: resultSuccess}
	}
	return lookup{ns: soa, result: resultNameError}
}

// chase follows a CNAME chain inside the zone, like Zone.externalLookup.
func (z *zoneData) chase(cname []dns.RR, qtype uint16) lookup {
	answer := append([]dns.RR(nil), cname...)
	for range 9 {
		target := dns.CanonicalName(answer[len(answer)-1].(*dns.CNAME).Target)
		if ns, ok := z.delegationAbove(target); ok {
			return lookup{answer: answer, ns: ns, extra: z.addresses(ns), result: resultDelegation}
		}
		_, known := z.names[target]
		if !known || qtype == dns.TypeNS || (qtype == dns.TypeSOA && target == z.origin) {
			return lookup{answer: answer, external: target}
		}
		next := z.typed(target, dns.TypeCNAME)
		if next == nil {
			answer = append(answer, z.typed(target, qtype)...)
			return lookup{answer: answer, ns: z.ns, extra: z.additional(answer), result: resultSuccess}
		}
		if dns.CanonicalName(next[0].(*dns.CNAME).Target) == target {
			return lookup{result: resultServerFailure}
		}
		answer = append(answer, next...)
	}
	return lookup{answer: answer, ns: z.ns, result: resultSuccess}
}

// delegationAbove finds NS records at target or a name between it and the
// apex.
func (z *zoneData) delegationAbove(target string) ([]dns.RR, bool) {
	if !z.contains(target) {
		return nil, false
	}
	for _, name := range below(z.origin, target) {
		if ns := z.typed(name, dns.TypeNS); ns != nil {
			return ns, true
		}
	}
	return nil, false
}

// closerEmptyNonTerminal reports whether a name between the wildcard's parent
// and qname has names below it. That name is then the closest encloser and
// the wildcard does not apply (RFC 4592).
func (z *zoneData) closerEmptyNonTerminal(qname, wildcard string) bool {
	parent := wildcard[2:]
	for _, name := range below(parent, qname) {
		if name != qname && z.hasDescendant(name) {
			return true
		}
	}
	return false
}

// synthesize returns the wildcard's records of one type as if they belonged
// to qname.
func (z *zoneData) synthesize(wildcard, qname string, qtype uint16) []dns.RR {
	var out []dns.RR
	for _, rr := range z.typed(wildcard, qtype) {
		c := dns.Copy(rr)
		c.Header().Name = qname
		out = append(out, c)
	}
	return out
}

// additional adds the addresses of MX, SRV, SVCB and HTTPS targets in the
// zone, like Zone.additionalProcessing.
func (z *zoneData) additional(answer []dns.RR) []dns.RR {
	var targets []dns.RR
	for _, rr := range answer {
		var name string
		switch x := rr.(type) {
		case *dns.SRV:
			name = x.Target
		case *dns.MX:
			name = x.Mx
		case *dns.SVCB:
			name = x.Target
		case *dns.HTTPS:
			name = x.Target
		}
		if name != "" {
			targets = append(targets, &dns.NS{Ns: name})
		}
	}
	return z.addresses(targets)
}

// addresses returns the A and AAAA records of the targets of NS records
// (or of anything else put into the Ns field), each name once.
func (z *zoneData) addresses(rrs []dns.RR) []dns.RR {
	var out []dns.RR
	seen := map[string]bool{}
	for _, rr := range rrs {
		ns, ok := rr.(*dns.NS)
		if !ok {
			continue
		}
		name := dns.CanonicalName(ns.Ns)
		if seen[name] || !z.contains(name) {
			continue
		}
		seen[name] = true
		out = append(out, z.typed(name, dns.TypeA)...)
		out = append(out, z.typed(name, dns.TypeAAAA)...)
	}
	return out
}

// below lists the names from just under parent down to name, for example
// below("arpa.", "a.home.arpa.") is ["home.arpa.", "a.home.arpa."]. It is
// empty when name is parent or lies outside it.
func below(parent, name string) []string {
	if name == parent || !dns.IsSubDomain(parent, name) {
		return nil
	}
	labels := dns.SplitDomainName(name)
	depth := dns.CountLabel(name) - dns.CountLabel(parent)
	out := make([]string, 0, depth)
	for i := depth - 1; i >= 0; i-- {
		out = append(out, dns.Fqdn(strings.Join(labels[i:], ".")))
	}
	return out
}
