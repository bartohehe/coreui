// Package trace predicts how CoreDNS answers a query, asks the real server
// and compares the two. The prediction follows the source of CoreDNS 1.15.0
// for the plugins a home network uses: hosts, file, cache and forward.
package trace

import (
	"errors"
	"path"
	"strconv"
	"strings"

	"github.com/miekg/dns"

	"github.com/bartohehe/coreui/internal/corefile"
	"github.com/bartohehe/coreui/internal/zone"
)

// Types are the query types the panel offers.
var Types = []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SOA", "SRV"}

// Analysis is the predicted path of one query.
type Analysis struct {
	// Name is lowercase and has no trailing dot.
	Name string `json:"name"`
	Type string `json:"type"`
	// Block is nil when no server block serves the name.
	Block      *Block     `json:"block"`
	Steps      []Step     `json:"steps"`
	Prediction Prediction `json:"prediction"`
}

// Block is the server block that gets the query.
type Block struct {
	// Label is the block's addresses as written, e.g. "home.arpa:53".
	Label string `json:"label"`
	Zone  string `json:"zone"`
	Line  int    `json:"line"`
}

// Step is one plugin of the chain and what it does with the query.
type Step struct {
	Plugin string `json:"plugin"`
	Args   string `json:"args"`
	Line   int    `json:"line"`
	State  State  `json:"state"`
	// Reason says why, as a code the frontend turns into a sentence.
	Reason string `json:"reason"`
	// Value completes the sentence: a zone, a file, an address, a TTL.
	Value string `json:"value,omitempty"`
}

// State is what a plugin does with the query.
type State string

// The states of a Step.
const (
	StatePass   State = "pass"   // hands the query to the next plugin
	StateAnswer State = "answer" // writes the response
	StateError  State = "error"  // ends the query with a failure
	StateUnsure State = "unsure" // the panel cannot tell
	StateSkip   State = "skip"   // not reached, an earlier plugin answered
)

// Kind sorts predicted responses.
type Kind string

// The kinds of Prediction.
const (
	KindAnswer   Kind = "answer"
	KindCNAME    Kind = "cname"
	KindNoData   Kind = "nodata"
	KindNXDomain Kind = "nxdomain"
	KindReferral Kind = "referral"
	KindForward  Kind = "forward"
	KindFailure  Kind = "servfail"
	KindRefused  Kind = "refused"
	KindUnknown  Kind = "unknown"
)

// Prediction is the response the analysis expects.
type Prediction struct {
	// By is the plugin that writes the response, "" when none does.
	By   string `json:"by"`
	Kind Kind   `json:"kind"`
	// Rcode is empty when it depends on another server.
	Rcode         string `json:"rcode"`
	Authoritative bool   `json:"authoritative"`
	// Certain is false when a plugin on the way is one the panel does not
	// model, or a file it needs is missing.
	Certain    bool     `json:"certain"`
	Answer     []string `json:"answer"`
	Authority  []string `json:"authority"`
	Additional []string `json:"additional"`
	// Partial means the answer goes on with records the panel cannot know:
	// a CNAME to a name another server resolves.
	Partial bool `json:"partial"`
	// Target is the name at the end of a CNAME chain.
	Target string `json:"target,omitempty"`
	// Cache is the longest time the cache plugin keeps this response, in
	// seconds. 0 means no cache on the way.
	Cache uint32 `json:"cache"`
	// FreshTTL is the TTL a response straight from the plugin carries after
	// the cache capped it. 0 means unknown. A lower TTL in the real
	// response means it came from the cache.
	FreshTTL uint32 `json:"freshTtl"`
	// Zone and Rel name the missing record for "Dodaj rekord" (NXDOMAIN in
	// a zone the panel edits).
	Zone string `json:"zone,omitempty"`
	Rel  string `json:"rel,omitempty"`

	rrs response
}

// response holds the predicted sections as records, for the comparison.
type response struct{ answer, ns, extra []dns.RR }

// Analyzer predicts queries against one saved configuration.
type Analyzer struct {
	blocks []corefile.Block
	data   map[string]string
	zones  map[string]zoneLoad
}

type zoneLoad struct {
	zone *zoneData
	err  error
}

