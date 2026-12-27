// Package webui embeds the built frontend (see web/).
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

func Assets() (fs.FS, error) { return fs.Sub(dist, "dist") }
