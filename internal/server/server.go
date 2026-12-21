// Package server wires HTTP routes to handlers.
package server

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/bartohehe/coreui/internal/config"
	"github.com/bartohehe/coreui/internal/store"
)

// Options configures the handler.
type Options struct {
	Logger *slog.Logger
	Config config.Config
	Store  store.Store
	// UI is the built frontend (web.Dist()).
	UI fs.FS
	// Version of the panel itself.
	Version string
}

// api holds what the handlers share. Handlers are methods on it, which
// avoids global variables.
type api struct {
	log     *slog.Logger
	cfg     config.Config
	store   store.Store
	version string
}

// New returns the root HTTP handler.
//
// Routing uses the method and wildcard patterns added to net/http in Go 1.22,
// for example "GET /healthz". A request with a matching path but another
// method gets 405 Method Not Allowed automatically.
func New(opts Options) http.Handler {
	a := &api{log: opts.Logger, cfg: opts.Config, store: opts.Store, version: opts.Version}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /readyz", a.handleReadyz)
	mux.HandleFunc("GET /api/config", a.handleConfig)
	mux.HandleFunc("GET /api/status", a.handleStatus)
	mux.HandleFunc("GET /api/", handleAPINotFound)
	mux.Handle("GET /", staticHandler(opts.Logger, opts.UI))

	// The panel has no login, so a page on another site must not be able to
	// send writes through the browser of somebody on the home network.
	// CrossOriginProtection rejects such requests with 403.
	protection := http.NewCrossOriginProtection()
	return securityHeaders(protection.Handler(mux))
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
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Code: code, Message: message})
}

// clusterError logs the technical cause and gives the user a readable one.
func (a *api) clusterError(w http.ResponseWriter, what string, err error) {
	a.log.Error(what, "err", err)
	writeError(w, http.StatusBadGateway, "cluster_unavailable",
		"Nie udało się odczytać danych z klastra. Szczegóły są w logu panelu.")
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