// NewAnalyzer reads the Corefile. data is the ConfigMap with the zone and
// hosts files, keyed by file name. A Corefile CoreDNS would refuse gives an
// error of type *corefile.Problem.
func NewAnalyzer(text string, data map[string]string) (*Analyzer, error) {
	blocks, problems := corefile.Check(text)
	if len(problems) > 0 {
		return nil, &problems[0]
	}
	return &Analyzer{blocks: blocks, data: data, zones: map[string]zoneLoad{}}, nil
}

// Analyze predicts the path of a query. name may end with a dot; qtype is a
// type name such as "A".
func (a *Analyzer) Analyze(name, qtype string) Analysis {
	qname := dns.CanonicalName(name)
	t := dns.StringToType[qtype]
	res := Analysis{Name: strings.TrimSuffix(qname, "."), Type: qtype, Steps: []Step{}}
	if res.Name == "" {
		res.Name = "."
	}
	var p Prediction
	res.Block, res.Steps, p = a.run(qname, t, 0)
	res.Prediction = p
	return res
}

// run walks the chain of the block that gets qname. depth counts the
// lookups CoreDNS makes to itself while following CNAME records.
func (a *Analyzer) run(qname string, qtype uint16, depth int) (*Block, []Step, Prediction) {
	b, zoneName := a.pick(qname)
	if b == nil {
		// The server finds no zone and refuses.
		return nil, []Step{}, Prediction{Kind: KindRefused, Rcode: "REFUSED", Certain: true}
	}
	block := &Block{Label: strings.Join(b.Keys, " "), Zone: zoneName, Line: b.Line}
	w := walker{a: a, block: b, qname: qname, qtype: qtype, depth: depth, certain: true}
	chain := handlers(b.Chain())
	for i, s := range chain {
		if w.done {
			w.steps = append(w.steps, w.step(s, StateSkip, "skipped", ""))
			continue
		}
		w.last = i == len(chain)-1
		w.visit(s)
	}
	if !w.done {
		// The last plugin passed the query on and nobody was there.
		w.p = Prediction{Kind: KindFailure, Rcode: "SERVFAIL"}
	}
	w.p.Certain = w.certain
	w.finish()
	return block, w.steps, w.p
}

// pick returns the block CoreDNS chooses for qname: the longest zone among
// the blocks that listen on port 53 over plain DNS.
func (a *Analyzer) pick(qname string) (*corefile.Block, string) {
	var best *corefile.Block
	bestZone, bestLabels := "", -1
	for i := range a.blocks {
		b := &a.blocks[i]
		for j, key := range b.Keys {
			if !onPort53(key) {
				continue
			}
			z := b.Zones()[j]
			if !dns.IsSubDomain(dns.Fqdn(z), qname) {
				continue
			}
			if n := dns.CountLabel(dns.Fqdn(z)); n > bestLabels {
				best, bestZone, bestLabels = b, z, n
			}
		}
	}
	return best, bestZone
}

// onPort53 reports whether a block address takes plain DNS on port 53, where
// the Service sends queries.
func onPort53(key string) bool {
	if scheme, rest, ok := strings.Cut(key, "://"); ok {
		if scheme != "dns" {
			return false
		}
		key = rest
	}
	i := strings.LastIndexByte(key, ':')
	return i < 0 || key[i+1:] == "53"
}

// hidden plugins do nothing to a query: they only configure the server or
// run beside it. The trace leaves them out, like the mockup.
var hidden = map[string]bool{
	"root": true, "quic": true, "grpc_server": true, "https": true, "https3": true,
	"timeouts": true, "multisocket": true, "reload": true, "bind": true, "debug": true,
	"ready": true, "health": true, "pprof": true, "tls": true, "on": true, "sign": true,
	"view": true, "prometheus": true, "loop": true, "bufsize": true,
}

// passing plugins look at or log a query of class IN but never answer it.
var passing = map[string]bool{
	"metadata": true, "errors": true, "log": true, "dnstap": true, "trace": true,
	"nsid": true, "loadbalance": true, "header": true, "cancel": true, "any": true,
	"chaos": true, "geoip": true, "dynupdate": true, "proxyproto": true, "shed": true,
	"dns64": true, "minimal": true,
}

