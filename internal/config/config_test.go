package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// env turns a map into the getenv function Load expects.
func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func writeConfig(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadEnvironmentWinsOverFile(t *testing.T) {
	path := writeConfig(t, "namespace: from-file\nservice: dns\nlogLevel: warn\n")
	cfg, err := Load(env(map[string]string{
		"PANEL_CONFIG":    path,
		"PANEL_NAMESPACE": "from-env",
		"PANEL_READ_ONLY": "1",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Namespace != "from-env" || cfg.Service != "dns" || !cfg.ReadOnly || cfg.LogLevel != slog.LevelWarn {
		t.Errorf("unexpected config: %+v", cfg)
	}
	// Neither source sets this one, so the default stays.
	if cfg.ConfigMap != "coredns-lan" {
		t.Errorf("ConfigMap = %q, want the default", cfg.ConfigMap)
	}
}

func TestLoadMissingFile(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := Load(env(nil)); err != nil {
		t.Errorf("the default file is optional, got %v", err)
	}
	if _, err := Load(env(map[string]string{"PANEL_CONFIG": "missing.yaml"})); err == nil {
		t.Error("an explicitly named missing file must be an error")
	}
}

func TestLoadRejects(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		env  map[string]string
		want string
	}{
		{name: "unknown key", yaml: "namespce: dns", want: "namespce"},
		{name: "bad boolean", env: map[string]string{"PANEL_FAKE": "maybe"}, want: "PANEL_FAKE"},
		{name: "bad log level", env: map[string]string{"PANEL_LOG_LEVEL": "loud"}, want: "PANEL_LOG_LEVEL"},
		{name: "empty namespace", yaml: `namespace: ""`, want: "namespace"},
		{name: "bad cidr", yaml: "subnets: [{name: LAN, cidr: 192.168.1.0}]", want: "cidr"},
		{name: "host bits", yaml: "subnets: [{name: LAN, cidr: 192.168.1.5/24}]", want: "did you mean 192.168.1.0/24"},
		{name: "ipv6", yaml: `subnets: [{name: LAN, cidr: "fd00::/64"}]`, want: "only IPv4"},
		{name: "dhcp outside", yaml: "subnets: [{name: LAN, cidr: 192.168.1.0/24, dhcp: 192.168.2.10-192.168.2.20}]", want: "outside"},
		{name: "reversed dhcp", yaml: "subnets: [{name: LAN, cidr: 192.168.1.0/24, dhcp: 192.168.1.20-192.168.1.10}]", want: "ends before it starts"},
		{name: "reserved outside", yaml: "subnets: [{name: LAN, cidr: 192.168.1.0/24, reserved: [{ip: 10.0.0.1, label: x}]}]", want: "reserved[0]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vars := map[string]string{"PANEL_CONFIG": writeConfig(t, tt.yaml)}
			for k, v := range tt.env {
				vars[k] = v
			}
			_, err := Load(env(vars))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not mention %q", err, tt.want)
			}
		})
	}
}

// The example file is what people copy, so it has to stay valid.
func TestExampleConfigIsValid(t *testing.T) {
	cfg, err := Load(env(map[string]string{"PANEL_CONFIG": "../../config.example.yaml"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Subnets) != 1 || cfg.Subnets[0].CIDR != "192.168.1.0/24" {
		t.Errorf("unexpected subnets: %+v", cfg.Subnets)
	}
}
