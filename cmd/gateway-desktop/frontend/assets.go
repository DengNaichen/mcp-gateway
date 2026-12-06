// Package frontend contains the compiled desktop UI.
package frontend

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed all:web
var files embed.FS

func Assets() (fs.FS, error) {
	if _, err := fs.Stat(files, "web/dist/index.html"); err != nil {
		return nil, fmt.Errorf("desktop frontend missing: build using make dev, make desktop or make package: %w", err)
	}
	return fs.Sub(files, "web/dist")
}
