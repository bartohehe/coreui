package server

import (
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/miekg/dns"

	"github.com/bartohehe/coreui/internal/corefile"
	"github.com/bartohehe/coreui/internal/store"
	"github.com/bartohehe/coreui/internal/trace"
)

type traceRequest struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type traceResponse struct {
	// Analysis is nil when the saved Corefile is broken; Corefile then says
	// why.
	Analysis *trace.Analysis   `json:"analysis"`
	Corefile *corefile.Problem `json:"corefile,omitempty"`
	// Response is nil when the real server could not be asked; QueryError
	// then says why: "no_server", "timeout" or "unreachable".
	Response   *trace.Response   `json:"response"`
	QueryError string            `json:"queryError,omitempty"`
	Server     string            `json:"server"`
	Comparison *trace.Comparison `json:"comparison"`
}

// handleTrace predicts the path of a query through the saved Corefile and
// sends the same query to CoreDNS. It changes nothing, so it also works in
// read-only mode.
func (a *api) handleTrace(w http.ResponseWriter, r *http.Request) {
	var req traceRequest
	if !readJSON(w, r, &req) {
		return
	}
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(req.Name), "."))
	if name == "" {
		writeError(w, http.StatusBadRequest, "invalid_name", "Podaj nazwę do sprawdzenia.")
		return
	}
	if _, ok := dns.IsDomainName(name); !ok || len(name) > 253 {
		writeError(w, http.StatusBadRequest, "invalid_name", "„"+req.Name+"” nie jest poprawną nazwą DNS.")
		return
	}
	if !slices.Contains(trace.Types, req.Type) {
		writeError(w, http.StatusBadRequest, "invalid_type", "Nieobsługiwany typ zapytania: "+req.Type+".")
		return
	}

	cm, err := a.store.ConfigMap(r.Context())
	if err != nil {
		a.clusterError(w, "read ConfigMap", err)
		return
	}
	res := traceResponse{Server: a.dnsAddress()}
	analyzer, err := trace.NewAnalyzer(cm.Data[store.CorefileKey], cm.Data)
	if p, ok := errors.AsType[*corefile.Problem](err); ok {
		res.Corefile = p
	} else if err != nil {
		a.internalError(w, "trace", err)
		return
	} else {
		an := analyzer.Analyze(name, req.Type)
		res.Analysis = &an
	}

	if res.Server == "" {
		res.QueryError = "no_server"
	} else {
		res.Response, err = trace.Query(r.Context(), res.Server, name, req.Type)
		if err != nil {
			a.log.Warn("trace query", "server", res.Server, "name", name, "err", err)
			res.QueryError = "unreachable"
			if ne, ok := errors.AsType[net.Error](err); ok && ne.Timeout() {
				res.QueryError = "timeout"
			}
		}
	}
	if res.Analysis != nil && res.Response != nil {
		c := trace.Compare(res.Analysis.Prediction, res.Response)
		res.Comparison = &c
	}
	writeJSON(w, http.StatusOK, res)
}

// dnsAddress is where real queries go: the configured address, or else the
// Service, which only resolves inside the cluster. Example data has no
// server unless one is configured.
func (a *api) dnsAddress() string {
	switch {
	case a.cfg.DNSAddress != "":
		return a.cfg.DNSAddress
	case a.cfg.Fake:
		return ""
	}
	return net.JoinHostPort(a.cfg.Service+"."+a.cfg.Namespace+".svc", "53")
}
