// Package server wires HTTP routes to handlers.
package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/bartohehe/coreui/internal/config"
	"github.com/bartohehe/coreui/internal/corefile"
	"github.com/bartohehe/coreui/internal/store"
	"github.com/bartohehe/coreui/internal/traffic"
	"github.com/bartohehe/coreui/internal/zone"
)

// Options configures the handler.
type Options struct {
	Logger *slog.Logger
	Config config.Config
	Store  store.Store
	// Traffic feeds /api/events. The caller runs it.
	Traffic *traffic.Collector
	// UI is the built frontend (web.Dist()).
	UI fs.FS
	// Version of the panel itself.
	Version string
	// Now is replaced in tests. Nil means time.Now.
	Now func() time.Time
}

// api holds what the handlers share. Handlers are methods on it, which
// avoids global variables.
type api struct {
	log     *slog.Logger
	cfg     config.Config
	store   store.Store
	traffic *traffic.Collector
	version string
	now     func() time.Time
}

// New returns the root HTTP handler.
//
// Routing uses the method and wildcard patterns added to net/http in Go 1.22,
// for example "GET /healthz". A request with a matching path but another
// method gets 405 Method Not Allowed automatically.
func New(opts Options) http.Handler {
	a := &api{log: opts.Logger, cfg: opts.Config, store: opts.Store, traffic: opts.Traffic, version: opts.Version, now: opts.Now}
	if a.now == nil {
		a.now = time.Now
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /readyz", a.handleReadyz)
	mux.HandleFunc("GET /api/config", a.handleConfig)
	mux.HandleFunc("GET /api/status", a.handleStatus)
	mux.HandleFunc("GET /api/zones/{zone}", a.handleGetZone)
	mux.HandleFunc("PUT /api/zones/{zone}", a.write(a.handlePutZone))
	mux.HandleFunc("GET /api/corefile", a.handleGetCorefile)
	mux.HandleFunc("PUT /api/corefile", a.write(a.handlePutCorefile))
	mux.HandleFunc("POST /api/corefile/analysis", a.handleAnalyzeCorefile)
	mux.HandleFunc("POST /api/rollout-restart", a.write(a.handleRestart))
	mux.HandleFunc("POST /api/trace", a.handleTrace)
	mux.HandleFunc("GET /api/endpoints", a.handleEndpoints)
	mux.HandleFunc("GET /api/devices", a.handleDevices)
	mux.HandleFunc("GET /api/events", a.handleEvents)
	mux.HandleFunc("GET /api/", handleAPINotFound)
	mux.Handle("GET /", staticHandler(opts.Logger, opts.UI))

	// The panel has no login, so a page on another site must not be able to
	// send writes through the browser of somebody on the home network.
	// CrossOriginProtection rejects such requests with 403.
	protection := http.NewCrossOriginProtection()
	return securityHeaders(protection.Handler(mux))
}

// write wraps every handler that changes something and rejects the request
// in read-only mode. The frontend hides the buttons, but only this check
// guarantees that nothing is written.
func (a *api) write(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.cfg.ReadOnly {
			writeError(w, http.StatusForbidden, "read_only", "Panel działa w trybie tylko do odczytu.")
			return
		}
		next(w, r)
	}
}

// handleHealthz reports that the process is alive. It never checks the
// cluster: otherwise Kubernetes would restart the panel whenever the API
// server has a hiccup.
func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeText(w, http.StatusOK, "ok\n")
}

// handleReadyz reports whether the panel can do its job, which means
// reading the ConfigMap.
func (a *api) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if _, err := a.store.ConfigMap(r.Context()); err != nil {
		a.log.Warn("not ready", "err", err)
		writeText(w, http.StatusServiceUnavailable, "cannot read the ConfigMap\n")
		return
	}
	writeText(w, http.StatusOK, "ok\n")
}

// handleAPINotFound keeps unknown /api/ paths from falling through to the
// frontend file server.
func handleAPINotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "Nie ma takiego zasobu.")
}

func writeText(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(text))
}

// writeJSON sends v as JSON. An encoding error can only be a programming
// mistake or a closed connection, and the status line is already sent by
// then, so there is nothing useful to do with it.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// errorBody is the shape of every API error. Code is for the frontend's
// logic, Message is Polish text for the user.
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Record points at the record that broke a rule.
	Record *zone.Invalid `json:"record,omitempty"`
	// Corefile says why a Corefile was not accepted.
	Corefile *corefile.Problem `json:"corefile,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Code: code, Message: message})
}

// clusterError logs the technical cause and gives the user a readable one.
func (a *api) clusterError(w http.ResponseWriter, what string, err error) {
	a.log.Error(what, "err", err)
	code, message := "cluster_unavailable", "Klaster nie odpowiada. Szczegóły są w logu panelu."
	switch {
	case errors.Is(err, store.ErrNotFound):
		code = "not_in_cluster"
		message = "W klastrze nie ma ConfigMap lub wdrożenia z konfiguracji panelu. Sprawdź pola namespace, configMap i deployment."
	case errors.Is(err, store.ErrForbidden):
		code = "cluster_forbidden"
		message = "Konto panelu nie ma potrzebnych uprawnień w klastrze. Sprawdź Role i RoleBinding."
	}
	writeError(w, http.StatusBadGateway, code, message)
}

// internalError is for failures that point at a bug in the panel.
func (a *api) internalError(w http.ResponseWriter, what string, err error) {
	a.log.Error(what, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "Błąd panelu, nic nie zapisano. Szczegóły są w logu panelu.")
}

// securityHeaders makes the browser stricter:
//   - Content-Security-Policy: only the panel's own files. Inline style
//     attributes stay allowed for positions computed at run time.
//     frame-ancestors 'none' forbids embedding the panel in another page,
//     which stops clickjacking.
//   - X-Content-Type-Options: no MIME sniffing.
//   - Referrer-Policy: followed links do not learn the panel's address.
func securityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
		"frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
