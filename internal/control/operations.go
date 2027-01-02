// SPDX-License-Identifier: GPL-3.0-or-later

package control

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/zeroflow/anduril-sil/internal/apperr"
)

// Operation is one row of the control API. The table Operations is the
// identity of the API: the socket handler (NewHandler) reads it, and so does
// the CLI test that proves every row has an `asil` command. No route exists
// outside the table.
type Operation struct {
	// Name is the operation's identifier, unique in the table.
	Name string
	// Method and Path are the net/http ServeMux pattern parts.
	Method, Path string
	// Transport is how the reply travels: "json" (one value) or "ndjson".
	Transport string
	// CLI is a working `asil` invocation of the same operation (without the
	// leading "asil").
	CLI string
	// Local keeps the operation off the web listener.
	Local bool

	handler func(Control) http.HandlerFunc
}

// Operations is the control API (design D2), one row per operation.
var Operations = []Operation{
	{Name: "status", Method: "GET", Path: "/api/v1/status", Transport: "json", CLI: "status", handler: opStatus},
	{Name: "down", Method: "POST", Path: "/api/v1/down", Transport: "json", CLI: "down", Local: true, handler: opDown},
	{Name: "set", Method: "POST", Path: "/api/v1/set", Transport: "json", CLI: "set vbat=3.2", handler: opSet},
	{Name: "press", Method: "POST", Path: "/api/v1/press", Transport: "json", CLI: "press 1C", handler: opPress},
	{Name: "step", Method: "POST", Path: "/api/v1/step", Transport: "json", CLI: "step 1s", handler: opStep},
	{Name: "watch", Method: "GET", Path: "/api/v1/watch", Transport: "ndjson", CLI: "watch", handler: opWatch},
	{Name: "live", Method: "GET", Path: "/api/v1/live", Transport: "json", CLI: "live", handler: opLive},
	{Name: "history", Method: "GET", Path: "/api/v1/history", Transport: "json", CLI: "history --window 60s", handler: opHistory},
	{Name: "catalog", Method: "GET", Path: "/api/v1/catalog", Transport: "json", CLI: "catalog", handler: opCatalog},
	{Name: "recording", Method: "GET", Path: "/api/v1/recording", Transport: "json", CLI: "recording d1v2-turbo-run3", handler: opRecording},
	{Name: "tailcap", Method: "POST", Path: "/api/v1/tailcap", Transport: "json", CLI: "tailcap open", handler: opTailcap},
	{Name: "cell", Method: "POST", Path: "/api/v1/cell", Transport: "json", CLI: "cell sony-vtc6 --soc 0.8", handler: opCell},
	{Name: "pause", Method: "POST", Path: "/api/v1/pause", Transport: "json", CLI: "pause", handler: opTime("pause")},
	{Name: "resume", Method: "POST", Path: "/api/v1/resume", Transport: "json", CLI: "resume", handler: opTime("resume")},
	{Name: "light", Method: "POST", Path: "/api/v1/light", Transport: "json", CLI: "light hank/emisar-d4v2", handler: opLight},
	{Name: "speed", Method: "POST", Path: "/api/v1/speed", Transport: "json", CLI: "speed 5", handler: opSpeed},
}

func init() {
	names := map[string]bool{}
	patterns := map[string]bool{}
	for _, op := range Operations {
		pat := op.Method + " " + op.Path
		if names[op.Name] || patterns[pat] || op.handler == nil {
			panic("control.Operations: duplicate or incomplete row " + op.Name + " (" + pat + ")")
		}
		names[op.Name], patterns[pat] = true, true
	}
}

// decodeBody reads one JSON value (64 KiB at most, unknown fields refused,
// nothing after it) into v.
func decodeBody(r *http.Request, v any, want string) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil {
		return apperr.Failed("invalid_argument", "cannot read the request body: "+err.Error(), nil)
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return apperr.Failed("invalid_argument", "bad request body, want "+want+": "+err.Error(), nil)
	}
	if _, err := dec.Token(); err != io.EOF {
		return apperr.Failed("invalid_argument", "bad request body: unexpected data after the JSON value", nil)
	}
	return nil
}

func opStatus(c Control) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st, err := c.Status(r.Context())
		reply(w, st, err)
	}
}

