// Package config loads the panel's settings from a YAML file and environment
// variables. Environment variables win over the file.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"sigs.k8s.io/yaml"
)

// DefaultPath is the file read when PANEL_CONFIG is not set. It may be missing.
const DefaultPath = "config.yaml"

// Config holds every setting of the panel.
//
// The json tags are used for YAML too: sigs.k8s.io/yaml converts YAML to JSON
// first and then decodes it with encoding/json.
type Config struct {
	// Addr is the address the HTTP server listens on.
	Addr string `json:"addr"`
	// LogLevel is debug, info, warn or error.
	LogLevel slog.Level `json:"logLevel"`

	// Cluster is only a display name for the sidebar.
	Cluster string `json:"cluster"`
	// Namespace is where CoreDNS runs, not where the panel runs.
	Namespace  string `json:"namespace"`
	ConfigMap  string `json:"configMap"`
	Deployment string `json:"deployment"`
	Service    string `json:"service"`
	// DNSAddress overrides where real test queries go, as host:port. Empty
	// means the Service above, which only resolves inside the cluster.
	DNSAddress string `json:"dnsAddress"`

	// ReadOnly makes the backend reject every write.
	ReadOnly bool `json:"readOnly"`
	// Upstream is a display label for the traffic band. Empty means the
	// address is taken from the forward plugin in the Corefile.
	Upstream string `json:"upstream"`

	Subnets []Subnet `json:"subnets"`

	// Fake runs the panel on in-memory data. Set only through PANEL_FAKE.
	Fake bool `json:"-"`
}

// Subnet is one row of the address map.
type Subnet struct {
	Name string `json:"name"`
	CIDR string `json:"cidr"`
	// DHCP is the router's pool, as "first-last". Empty means no pool.
	DHCP     string     `json:"dhcp"`
	Reserved []Reserved `json:"reserved"`
}

// Reserved marks an address, or a range "first-last", that belongs to
// infrastructure and must not be suggested for new records.
type Reserved struct {
	IP    string `json:"ip"`
	Label string `json:"label"`
}

// Default returns the settings used when neither file nor environment sets
// a value.
func Default() Config {
	return Config{
		Addr:       ":8080",
		LogLevel:   slog.LevelInfo,
		Namespace:  "lan-dns",
		ConfigMap:  "coredns-lan",
		Deployment: "coredns-lan",
		Service:    "coredns-lan",
	}
}

// Load reads the file named by PANEL_CONFIG (or DefaultPath), applies the
// environment and validates the result.
//
// getenv is a parameter instead of a direct os.Getenv call so that tests can
// pass a plain map.
func Load(getenv func(string) string) (Config, error) {
	path := getenv("PANEL_CONFIG")
	explicit := path != ""
	if !explicit {
		path = DefaultPath
	}

	cfg := Default()
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		// UnmarshalStrict reports unknown keys, so a typo does not silently
		// leave a default in place.
		if err := yaml.UnmarshalStrict(raw, &cfg); err != nil {
			return Config{}, fmt.Errorf("%s: %w", path, err)
		}
	case errors.Is(err, os.ErrNotExist) && !explicit:
		// The default file is optional; one named explicitly is not.
	default:
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	if err := cfg.applyEnv(getenv); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) applyEnv(getenv func(string) string) error {
	texts := map[string]*string{
		"PANEL_ADDR":        &c.Addr,
		"PANEL_CLUSTER":     &c.Cluster,
		"PANEL_NAMESPACE":   &c.Namespace,
		"PANEL_CONFIGMAP":   &c.ConfigMap,
		"PANEL_DEPLOYMENT":  &c.Deployment,
		"PANEL_SERVICE":     &c.Service,
		"PANEL_DNS_ADDRESS": &c.DNSAddress,
		"PANEL_UPSTREAM":    &c.Upstream,
	}
	for name, target := range texts {
		if v := getenv(name); v != "" {
			*target = v
		}
	}

	bools := map[string]*bool{
		"PANEL_READ_ONLY": &c.ReadOnly,
		"PANEL_FAKE":      &c.Fake,
	}
	for name, target := range bools {
		v := getenv(name)
		if v == "" {
			continue
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("%s: %q is not a boolean, use 1 or 0", name, v)
		}
		*target = b
	}

	if v := getenv("PANEL_LOG_LEVEL"); v != "" {
		if err := c.LogLevel.UnmarshalText([]byte(v)); err != nil {
			return fmt.Errorf("PANEL_LOG_LEVEL: %w", err)
		}
	}
	return nil
}

// Validate reports every problem at once, so one start is enough to see
// everything that needs fixing.
func (c Config) Validate() error {
	var errs []error
	required := []struct{ name, value string }{
		{"addr", c.Addr},
		{"namespace", c.Namespace},
		{"configMap", c.ConfigMap},
		{"deployment", c.Deployment},
		{"service", c.Service},
	}
	for _, r := range required {
		if r.value == "" {
			errs = append(errs, fmt.Errorf("%s must not be empty", r.name))
		}
	}
	for i, s := range c.Subnets {
		if err := s.validate(); err != nil {
			errs = append(errs, fmt.Errorf("subnets[%d] (%s): %w", i, s.Name, err))
		}
	}
	return errors.Join(errs...)
}

func (s Subnet) validate() error {
	var errs []error
	if s.Name == "" {
		errs = append(errs, errors.New("name must not be empty"))
	}
	prefix, err := netip.ParsePrefix(s.CIDR)
	if err != nil {
		return errors.Join(append(errs, fmt.Errorf("cidr: %w", err))...)
	}
	// The address map draws one bar per subnet and suggests free IPv4
	// addresses. Limiting the size keeps both meaningful.
	if !prefix.Addr().Is4() || prefix.Bits() < 16 || prefix.Bits() > 30 {
		errs = append(errs, fmt.Errorf("cidr %s: only IPv4 networks from /16 to /30 are supported", s.CIDR))
	}
	if prefix != prefix.Masked() {
		errs = append(errs, fmt.Errorf("cidr %s has host bits set, did you mean %s?", s.CIDR, prefix.Masked()))
	}

	check := func(field, value string) {
		r, err := ParseRange(value)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", field, err))
		case !prefix.Contains(r.From) || !prefix.Contains(r.To):
			errs = append(errs, fmt.Errorf("%s: %s is outside %s", field, value, s.CIDR))
		}
	}
	if s.DHCP != "" {
		check("dhcp", s.DHCP)
	}
	for i, r := range s.Reserved {
		check(fmt.Sprintf("reserved[%d]", i), r.IP)
	}
	return errors.Join(errs...)
}

// Range is an inclusive address range. A single address has From == To.
type Range struct {
	From netip.Addr `json:"from"`
	To   netip.Addr `json:"to"`
}

// ParseRange parses "192.168.1.10" or "192.168.1.100-192.168.1.199".
func ParseRange(s string) (Range, error) {
	first, last, isRange := strings.Cut(s, "-")
	from, err := netip.ParseAddr(strings.TrimSpace(first))
	if err != nil {
		return Range{}, err
	}
	if !isRange {
		return Range{From: from, To: from}, nil
	}
	to, err := netip.ParseAddr(strings.TrimSpace(last))
	if err != nil {
		return Range{}, err
	}
	if to.Less(from) {
		return Range{}, fmt.Errorf("range %s ends before it starts", s)
	}
	return Range{From: from, To: to}, nil
}
