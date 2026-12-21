package server

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
)

// notBuiltPage is served when the binary was compiled without a frontend
// build, which is normal while developing with the Vite dev server.
const notBuiltPage = `coreui: the frontend is not built into this binary.

During development open the Vite dev server instead (task dev).
For a single binary run: task build
`

// staticHandler serves the embedded frontend.
func staticHandler(logger *slog.Logger, ui fs.FS) http.Handler {
	if _, err := fs.Stat(ui, "index.html"); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			logger.Warn("cannot read embedded frontend", "err", err)
		}
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(notBuiltPage))
		})
	}

	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Vite puts a content hash in every file name under assets/, so those
		// files never change and the browser may keep them forever.
		// index.html must always be revalidated to pick up a new build.
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}
