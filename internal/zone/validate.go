package zone

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/miekg/dns"
)

// Problem says why a record cannot be saved. The frontend has the matching
// texts and the same rules; testdata/validation.json keeps both in step.
type Problem string

// The kinds of Problem.
const (
	ProblemName         Problem = "name"          // bad characters or too long
	ProblemType         Problem = "type"          // not an editable type
	ProblemValue        Problem = "value"         // value does not fit the type
	ProblemTTL          Problem = "ttl"           // out of range
	ProblemCNAMEApex    Problem = "cname_apex"    // CNAME on the zone itself
	ProblemCNAMEExists  Problem = "cname_exists"  // the name already is an alias
	ProblemOtherRecords Problem = "other_records" // CNAME next to other records
	ProblemDuplicate    Problem = "duplicate"     // the same record twice
)

// Invalid is the error for a record set that breaks a rule.
type Invalid struct {
	// Index of the offending record.
	Index   int     `json:"index"`
	Problem Problem `json:"problem"`
}

func (e *Invalid) Error() string { return "invalid record: " + string(e.Problem) }

const label = `[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?`

// The name is relative, and only the first label may be a wildcard.
var namePattern = regexp.MustCompile(`^(@|\*|(\*\.)?` + label + `(\.` + label + `)*)$`)

// maxTTL is the limit from RFC 2181, section 8.
const maxTTL = 1<<31 - 1

// SetRecords replaces the editable records after checking them. It returns
// *Invalid when a record breaks a rule, and then leaves the zone unchanged.
func (z *Zone) SetRecords(records []Record) error {
	// Seen per name: record types, and complete records for duplicates.
	types := map[string][]string{}
	seen := map[string]bool{}
	for _, rr := range z.Preserved {
		// DNSSEC records are the one kind allowed next to a CNAME.
		if t := rr.Header().Rrtype; t == dns.TypeRRSIG || t == dns.TypeNSEC {
			continue
		}
		name := z.relative(dns.CanonicalName(rr.Header().Name))
		types[name] = append(types[name], dns.TypeToString[rr.Header().Rrtype])
	}

	for i, rec := range records {
		if p := z.check(rec); p != "" {
			return &Invalid{i, p}
		}
		rr, err := z.toRR(rec)
		if err != nil {
			return &Invalid{i, ProblemValue}
		}
		// Compare parsed data, so that "gw" and "gw.home.arpa." count as the
		// same target. The TTL does not make a record different.
		rr.Header().Ttl = 0
		key := strings.ToLower(rr.String())
		if rec.Type == "TXT" {
			key = rr.String() // text is case-sensitive
		}

		others := types[rec.Name]
		switch {
		case seen[key]:
			return &Invalid{i, ProblemDuplicate}
		case rec.Type == "CNAME" && len(others) > 0:
			return &Invalid{i, ProblemOtherRecords}
		case rec.Type != "CNAME" && slices.Contains(others, "CNAME"):
			return &Invalid{i, ProblemCNAMEExists}
		}
		seen[key] = true
		types[rec.Name] = append(others, rec.Type)
	}
	z.Records = records
	return nil
}

// check applies the rules that concern a single record.
func (z *Zone) check(rec Record) Problem {
	full := rec.Name + "." + z.Origin
	if rec.Name == "@" {
		full = z.Origin
	}
	if _, ok := dns.IsDomainName(full); !ok || !namePattern.MatchString(rec.Name) {
		return ProblemName
	}
	if !slices.Contains(Types, rec.Type) {
		return ProblemType
	}
	if rec.TTL != nil && *rec.TTL > maxTTL {
		return ProblemTTL
	}
	if rec.Type == "CNAME" && rec.Name == "@" {
		return ProblemCNAMEApex
	}
	if !validValue(rec.Type, rec.Value) {
		return ProblemValue
	}
	return ""
}

var (
	hostPattern = `(@|\.|` + `[A-Za-z0-9_]([A-Za-z0-9_-]*[A-Za-z0-9_])?(\.[A-Za-z0-9_]([A-Za-z0-9_-]*[A-Za-z0-9_])?)*\.?)`

	valuePatterns = map[string]*regexp.Regexp{
		"CNAME": regexp.MustCompile(`^` + hostPattern + `$`),
		"NS":    regexp.MustCompile(`^` + hostPattern + `$`),
		"MX":    regexp.MustCompile(`^\d{1,5} ` + hostPattern + `$`),
		"SRV":   regexp.MustCompile(`^\d{1,5} \d{1,5} \d{1,5} ` + hostPattern + `$`),
		// One or more quoted strings of at most 255 characters. Without
		// quotes, every word would silently become a string of its own.
		"TXT": regexp.MustCompile(`^"([^"\\]|\\.){0,255}"( "([^"\\]|\\.){0,255}")*$`),
	}
)

func validValue(typ, value string) bool {
	switch typ {
	case "A", "AAAA":
		addr, err := netip.ParseAddr(value)
		return err == nil && addr.Zone() == "" && addr.Is4() == (typ == "A")
	default:
		if !valuePatterns[typ].MatchString(value) {
			return false
		}
	}
	if typ == "MX" || typ == "SRV" {
		for _, n := range strings.Fields(value)[:strings.Count(value, " ")] {
			if len(n) == 5 && n > "65535" { // same length, so text order works
				return false
			}
		}
	}
	return true
}