func opDown(c Control) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res, err := c.Down(r.Context())
		reply(w, res, err)
	}
}

func opSet(c Control) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req SetRequest
		if err := decodeBody(r, &req, `{"values": [["ch", v], ...]}`); err != nil {
			reply(w, nil, err)
			return
		}
		if err := req.Validate(); err != nil {
			reply(w, nil, err)
			return
		}
		res, err := c.Set(r.Context(), req)
		reply(w, res, err)
	}
}

func opPress(c Control) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req PressRequest
		if err := decodeBody(r, &req, `{"seq": "1C", "press_ms": N, "gap_ms": N, "hold_ms": N}`); err != nil {
			reply(w, nil, err)
			return
		}
		if _, err := req.Edges(); err != nil {
			reply(w, nil, err)
			return
		}
		res, err := c.Press(r.Context(), req)
		reply(w, res, err)
	}
}

func opStep(c Control) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req StepRequest
		if err := decodeBody(r, &req, `{"us": N}`); err != nil {
			reply(w, nil, err)
			return
		}
		if err := req.Validate(); err != nil {
			reply(w, nil, err)
			return
		}
		res, err := c.Step(r.Context(), req)
		reply(w, res, err)
	}
}

func opWatch(c Control) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req WatchRequest
		q := r.URL.Query()
		if k := q.Get("kind"); k != "" {
			req.Kinds = strings.Split(k, ",")
		}
		req.Ch = q.Get("ch")
		if err := req.Validate(); err != nil {
			reply(w, nil, err)
			return
		}
		streamNDJSON(w, func(send func(any) error) error { return c.Watch(r.Context(), req, send) })
	}
}

func opLive(c Control) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res, err := c.Live(r.Context())
		reply(w, res, err)
	}
}

func opHistory(c Control) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req := HistoryRequest{WindowS: DefaultWindow, Points: DefaultPoints}
		q := r.URL.Query()
		var err error
		if s := q.Get("window_s"); s != "" {
			if req.WindowS, err = strconv.ParseFloat(s, 64); err != nil {
				reply(w, nil, apperr.Failed("invalid_argument", "window_s is not a number", map[string]any{"window_s": s}))
				return
			}
		}
		if s := q.Get("points"); s != "" {
			if req.Points, err = strconv.Atoi(s); err != nil {
				reply(w, nil, apperr.Failed("invalid_argument", "points is not an integer", map[string]any{"points": s}))
				return
			}
		}
		if err := req.Validate(); err != nil {
			reply(w, nil, err)
			return
		}
		res, err := c.History(r.Context(), req)
		reply(w, res, err)
	}
}

func opCatalog(c Control) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res, err := c.Catalog(r.Context())
		reply(w, res, err)
	}
}

func opRecording(c Control) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "" {
			reply(w, nil, apperr.Failed("invalid_argument", "recording needs an id", nil))
			return
		}
		res, err := c.Recording(r.Context(), id)
		reply(w, res, err)
	}
}

// opBody is the handler of a POST operation: decode, validate, call.
func opBody[Req interface{ Validate() error }, Res any](want string, call func(Control, context.Context, Req) (Res, error)) func(Control) http.HandlerFunc {
	return func(c Control) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var req Req
			if err := decodeBody(r, &req, want); err != nil {
				reply(w, nil, err)
				return
			}
			if err := req.Validate(); err != nil {
				reply(w, nil, err)
				return
			}
			res, err := call(c, r.Context(), req)
			reply(w, res, err)
		}
	}
}

var (
	opTailcap = opBody(`{"closed": true}`, Control.Tailcap)
	opCell    = opBody(`{"battery": "ID", "soc": 0.8}`, Control.Cell)
	opLight   = opBody(`{"target": "..."} or {"led": "..."}`, Control.Light)
	opSpeed   = opBody(`{"speed": N}`, Control.Speed)
)

func opTime(name string) func(Control) http.HandlerFunc {
	call := Control.Pause
	if name == "resume" {
		call = Control.Resume
	}
	return func(c Control) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var req struct{}
			if err := decodeBody(r, &req, "{}"); err != nil {
				reply(w, nil, err)
				return
			}
			res, err := call(c, r.Context())
			reply(w, res, err)
		}
	}
}
