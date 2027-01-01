// SPDX-License-Identifier: GPL-3.0-or-later

// Package ui embeds the web page of `asil up --web`: plain HTML, CSS and JavaScript modules, no
// build step, no external reference. The structure follows esphome-sil's ui package.
package ui

import (
	"embed"
	"io/fs"
)

//go:embed all:web
var webFS embed.FS

// FS is the page's file system, rooted at the web directory (index.html at its top).
func FS() fs.FS {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err) // the directory is embedded above; this cannot happen
	}
	return sub
}
