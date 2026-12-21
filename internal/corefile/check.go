package corefile

import (
	"net"
	"regexp"
	"strconv"
	"strings"

	"github.com/coredns/caddy/caddyfile"
)

// Problem is something that keeps CoreDNS from loading a Corefile. The
// frontend turns Code into a text for the user.
type Problem struct {
	Code ProblemCode `json:"code"`
	// Line is 0 when the problem concerns the whole file.
	Line int `json:"line"`
	// Detail depends on the code: a plugin, an address, or the message of
	// the parser.
	Detail string `json:"detail"`
}

// ProblemCode is the kind of a Problem.
type ProblemCode string

// The kinds of Problem.
const (
	ProblemSyntax     ProblemCode = "syntax"      // Detail: message of the parser
	ProblemUnclosed   ProblemCode = "unclosed"    // Line of a { without its }
	ProblemExtraBrace ProblemCode = "extra_brace" // Line of a } without its {
	ProblemImport     ProblemCode = "import"      // Detail: the imported file
	ProblemEmpty      ProblemCode = "empty"       // no server block
	ProblemUnknown    ProblemCode = "unknown"     // Detail: plugin name
	ProblemDuplicate  ProblemCode = "duplicate"   // Detail: address served twice
)

func (p *Problem) Error() string {
	text := string(p.Code)
	if p.Detail != "" {
		text += ": " + p.Detail
	}
	if p.Line > 0 {
		text = "line " + strconv.Itoa(p.Line) + ": " + text
	}
	return text
}

// Check parses text and reports everything that would keep CoreDNS from
// loading it. It cannot check the arguments of each plugin: only the
// plugins themselves know those.
func Check(text string) ([]Block, []Problem) {
	blocks, err := parse(text)
	if err != nil {
		return nil, []Problem{*err}
	}
	if len(blocks) == 0 {
		return nil, []Problem{{Code: ProblemEmpty}}
	}
	var problems []Problem
	for _, b := range blocks {
		for _, p := range b.Plugins {
			if !Known(p.Name) {
				problems = append(problems, Problem{ProblemUnknown, p.Line, p.Name})
			}
		}
	}
	return blocks, append(problems, duplicates(blocks)...)
}

// HasPlugin reports whether any block uses the plugin.
func HasPlugin(blocks []Block, name string) bool {
	for _, b := range blocks {
		if b.has(name) {
			return true
		}
	}
	return false
}

func (b Block) has(name string) bool {
	for _, p := range b.Plugins {
		if p.Name == name {
			return true
		}
	}
	return false
}

// duplicates finds addresses served by two blocks. Blocks with bind or view
// are skipped: with those plugins the same address may be legal twice.
func duplicates(blocks []Block) []Problem {
	var out []Problem
	seen := map[string]bool{}
	for _, b := range blocks {
		if b.has("bind") || b.has("view") {
			continue
		}
		for _, key := range b.Keys {
			addr := fullAddress(key)
			if seen[addr] {
				out = append(out, Problem{ProblemDuplicate, b.Line, key})
			}
			seen[addr] = true
		}
	}
	return out
}

// defaultPorts apply when a block address has no port.
var defaultPorts = map[string]string{
	"dns": "53", "tls": "853", "quic": "853", "grpc": "443", "https": "443", "https3": "443",
}

// fullAddress spells an address out: "Home.arpa" → "dns://home.arpa:53".
func fullAddress(key string) string {
	scheme, rest, ok := strings.Cut(key, "://")
	if !ok {
		scheme, rest = "dns", key
	}
	port := defaultPorts[scheme]
	if _, p, err := net.SplitHostPort(rest); err == nil && p != "" {
		port = p
	}
	return scheme + "://" + zoneOf(rest) + ":" + port
}

// checkBraces finds the brace without a partner. The parser would notice
// too, but only at the end of the file, far away from the mistake.
func checkBraces(text string) *Problem {
	var open []int // lines of the braces that are not closed yet
	d := caddyfile.NewDispenser(filename, strings.NewReader(text))
	for d.Next() {
		switch d.Val() {
		case "{":
			open = append(open, d.Line())
		case "}":
			if len(open) == 0 {
				return &Problem{Code: ProblemExtraBrace, Line: d.Line()}
			}
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 {
		return &Problem{Code: ProblemUnclosed, Line: open[0]}
	}
	return nil
}

var parserError = regexp.MustCompile(`^` + filename + `:(\d+) - (?:Error during parsing|Syntax error): (.*)$`)

// syntaxProblem takes the line number out of the parser's error text, which
// is the only place that has it.
func syntaxProblem(err error) *Problem {
	m := parserError.FindStringSubmatch(err.Error())
	if m == nil {
		return &Problem{Code: ProblemSyntax, Detail: err.Error()}
	}
	line, _ := strconv.Atoi(m[1]) // the pattern allows only digits
	return &Problem{ProblemSyntax, line, m[2]}
}
