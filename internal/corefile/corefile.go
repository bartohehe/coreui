// Package corefile reads CoreDNS configuration with the same parser CoreDNS
// uses, and answers questions about it.
package corefile

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/coredns/caddy/caddyfile"
)

const filename = "Corefile"

// Block is one server block, for example "home.arpa:53 { ... }".
type Block struct {
	// Keys are the addresses as written, for example "home.arpa:53".
	Keys []string
	// Plugins are in the order they appear in the file, which is not the
	// order CoreDNS runs them in.
	Plugins []Plugin
}

// Plugin is one directive of a server block.
type Plugin struct {
	Name string
	Args []string
	Line int
	// Options are the lines of the plugin's own { } block, if it has one.
	Options []Option
}

// Option is one line inside a plugin's block, such as "reload 30s".
type Option struct {
	Name string
	Args []string
}

// ZoneFile connects a zone to the file the file plugin serves it from.
type ZoneFile struct {
	// Zone has no trailing dot, except for the root zone ".".
	Zone string
	Path string
}

// Key returns the ConfigMap key of the file. A ConfigMap mounted as a
// directory turns every key into a file name, so the key is the last part
// of the path.
func (z ZoneFile) Key() string { return path.Base(z.Path) }

// Parse parses a Corefile.
func Parse(text string) ([]Block, error) {
	if err := rejectFileImports(text); err != nil {
		return nil, err
	}
	// nil: accept any plugin name here. Unknown names are reported
	// separately, so the rest of the file can still be shown.
	parsed, err := caddyfile.Parse(filename, strings.NewReader(text), nil)
	if err != nil {
		return nil, err
	}

	blocks := make([]Block, 0, len(parsed))
	for _, sb := range parsed {
		if len(sb.Keys) == 0 {
			continue // a snippet definition, not a server
		}
		b := Block{Keys: sb.Keys}
		// The parser groups tokens in a map by plugin name, which loses the
		// order. Line numbers restore it.
		for name, tokens := range sb.Tokens {
			b.Plugins = append(b.Plugins, plugins(name, tokens)...)
		}
		slices.SortStableFunc(b.Plugins, func(a, b Plugin) int { return cmp.Compare(a.Line, b.Line) })
		blocks = append(blocks, b)
	}
	return blocks, nil
}

// plugins splits the tokens of one plugin name into its uses. A plugin such
// as file may appear several times in the same block.
func plugins(name string, tokens []caddyfile.Token) []Plugin {
	var out []Plugin
	d := caddyfile.NewDispenserTokens(filename, tokens)
	for d.Next() {
		p := Plugin{Name: name, Line: d.Line(), Args: d.RemainingArgs()}
		for d.NextBlock() {
			p.Options = append(p.Options, Option{Name: d.Val(), Args: d.RemainingArgs()})
		}
		out = append(out, p)
	}
	return out
}

// rejectFileImports refuses "import some/file" before the real parser runs.
//
// The parser would open that path on the machine the panel runs on. That is
// the wrong file (CoreDNS has its own file system), and it would let anyone
// who can edit the Corefile probe files inside the panel's container.
// Importing a snippet defined in the same file is harmless and allowed.
//
// Snippet names must be plain words. Without that rule, a line such as
// "log (/etc/passwd)" would look like a definition of a snippet named
// "/etc/passwd" and let the import through.
func rejectFileImports(text string) error {
	snippets := map[string]bool{}
	d := caddyfile.NewDispenser(filename, strings.NewReader(text))
	for d.Next() {
		if m := snippetName.FindStringSubmatch(d.Val()); m != nil {
			snippets[m[1]] = true
		}
		if d.Val() != "import" {
			continue
		}
		line := d.Line()
		if d.NextArg() && !snippets[d.Val()] {
			return fmt.Errorf("%s:%d: import %s: importing files is not supported by the panel", filename, line, d.Val())
		}
	}
	return nil
}

var snippetName = regexp.MustCompile(`^\(([A-Za-z0-9_-]+)\)$`)

// Zones returns the zones a server block is responsible for.
func (b Block) Zones() []string {
	zones := make([]string, 0, len(b.Keys))
	for _, k := range b.Keys {
		zones = append(zones, zoneOf(k))
	}
	return zones
}

// zoneOf reduces a block address such as "dns://Home.Arpa.:53" to its zone,
// here "home.arpa".
func zoneOf(key string) string {
	if _, rest, ok := strings.Cut(key, "://"); ok {
		key = rest
	}
	if i := strings.LastIndexByte(key, ':'); i >= 0 {
		key = key[:i]
	}
	return normalizeZone(key)
}

func normalizeZone(z string) string {
	z = strings.ToLower(strings.TrimSuffix(z, "."))
	if z == "" {
		return "."
	}
	return z
}

// ZoneFiles lists every zone served by the file plugin, in file order.
func ZoneFiles(blocks []Block) []ZoneFile {
	var out []ZoneFile
	for _, b := range blocks {
		for _, p := range b.Plugins {
			if p.Name != "file" || len(p.Args) == 0 {
				continue
			}
			// "file DBFILE [ZONES...]": without zones, the block's own apply.
			zones := b.Zones()
			if len(p.Args) > 1 {
				zones = nil
				for _, z := range p.Args[1:] {
					zones = append(zones, normalizeZone(z))
				}
			}
			for _, z := range zones {
				out = append(out, ZoneFile{Zone: z, Path: p.Args[0]})
			}
		}
	}
	return out
}

// HostsSource is where one use of the hosts plugin takes its entries from.
type HostsSource struct {
	// Path of the hosts file, empty when the plugin names none.
	Path string
	// Inline are entries written in the plugin's block, in hosts format.
	Inline string
}

// Key returns the ConfigMap key of the file, or "" without a file.
func (h HostsSource) Key() string {
	if h.Path == "" {
		return ""
	}
	return path.Base(h.Path)
}

// HostsSources lists every use of the hosts plugin.
func HostsSources(blocks []Block) []HostsSource {
	var out []HostsSource
	for _, b := range blocks {
		for _, p := range b.Plugins {
			if p.Name != "hosts" {
				continue
			}
			var h HostsSource
			if len(p.Args) > 0 {
				h.Path = p.Args[0]
			}
			for _, o := range p.Options {
				// Options such as ttl end up here as well. The hosts parser
				// skips every line that does not start with an address.
				h.Inline += o.Name + " " + strings.Join(o.Args, " ") + "\n"
			}
			out = append(out, h)
		}
	}
	return out
}
