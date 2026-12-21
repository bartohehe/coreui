// Package zone reads and writes DNS zone files (RFC 1035 master files).
package zone

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/miekg/dns"
)

// Record is one record the panel can edit.
type Record struct {
	// Name is relative to the zone; "@" is the zone itself.
	Name string `json:"name"`
	Type string `json:"type"`
	// Value is the data as in a zone file. Host names inside the zone are
	// relative, all others end with a dot.
	Value string `json:"value"`
	// TTL is nil when the zone's default applies. A pointer, because 0 is a
	// valid TTL ("do not cache").
	TTL *uint32 `json:"ttl"`
}

// Zone is a parsed zone file.
type Zone struct {
	// Origin is the zone name with a trailing dot, as the dns package wants.
	Origin     string
	DefaultTTL uint32
	SOA        *dns.SOA
	// Records are the editable ones, in file order.
	Records []Record
	// Preserved are records of types the panel does not edit. They go back
	// to the file unchanged.
	Preserved []dns.RR
	// Losses names what a save drops because the parser does not keep it.
	Losses []Loss
}

// Loss is something in the file that saving would not write back.
type Loss string

// The kinds of Loss.
const (
	// LossComments means the file has comments.
	LossComments Loss = "comments"
	// LossGenerate means a $GENERATE line would be replaced by the records
	// it stands for.
	LossGenerate Loss = "generate"
)

// Types lists the record types the panel edits.
var Types = []string{"A", "AAAA", "CNAME", "TXT", "MX", "SRV", "NS"}

// Parse reads a zone file. origin may omit the trailing dot.
func Parse(origin, text string) (*Zone, error) {
	z := &Zone{Origin: dns.CanonicalName(origin)}

	rrs, err := readAll(z.Origin, text)
	if err != nil {
		return nil, err
	}
	for _, rr := range rrs {
		soa, ok := rr.(*dns.SOA)
		if !ok {
			continue
		}
		if dns.CanonicalName(soa.Hdr.Name) != z.Origin {
			return nil, fmt.Errorf("the SOA record is for %s, not for %s", soa.Hdr.Name, z.Origin)
		}
		if z.SOA != nil {
			return nil, errors.New("the file has more than one SOA record")
		}
		z.SOA = soa
	}
	if z.SOA == nil {
		return nil, errors.New("the file has no SOA record")
	}

	scan := scanText(text)
	z.Losses = scan.losses
	z.DefaultTTL = z.SOA.Hdr.Ttl
	if scan.ttl != "" {
		if z.DefaultTTL, err = parseTTL(scan.ttl); err != nil {
			return nil, err
		}
	}

	for _, rr := range rrs {
		if rr == dns.RR(z.SOA) {
			continue
		}
		if rec, ok := z.toRecord(rr); ok {
			z.Records = append(z.Records, rec)
		} else {
			z.Preserved = append(z.Preserved, rr)
		}
	}
	return z, nil
}