func handlers(chain []corefile.Step) []corefile.Step {
	out := chain[:0:0]
	for _, s := range chain {
		if !hidden[s.Name] {
			out = append(out, s)
		}
	}
	return out
}

// walker carries the state of one walk down a chain.
type walker struct {
	a       *Analyzer
	block   *corefile.Block
	qname   string
	qtype   uint16
	depth   int
	steps   []Step
	p       Prediction
	done    bool
	last    bool // the current plugin is the last of the chain
	certain bool
	minimal bool
	// cache settings of a cache plugin the query passed
	cachePos, cacheNeg uint32
	cacheMin           uint32
}

func (w *walker) step(s corefile.Step, state State, reason, value string) Step {
	return Step{Plugin: s.Name, Args: strings.Join(s.Args, " "), Line: s.Line, State: state, Reason: reason, Value: value}
}

func (w *walker) add(s corefile.Step, state State, reason, value string) {
	w.steps = append(w.steps, w.step(s, state, reason, value))
	if state == StateAnswer || state == StateError {
		w.done = true
	}
	if state == StateUnsure {
		w.certain = false
	}
}

func (w *walker) visit(s corefile.Step) {
	switch {
	case !s.Known:
		w.p = Prediction{By: s.Name, Kind: KindUnknown}
		w.add(s, StateError, "unknown_plugin", "")
	case s.Name == "cache":
		w.cache(s)
	case s.Name == "hosts":
		w.hosts(s)
	case s.Name == "file":
		w.file(s)
	case s.Name == "forward":
		w.forward(s)
	case s.Name == "kubernetes" || s.Name == "k8s_external" || s.Name == "template":
		w.zonePlugin(s)
	case s.Name == "minimal":
		w.minimal = true
		w.add(s, StatePass, "minimal", "")
	case passing[s.Name]:
		w.add(s, StatePass, s.Name, "")
	default:
		// rewrite, acl, auto, secondary, etcd and others: the panel does not
		// follow what they do.
		w.add(s, StateUnsure, "not_modeled", "")
	}
}

// cache applies "cache [TTL] [ZONES...]" with its success and denial options.
func (w *walker) cache(s corefile.Step) {
	pos, neg := uint32(3600), uint32(1800)
	args := s.Args
	if len(args) > 0 {
		if ttl, err := strconv.Atoi(args[0]); err == nil && ttl > 0 {
			pos, neg = uint32(ttl), uint32(ttl)
			args = args[1:]
		}
	}
	for _, o := range s.Options {
		if len(o.Args) < 2 {
			continue
		}
		ttl, err := strconv.Atoi(o.Args[1])
		if err != nil || ttl <= 0 {
			continue
		}
		switch o.Name {
		case "success":
			pos = uint32(ttl)
		case "denial":
			neg = uint32(ttl)
		}
	}
	if !w.covers(args, w.qname) {
		w.add(s, StatePass, "cache_other_zone", "")
		return
	}
	w.cachePos, w.cacheNeg, w.cacheMin = pos, neg, 5
	w.add(s, StatePass, "cache", strconv.Itoa(int(pos)))
}

// covers reports whether qname lies in one of the zones, or in the block's
// zones when the plugin names none.
func (w *walker) covers(zones []string, qname string) bool {
	if len(zones) == 0 {
		zones = w.block.Zones()
	}
	for _, z := range zones {
		if dns.IsSubDomain(dns.Fqdn(strings.ToLower(z)), qname) {
			return true
		}
	}
	return false
}

// through says whether a "fallthrough [ZONES...]" option lets qname go on.
func (w *walker) through(s corefile.Step) bool {
	for _, o := range s.Options {
		if o.Name != "fallthrough" {
			continue
		}
		if len(o.Args) == 0 {
			return true
		}
		for _, z := range o.Args {
			if dns.IsSubDomain(dns.Fqdn(strings.ToLower(z)), w.qname) {
				return true
			}
		}
	}
	return false
}

func hasOption(s corefile.Step, name string) bool {
	for _, o := range s.Options {
		if o.Name == name {
			return true
		}
	}
	return false
}

