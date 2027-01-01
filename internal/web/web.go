// SPDX-License-Identifier: GPL-3.0-or-later

// Package web is the optional web front door of an instance (asil up --web): the page, the
// control API and the page's stream /ws. docs/web-api.md is its contract.
//
// The listener has no authentication. What protects the instance is the guard (guard.go),
// the limits of the listener (listener.go) and that operations marked Local are refused.
//
// Adapted from esphome-sil internal/web at commit ae2823b.
package web

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/control"
)

// Bench is the instance as the web handler needs it.
type Bench interface {
	control.Control
	// StreamLive sends the messages of the page's stream until ctx ends or the instance stops.
	StreamLive(ctx context.Context, send func(v any) error) error
	// Hold presses the button for holder, Release lets go if holder still holds it.
	Hold(ctx context.Context, holder int64) (t int64, err error)
	Release(ctx context.Context, holder int64) (t int64, err error)
}

// Options configure NewHandler.
type Options struct {
	// Static is the page file system (ui.FS(), or a directory during development).
	Static fs.FS
	// Clock times the websocket; the real clock when nil.
	Clock clock.Clock
	// Log receives connection-level notes; the default logger when nil.
	Log *slog.Logger
}

// NewHandler serves the page, /ws and the control API of b over the web listener.
func NewHandler(b Bench, o Options) http.Handler {
	if o.Clock == nil {
		o.Clock = clock.NewReal()
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	mux := http.NewServeMux()
	budget := &streamBudget{}
	mux.Handle("/api/v1/", control.NewWebHandler(cappedWatch{Control: b, budget: budget}))
	mux.Handle("GET /ws", newWS(b, o, budget))
	mux.Handle("/", staticHandler(o.Static))
	return mux
}

// staticHandler serves the page files for GET and HEAD and answers 405 for every other method.
func staticHandler(static fs.FS) http.Handler {
	if static == nil {
		return http.NotFoundHandler()
	}
	files := http.FileServerFS(static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			control.WriteError(w, http.StatusMethodNotAllowed,
				apperr.Failed("invalid_argument", "the page is read-only: only GET and HEAD are served here",
					map[string]any{"method": r.Method}))
			return
		}
		files.ServeHTTP(w, r)
	})
}