// readAll returns every record of the file. $INCLUDE is an error, which is
// the parser's default: the included file is not in the ConfigMap key.
func readAll(origin, text string) ([]dns.RR, error) {
	var out []dns.RR
	zp := dns.NewZoneParser(strings.NewReader(text), origin, "")
	for rr, ok := zp.Next(); ok; rr, ok = zp.Next() {
		out = append(out, rr)
	}
	// Next also returns false on an error, so Err has to be checked after
	// the loop.
	if err := zp.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// parseTTL converts a $TTL value such as "3600" or "1h30m". The dns package
// does not export its converter, so this parses a one-line zone with it.
func parseTTL(s string) (uint32, error) {
	rrs, err := readAll(".", "$TTL "+s+"\n. IN A 0.0.0.0\n")
	if err != nil || len(rrs) != 1 {
		return 0, fmt.Errorf("bad $TTL %q", s)
	}
	return rrs[0].Header().Ttl, nil
}

// toRecord converts rr for editing. It reports false for records the panel
// only preserves.
func (z *Zone) toRecord(rr dns.RR) (Record, bool) {
	h := rr.Header()
	typ := dns.TypeToString[h.Rrtype]
	if h.Class != dns.ClassINET || !slices.Contains(Types, typ) || !dns.IsSubDomain(z.Origin, h.Name) {
		return Record{}, false
	}
	rec := Record{Name: z.relative(strings.ToLower(h.Name)), Type: typ, Value: z.value(rr)}
	if h.Ttl != z.DefaultTTL {
		ttl := h.Ttl
		rec.TTL = &ttl
	}
	return rec, true
}

// value returns the record's data with host names relative to the zone.
func (z *Zone) value(rr dns.RR) string {
	// A copy, so that shortening the names does not change the original.
	switch v := dns.Copy(rr).(type) {
	case *dns.CNAME:
		return z.relative(v.Target)
	case *dns.NS:
		return z.relative(v.Ns)
	case *dns.MX:
		return fmt.Sprintf("%d %s", v.Preference, z.relative(v.Mx))
	case *dns.SRV:
		return fmt.Sprintf("%d %d %d %s", v.Priority, v.Weight, v.Port, z.relative(v.Target))
	default:
		// String prints the header first, then the data.
		return strings.TrimPrefix(v.String(), v.Header().String())
	}
}

// relative shortens a full name inside the zone; other names stay absolute.
func (z *Zone) relative(name string) string {
	switch {
	case strings.EqualFold(name, z.Origin):
		return "@"
	case z.Origin != "." && dns.IsSubDomain(z.Origin, name):
		return name[:len(name)-len(z.Origin)-1]
	default:
		return name
	}
}

// Render writes the zone as a zone file.
func (z *Zone) Render() (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "$ORIGIN %s\n$TTL %d\n\n", z.Origin, z.DefaultTTL)

	want := []dns.RR{z.SOA}
	z.writeLine(&b, "@", z.SOA)
	b.WriteByte('\n')
	for _, rec := range z.Records {
		rr, err := z.toRR(rec)
		if err != nil {
			return "", fmt.Errorf("record %s %s: %w", rec.Name, rec.Type, err)
		}
		want = append(want, rr)
		z.writeLine(&b, rec.Name, rr)
	}
	if len(z.Preserved) > 0 {
		b.WriteByte('\n')
	}
	for _, rr := range z.Preserved {
		want = append(want, rr)
		b.WriteString(rr.String() + "\n")
	}

	// Read the result back before anybody can save it. A file CoreDNS
	// cannot load would take the zone down at the next pod restart.
	got, err := readAll(z.Origin, b.String())
	if err != nil {
		return "", fmt.Errorf("generated zone file does not parse: %w", err)
	}
	if !slices.EqualFunc(got, want, func(a, b dns.RR) bool { return a.String() == b.String() }) {
		return "", errors.New("generated zone file does not match the records")
	}
	return b.String(), nil
}

// writeLine writes one record in aligned columns. The TTL column stays empty
// when the default applies.
func (z *Zone) writeLine(b *strings.Builder, name string, rr dns.RR) {
	h := rr.Header()
	ttl := ""
	if h.Ttl != z.DefaultTTL {
		ttl = fmt.Sprint(h.Ttl)
	}
	data := strings.TrimPrefix(rr.String(), h.String())
	fmt.Fprintf(b, "%-20s %-6s IN %-6s %s\n", name, ttl, dns.TypeToString[h.Rrtype], data)
}

// toRR converts an edited record back. The value goes through the zone file
// parser as a single line, so it cannot smuggle in additional records.
func (z *Zone) toRR(rec Record) (dns.RR, error) {
	if strings.ContainsAny(rec.Name+rec.Value, "\r\n") {
		return nil, errors.New("line break in record")
	}
	ttl := z.DefaultTTL
	if rec.TTL != nil {
		ttl = *rec.TTL
	}
	line := fmt.Sprintf("%s %d IN %s %s\n", rec.Name, ttl, rec.Type, rec.Value)
	rrs, err := readAll(z.Origin, line)
	if err != nil {
		return nil, err
	}
	if len(rrs) != 1 || dns.TypeToString[rrs[0].Header().Rrtype] != rec.Type {
		return nil, errors.New("value does not describe exactly one record")
	}
	return rrs[0], nil
}

type textScan struct {
	ttl    string // argument of the first $TTL directive
	losses []Loss
}

// scanText finds what the parser consumes without reporting: directives and
// comments.
func scanText(text string) textScan {
	var s textScan
	var comments, generate bool
	quoted := false // quoted strings may span lines
	for line := range strings.Lines(text) {
		if !quoted {
			fields := strings.Fields(line)
			if len(fields) > 0 && strings.EqualFold(fields[0], "$GENERATE") {
				generate = true
			}
			if s.ttl == "" && len(fields) > 1 && strings.EqualFold(fields[0], "$TTL") {
				s.ttl, _, _ = strings.Cut(fields[1], ";")
			}
		}
	chars:
		for i := 0; i < len(line); i++ {
			switch line[i] {
			case '\\':
				i++ // the next character is escaped
			case '"':
				quoted = !quoted
			case ';':
				if !quoted {
					comments = true
					break chars // the rest of the line is the comment
				}
			}
		}
	}
	if comments {
		s.losses = append(s.losses, LossComments)
	}
	if generate {
		s.losses = append(s.losses, LossGenerate)
	}
	return s
}