// hosts follows Hosts.ServeDNS: "hosts [FILE [ZONES...]]".
func (w *walker) hosts(s corefile.Step) {
	file := "/etc/hosts"
	var zones []string
	if len(s.Args) > 0 {
		file, zones = s.Args[0], s.Args[1:]
	}
	if !w.covers(zones, w.qname) {
		w.add(s, StatePass, "hosts_outside", "")
		return
	}

	ttl := uint32(3600)
	var inline strings.Builder
	for _, o := range s.Options {
		switch o.Name {
		case "fallthrough", "fallthrough_unsupported", "no_reverse", "reload":
		case "ttl":
			if len(o.Args) > 0 {
				if n, err := strconv.Atoi(o.Args[0]); err == nil && n > 0 {
					ttl = uint32(n)
				}
			}
		default:
			inline.WriteString(o.Name + " " + strings.Join(o.Args, " ") + "\n")
		}
	}
	entries := zone.ParseHosts(inline.String())
	key := path.Base(file)
	text, ok := w.a.data[key]
	switch {
	case ok:
		entries = append(entries, zone.ParseHosts(text)...)
	case file != "/etc/hosts":
		// The file is not in the ConfigMap, so its entries are unknown.
		// The pod's own /etc/hosts only names the pod and localhost.
		w.add(s, StateUnsure, "hosts_unknown_file", file)
		return
	}

	var v4, v6 []dns.RR
	for _, h := range entries {
		for _, n := range h.Names {
			if dns.Fqdn(n) != w.qname {
				continue
			}
			hdr := dns.RR_Header{Name: w.qname, Class: dns.ClassINET, Ttl: ttl}
			if h.IP.Is4() || h.IP.Is4In6() {
				hdr.Rrtype = dns.TypeA
				v4 = append(v4, &dns.A{Hdr: hdr, A: h.IP.Unmap().AsSlice()})
			} else {
				hdr.Rrtype = dns.TypeAAAA
				v6 = append(v6, &dns.AAAA{Hdr: hdr, AAAA: h.IP.AsSlice()})
			}
		}
	}
	var answer []dns.RR
	switch w.qtype {
	case dns.TypeA:
		answer = v4
	case dns.TypeAAAA:
		answer = v6
	default:
		if hasOption(s, "fallthrough_unsupported") && w.through(s) {
			w.add(s, StatePass, "hosts_unsupported", "")
			return
		}
	}
	if len(answer) == 0 && len(v4)+len(v6) == 0 {
		if w.through(s) {
			w.add(s, StatePass, "hosts_fallthrough", "")
			return
		}
		// Without a SOA the plugin cannot say NXDOMAIN and fails instead.
		w.p = Prediction{By: "hosts", Kind: KindFailure, Rcode: "SERVFAIL"}
		w.add(s, StateError, "hosts_servfail", "")
		return
	}
	w.p = Prediction{By: "hosts", Rcode: "NOERROR", Authoritative: true, rrs: response{answer: answer}}
	if len(answer) == 0 {
		w.p.Kind = KindNoData
		w.add(s, StateAnswer, "hosts_nodata", key)
		return
	}
	w.p.Kind = KindAnswer
	w.add(s, StateAnswer, "hosts_answer", key)
}

