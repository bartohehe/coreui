package corefile

import (
	_ "embed" // for the go:embed directive below
	"slices"
	"strings"
)

// PluginsVersion is the CoreDNS version plugin.cfg comes from.
const PluginsVersion = "1.15.0"

//go:embed plugin.cfg
var pluginCfg string

// rank maps a plugin name to its position in the execution order. CoreDNS
// fixes this order when it is compiled; the order in the Corefile does not
// matter.
var rank = parsePluginCfg(pluginCfg)

func parsePluginCfg(text string) map[string]int {
	out := map[string]int{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, _, _ := strings.Cut(line, ":")
		out[name] = len(out)
	}
	return out
}

// Known reports whether the standard CoreDNS build has the plugin.
func Known(name string) bool {
	_, ok := rank[name]
	return ok
}

// supporting are plugins that never decide what the answer is. Most of them
// only configure the server and do not see queries at all; prometheus, loop,
// bufsize, proxyproto and shed see them but pass every one on.
var supporting = map[string]bool{
	"root": true, "proxyproto": true, "quic": true, "grpc_server": true, "https": true, "https3": true,
	"timeouts": true, "multisocket": true, "reload": true, "bufsize": true, "bind": true, "debug": true,
	"ready": true, "health": true, "pprof": true, "shed": true, "prometheus": true, "tls": true,
	"loop": true, "on": true, "sign": true,
}

// Step is one plugin in the execution order.
type Step struct {
	Plugin
	// Known is false for a plugin the standard build does not have. Such
	// steps come last, because their real position cannot be determined.
	Known bool
	// Supporting plugins never decide what the answer is.
	Supporting bool
	// Moved means the plugin runs before one that is written above it, which
	// surprises people who expect the file order to count.
	Moved bool
}

// Chain returns the block's plugins in the order CoreDNS runs them.
func (b Block) Chain() []Step {
	steps := make([]Step, 0, len(b.Plugins))
	for _, p := range b.Plugins {
		steps = append(steps, Step{Plugin: p, Known: Known(p.Name), Supporting: supporting[p.Name]})
	}
	// Stable, so that two uses of the same plugin keep their file order.
	slices.SortStableFunc(steps, func(a, b Step) int { return position(a.Name) - position(b.Name) })

	// Walking backwards, first is the topmost line of all steps that run
	// later.
	first := 0
	for i := len(steps) - 1; i >= 0; i-- {
		s := &steps[i]
		if s.Supporting || !s.Known {
			continue
		}
		s.Moved = first != 0 && first < s.Line
		if first == 0 || s.Line < first {
			first = s.Line
		}
	}
	return steps
}

func position(name string) int {
	if i, ok := rank[name]; ok {
		return i
	}
	return len(rank)
}
