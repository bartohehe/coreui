package server

import (
	"net/http"

	"github.com/bartohehe/coreui/internal/config"
	"github.com/bartohehe/coreui/internal/corefile"
	"github.com/bartohehe/coreui/internal/store"
	"github.com/bartohehe/coreui/internal/zone"
)

type configResponse struct {
	Version    string       `json:"version"`
	Fake       bool         `json:"fake"`
	ReadOnly   bool         `json:"readOnly"`
	Cluster    string       `json:"cluster"`
	Namespace  string       `json:"namespace"`
	ConfigMap  string       `json:"configMap"`
	Deployment string       `json:"deployment"`
	Zones      []zoneInfo   `json:"zones"`
	Subnets    []subnetInfo `json:"subnets"`
	// Hosts are the entries of the hosts plugin. They take addresses too.
	Hosts []zone.Host `json:"hosts"`
	// CorefileError is set when the zones could not be determined.
	CorefileError string `json:"corefileError,omitempty"`
}

type zoneInfo struct {
	Name string `json:"name"`
	File string `json:"file"`
	Key  string `json:"key"`
	// Missing means the Corefile names a file the ConfigMap does not have.
	Missing bool `json:"missing"`
}

type subnetInfo struct {
	Name     string         `json:"name"`
	CIDR     string         `json:"cidr"`
	DHCP     *config.Range  `json:"dhcp"`
	Reserved []reservedInfo `json:"reserved"`
}

type reservedInfo struct {
	config.Range
	Label string `json:"label"`
}

func (a *api) handleConfig(w http.ResponseWriter, r *http.Request) {
	cm, err := a.store.ConfigMap(r.Context())
	if err != nil {
		a.clusterError(w, "read ConfigMap", err)
		return
	}

	resp := configResponse{
		Version:    a.version,
		Fake:       a.cfg.Fake,
		ReadOnly:   a.cfg.ReadOnly,
		Cluster:    a.cfg.Cluster,
		Namespace:  a.cfg.Namespace,
		ConfigMap:  a.cfg.ConfigMap,
		Deployment: a.cfg.Deployment,
		Zones:      []zoneInfo{}, // not nil, so that JSON has [] and not null
		Subnets:    subnets(a.cfg.Subnets),
		Hosts:      []zone.Host{},
	}

	// A broken Corefile must not take the whole panel down: the user needs
	// the panel to repair it.
	blocks, err := corefile.Parse(cm.Data[store.CorefileKey])
	if err != nil {
		resp.CorefileError = err.Error()
	}
	for _, z := range corefile.ZoneFiles(blocks) {
		_, ok := cm.Data[z.Key()]
		resp.Zones = append(resp.Zones, zoneInfo{Name: z.Zone, File: z.Path, Key: z.Key(), Missing: !ok})
	}
	for _, h := range corefile.HostsSources(blocks) {
		resp.Hosts = append(resp.Hosts, zone.ParseHosts(cm.Data[h.Key()])...)
		resp.Hosts = append(resp.Hosts, zone.ParseHosts(h.Inline)...)
	}
	writeJSON(w, http.StatusOK, resp)
}

// subnets converts the configuration for the frontend. Parse errors are
// impossible here because config.Validate checked every range at start.
func subnets(in []config.Subnet) []subnetInfo {
	out := make([]subnetInfo, 0, len(in))
	for _, s := range in {
		info := subnetInfo{Name: s.Name, CIDR: s.CIDR, Reserved: []reservedInfo{}}
		if r, err := config.ParseRange(s.DHCP); err == nil {
			info.DHCP = &r
		}
		for _, res := range s.Reserved {
			if r, err := config.ParseRange(res.IP); err == nil {
				info.Reserved = append(info.Reserved, reservedInfo{Range: r, Label: res.Label})
			}
		}
		out = append(out, info)
	}
	return out
}
