package server

import (
	"context"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"sync"

	"github.com/bartohehe/coreui/internal/corefile"
	"github.com/bartohehe/coreui/internal/store"
	"github.com/bartohehe/coreui/internal/zone"
)

type endpointsResponse struct {
	Endpoints []endpointInfo `json:"endpoints"`
}

type endpointInfo struct {
	Plugin string `json:"plugin"`
	Addr   string `json:"addr"`
	Path   string `json:"path"`
	// Local means the address is only reachable inside the pod, so there
	// are no checks.
	Local  bool            `json:"local"`
	Checks []endpointCheck `json:"checks"`
}

type endpointCheck struct {
	Pod string `json:"pod"`
	// Status is the HTTP status, 0 when the pod did not answer.
	Status int `json:"status"`
	// Detail is what the pod says when it is not fine. For ready these are
	// the plugins it waits for.
	Detail string `json:"detail"`
}

// handleEndpoints asks every pod for each address from the saved Corefile.
// It is not part of /api/status, because an unreachable pod makes it slow.
func (a *api) handleEndpoints(w http.ResponseWriter, r *http.Request) {
	cm, err := a.store.ConfigMap(r.Context())
	if err != nil {
		a.clusterError(w, "read ConfigMap", err)
		return
	}
	pods, err := a.store.Pods(r.Context())
	if err != nil {
		a.clusterError(w, "list pods", err)
		return
	}
	resp := endpointsResponse{Endpoints: []endpointInfo{}}
	// With a broken Corefile the list stays empty; the panel already shows
	// that error on every page.
	blocks, _ := corefile.Parse(cm.Data[store.CorefileKey])
	var wg sync.WaitGroup
	for _, e := range corefile.Endpoints(blocks) {
		info := endpointInfo{Plugin: e.Plugin, Addr: e.Addr, Path: e.Path, Local: e.Local, Checks: []endpointCheck{}}
		if !e.Local {
			info.Checks = make([]endpointCheck, len(pods))
			for i, pod := range pods {
				// Each goroutine writes to its own element, so no lock is needed.
				wg.Go(func() { info.Checks[i] = a.check(r.Context(), pod, e) })
			}
		}
		resp.Endpoints = append(resp.Endpoints, info)
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, resp)
}

func (a *api) check(ctx context.Context, pod store.Pod, e corefile.Endpoint) endpointCheck {
	c := endpointCheck{Pod: pod.Name}
	if pod.IP == "" {
		return c // not started yet
	}
	status, body, err := a.store.Get(ctx, pod, e.Port, e.Path)
	if err != nil {
		a.log.Debug("check endpoint", "plugin", e.Plugin, "pod", pod.Name, "err", err)
		return c
	}
	defer func() { _ = body.Close() }()
	c.Status = status
	if status != http.StatusOK {
		text, _ := io.ReadAll(io.LimitReader(body, 200))
		c.Detail = strings.TrimSpace(string(text))
	}
	return c
}

type devicesResponse struct {
	// Names maps addresses to names, e.g. "192.168.1.38": "m920q.home.arpa".
	Names map[netip.Addr]string `json:"names"`
}

// handleDevices names the addresses in the query log.
func (a *api) handleDevices(w http.ResponseWriter, r *http.Request) {
	cm, err := a.store.ConfigMap(r.Context())
	if err != nil {
		a.clusterError(w, "read ConfigMap", err)
		return
	}
	blocks, _ := corefile.Parse(cm.Data[store.CorefileKey]) // see handleEndpoints
	var zones []*zone.Zone
	for _, f := range corefile.ZoneFiles(blocks) {
		// A zone with an error only means fewer names here.
		if z, err := zone.Parse(f.Zone, cm.Data[f.Key()]); err == nil {
			zones = append(zones, z)
		}
	}
	writeJSON(w, http.StatusOK, devicesResponse{Names: zone.DeviceNames(zones, hosts(cm, blocks))})
}