// file follows File.ServeDNS: "file DBFILE [ZONES...]".
func (w *walker) file(s corefile.Step) {
	if len(s.Args) == 0 {
		w.add(s, StateUnsure, "not_modeled", "")
		return
	}
	zones := s.Args[1:]
	if len(zones) == 0 {
		zones = w.block.Zones()
	}
	// The longest of the plugin's zones that contains the name.
	origin := ""
	for _, z := range zones {
		z = dns.Fqdn(strings.ToLower(z))
		if dns.IsSubDomain(z, w.qname) && dns.CountLabel(z) >= dns.CountLabel(origin) {
			origin = z
		}
	}
	if origin == "" {
		if w.last {
			w.p = Prediction{By: "file", Kind: KindRefused, Rcode: "REFUSED"}
			w.add(s, StateError, "file_refused", "")
			return
		}
		w.add(s, StatePass, "file_outside", "")
		return
	}
	zoneName := strings.TrimSuffix(origin, ".")
	if zoneName == "" {
		zoneName = "."
	}

	key := path.Base(s.Args[0])
	z, err := w.a.zone(origin, key)
	if err != nil {
		w.certain = false
		w.p = Prediction{By: "file", Kind: KindFailure, Rcode: "SERVFAIL"}
		reason := "file_broken"
		if _, ok := w.a.data[key]; !ok {
			reason = "file_missing"
		}
		w.add(s, StateError, reason, key)
		return
	}

	l := z.lookup(w.qname, w.qtype)
	if len(l.answer) == 0 && l.external == "" && (l.result == resultNameError || l.result == resultSuccess) && w.through(s) {
		w.add(s, StatePass, "file_fallthrough", zoneName)
		return
	}
	w.p = Prediction{By: "file", Rcode: "NOERROR", Authoritative: true}
	reason := "file_answer"
	switch l.result {
	case resultSuccess:
		w.p.Kind = KindAnswer
		if len(l.answer) == 0 {
			w.p.Kind, reason = KindNoData, "file_nodata"
		}
	case resultNoData:
		w.p.Kind, reason = KindNoData, "file_nodata"
	case resultNameError:
		w.p.Kind, w.p.Rcode, reason = KindNXDomain, "NXDOMAIN", "file_nxdomain"
		if _, editable := w.a.data[key]; editable {
			w.p.Zone, w.p.Rel = zoneName, relative(w.qname, origin)
		}
	case resultDelegation:
		w.p.Kind, reason = KindReferral, "file_referral"
		w.p.Authoritative = len(l.answer) > 0
	case resultServerFailure:
		w.p = Prediction{By: "file", Kind: KindFailure, Rcode: "SERVFAIL"}
		w.add(s, StateError, "file_servfail", zoneName)
		return
	}
	w.p.rrs = response{answer: l.answer, ns: l.ns, extra: l.extra}

	value := zoneName
	if l.wildcard != "" {
		reason, value = "file_wildcard", strings.TrimSuffix(l.wildcard, ".")
	}
	if len(l.answer) > 0 && l.answer[0].Header().Rrtype == dns.TypeCNAME && w.qtype != dns.TypeCNAME {
		w.p.Kind = KindCNAME
		last := l.answer[len(l.answer)-1]
		if c, ok := last.(*dns.CNAME); ok {
			w.p.Target = strings.TrimSuffix(c.Target, ".")
		} else {
			w.p.Target = strings.TrimSuffix(last.Header().Name, ".")
		}
		if reason == "file_answer" {
			reason, value = "file_cname", w.p.Target
		}
	}
	if l.external != "" {
		w.p.Target = strings.TrimSuffix(l.external, ".")
		reason, value = "file_cname_external", w.p.Target
		w.external(z, l)
	}
	w.add(s, StateAnswer, reason, value)
}

// external adds what CoreDNS gets when it asks itself about a CNAME target
// outside the zone, like Zone.doLookup.
func (w *walker) external(z *zoneData, l lookup) {
	if w.depth >= 8 {
		w.p.Partial, w.certain = true, false
		return
	}
	_, _, sub := w.a.run(l.external, w.qtype, w.depth+1)
	if !sub.Certain {
		w.certain = false
	}
	answer := append(l.answer, sub.rrs.answer...)
	soa := []dns.RR{z.soa}
	switch {
	case sub.Rcode == "":
		// Another server decides, so the panel knows only the CNAME part.
		w.p.Partial = true
		w.p.Rcode = ""
		w.p.rrs = response{answer: answer}
	case sub.Rcode == "NXDOMAIN":
		w.p.Rcode = "NXDOMAIN"
		w.p.rrs = response{answer: answer, ns: soa}
	case sub.Rcode == "SERVFAIL":
		w.p.Rcode = "SERVFAIL"
		w.p.rrs = response{answer: answer}
	case sub.Rcode == "NOERROR" && len(sub.rrs.answer) == 0:
		w.p.rrs = response{answer: answer, ns: soa}
	default:
		// Also REFUSED: the CNAME is the answer, the client goes on alone.
		w.p.rrs = response{answer: answer, ns: z.ns, extra: z.additional(answer)}
	}
}

