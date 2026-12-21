// Package web exposes the built frontend to the Go binary.
//
// Vite writes the production build to web/dist. The Go embed directive can
// only reach files at or below the package directory, which is why this tiny
// package lives next to package.json instead of under internal/.
package web

import (
	"embed"
	"io/fs"
)

// The "all:" prefix also embeds files starting with "." or "_". We need it
// for dist/.gitkeep, which keeps the directory present in git so that the Go
// code compiles before the frontend is built.
//
//go:embed all:dist
var dist embed.FS

// Dist returns the built frontend with dist/ as its root.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		// fs.Sub only fails for an invalid path, and "dist" is a constant.
		panic(err)
	}
	return sub
}
