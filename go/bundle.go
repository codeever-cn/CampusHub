//go:build bundle

package main

import (
	"embed"
	"io/fs"
)

//go:embed dist/student dist/admin
var bundled embed.FS

func init() {
	pages, _ = fs.Sub(bundled, "dist")
}