// forward follows Forward.ServeDNS: "forward FROM TO..." with "except".
func (w *walker) forward(s corefile.Step) {
	from := "."
	if len(s.Args) > 0 {
		from = dns.Fqdn(strings.ToLower(s.Args[0]))
	}
	if !dns.IsSubDomain(from, w.qname) {
		w.add(s, StatePass, "forward_outside", strings.TrimSuffix(from, "."))
		return
	}
	if w.qname != from {
		for _, o := range s.Options {
			if o.Name != "except" {
				continue
			}
			for _, e := range o.Args {
				if dns.IsSubDomain(dns.Fqdn(strings.ToLower(e)), w.qname) {
					w.add(s, StatePass, "forward_except", e)
					return
				}
			}
		}
	}
	upstreams := ""
	if len(s.Args) > 1 {
		upstreams = strings.Join(s.Args[1:], ", ")
	}
	w.p = Prediction{By: "forward", Kind: KindForward}
	w.add(s, StateAnswer, "forward", upstreams)
}

// zonePlugin handles plugins that answer for their zones in ways the panel
// cannot predict, such as kubernetes.
func (w *walker) zonePlugin(s corefile.Step) {
	zones := s.Args
	if s.Name == "template" && len(zones) >= 2 {
		// template CLASS TYPE [ZONES...]
		if t := strings.ToUpper(zones[1]); t != "ANY" && t != dns.TypeToString[w.qtype] {
			w.add(s, StatePass, "template_other", "")
			return
		}
		zones = zones[2:]
	}
	if !w.covers(zones, w.qname) {
		w.add(s, StatePass, "zone_outside", "")
		return
	}
	w.add(s, StateUnsure, "not_modeled", "")
}

// finish turns the predicted records into text and works out the TTLs.
func (w *walker) finish() {
	r := &w.p.rrs
	if w.minimal && w.p.Rcode == "NOERROR" && len(r.answer) > 0 {
		// minimal drops the authority and additional sections of answers.
		r.ns, r.extra = nil, nil
	}
	cacheable := w.p.Kind != KindFailure && w.p.Kind != KindRefused && w.p.Kind != KindUnknown
	if w.cachePos > 0 && cacheable {
		w.p.Cache = w.cachePos
		if w.p.Rcode == "NXDOMAIN" || (w.p.Rcode == "NOERROR" && len(r.answer) == 0) {
			w.p.Cache = w.cacheNeg
		}
		if w.p.Kind != KindForward && !w.p.Partial {
			// Cache.WriteMsg gives every record the lowest TTL of the
			// response, kept between the minimum and the maximum.
			low := w.p.Cache
			for _, rr := range r.all() {
				low = min(low, rr.Header().Ttl)
			}
			if len(r.answer)+len(r.ns)+len(r.extra) == 0 {
				low = 5
			}
			w.p.FreshTTL = max(low, min(w.cacheMin, w.p.Cache))
			r.setTTL(w.p.FreshTTL)
		}
	}
	w.p.Answer, w.p.Authority, w.p.Additional = texts(r.answer), texts(r.ns), texts(r.extra)
}

func (r *response) all() []dns.RR {
	return append(append(append([]dns.RR(nil), r.answer...), r.ns...), r.extra...)
}

// setTTL copies the records, because they belong to the loaded zone.
func (r *response) setTTL(ttl uint32) {
	for _, s := range []*[]dns.RR{&r.answer, &r.ns, &r.extra} {
		out := make([]dns.RR, len(*s))
		for i, rr := range *s {
			out[i] = dns.Copy(rr)
			out[i].Header().Ttl = ttl
		}
		*s = out
	}
}

func texts(rrs []dns.RR) []string {
	out := make([]string, 0, len(rrs))
	for _, rr := range rrs {
		out = append(out, rr.String())
	}
	return out
}

// zone loads a zone file once per analyzer.
func (a *Analyzer) zone(origin, key string) (*zoneData, error) {
	id := origin + " " + key
	if l, ok := a.zones[id]; ok {
		return l.zone, l.err
	}
	text, ok := a.data[key]
	var l zoneLoad
	if !ok {
		l.err = errMissing
	} else {
		l.zone, l.err = loadZone(origin, text)
	}
	a.zones[id] = l
	return l.zone, l.err
}

var errMissing = errors.New("the file is not in the ConfigMap")

// relative returns qname relative to origin, "@" for the origin itself.
func relative(qname, origin string) string {
	if qname == origin {
		return "@"
	}
	return strings.TrimSuffix(strings.TrimSuffix(qname, origin), ".")
}
