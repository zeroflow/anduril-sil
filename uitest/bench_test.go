//go:build uitest

// SPDX-License-Identifier: GPL-3.0-or-later

package uitest

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/zeroflow/anduril-sil/ui"
)

// bench is a fake instance: it speaks docs/web-api.md, keeps what the page sent, and can lose or
// silence its streams. Its light shines at 800 lm from 2 s on.
type bench struct {
	t    *testing.T
	addr string
	srv  *http.Server

	mu      sync.Mutex
	session string
	now     int64 // us
	down    bool
	closed  bool // tailcap
	cell    string
	soc     float64
	peak    any
	edges   []bool
	posts   []string
	windows []string
	conns   map[*websocket.Conn]bool
	refuse  bool
	mute    bool
	busy    bool
	late    time.Duration // replies to the button arrive that much later
	noBuild bool          // a change of the light fails
	nulls   bool

	target   string
	led      string
	perLED   float64 // A through the LED
	count    int     // LEDs; 0: one
	ui       any
	speed    float64
	rate     float64
	offset   float64
	switchTo map[string]any // switching
	switchEr map[string]any // switch_error
}

var columns = []string{"t", "lumens", "head_c", "driver_c", "cell_v", "cell_a", "led_a", "level", "button"}

func startBench(t *testing.T) *bench {
	t.Helper()
	b := &bench{t: t, session: "s1", now: 4_000_000, closed: true, target: "hank/emisar-d1v2/nofet", led: "own-led", perLED: 2.9, ui: "advanced", speed: 1, rate: 1, cell: "sony-vtc6", soc: 0.9, peak: 1600, conns: map[*websocket.Conn]bool{}}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(ui.FS()))
	mux.HandleFunc("GET /ws", b.stream)
	mux.HandleFunc("GET /api/v1/catalog", b.catalog)
	mux.HandleFunc("GET /api/v1/history", b.history)
	mux.HandleFunc("GET /api/v1/recording", b.recording)
	mux.HandleFunc("POST /api/v1/{op}", b.post)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b.addr = ln.Addr().String()
	b.srv = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self' ws://"+r.Host)
		mux.ServeHTTP(w, r)
	})}
	go func() { _ = b.srv.Serve(ln) }()
	t.Cleanup(func() { b.drop(true); _ = b.srv.Close() })
	return b
}

func (b *bench) url() string { return "http://" + b.addr + "/" }

func (b *bench) row(t int64) []any {
	if b.nulls {
		return []any{t, nil, nil, nil, nil, nil, nil, nil, 0}
	}
	lm, level := 0.0, 0
	if t >= 2_000_000 && b.closed {
		lm, level = 800, 130
	}
	btn := 0
	if b.down {
		btn = 1
	}
	return []any{t, lm, 30.5, 33, 4.0, 2.6, 3.1, level, btn}
}

func (b *bench) state() map[string]any {
	r := b.row(b.now)
	st := map[string]any{
		"session": b.session, "instance": "t", "target": b.target, "switching": b.switchTo, "switch_error": b.switchEr, "backend": "host", "commit": "",
		"t": b.now, "phase": "ready", "mode": "realtime", "paused": false, "speed": b.speed, "rate": b.rate, "lag_us": 0, "behind_us": 0,
		"boots": 1, "last_end": nil, "tailcap": "closed",
		"button":   map[string]any{"down": b.down, "since_t": 0},
		"firmware": map[string]any{"state": "steady_state", "level": r[7], "volts_v": nil, "temp_c": nil, "sleep": 0, "ui": b.ui},
		"light": map[string]any{"lumens": r[1], "lumens_peak": b.peak, "i_led_a": r[6], "i_led_cmd_a": r[6], "channels": map[string]any{},
			"leds": []any{map[string]any{"model": b.led, "name": "Maker " + b.led, "count": b.leds(), "channels": []any{"linear"}, "per_led_a": b.perLED, "range": b.ledRange(), "rated_a": 3.0, "over_rated": b.perLED > 3.03}}},
		"heat": map[string]any{"head_c": r[2], "driver_c": r[3], "sensor_c": 31.7, "ambient_c": 23, "sensor_offset_c": b.offset},
		"cell": map[string]any{"id": b.cell, "soc": b.soc, "volts_v": r[4], "i_a": r[5]},
		"aux":  map[string]any{"r": "off", "g": "high", "b": "off", "pwm": nil}, "aux1": nil,
		"clicks": []any{map[string]any{"n": 1, "seq": "3C", "t": 1_500_000, "end_t": 1_900_000, "open": false, "powered": true}},
		"marks":  []any{map[string]any{"n": 1, "t": 0, "k": "boot", "text": "boot 1"}},
	}
	if b.nulls {
		st["cell"], st["aux"] = nil, nil
		st["heat"] = map[string]any{"head_c": nil, "driver_c": nil, "sensor_c": 25, "ambient_c": nil}
	}
	if !b.closed {
		st["tailcap"], st["phase"] = "open", "off"
	}
	return st
}

func (b *bench) ledRange() string {
	switch {
	case b.perLED <= 4:
		return "datasheet"
	case b.perLED <= 6:
		return "tested"
	}
	return "beyond"
}

func (b *bench) stream(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	refuse := b.refuse
	b.mu.Unlock()
	if refuse {
		http.Error(w, "gone", http.StatusServiceUnavailable)
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	b.mu.Lock()
	b.conns[ws] = true
	snap, _ := json.Marshal(map[string]any{"k": "snapshot", "state": b.state(), "columns": columns, "sample_us": 20000})
	b.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	held := false
	defer func() {
		b.mu.Lock()
		delete(b.conns, ws)
		if held {
			b.down = false
		}
		b.mu.Unlock()
	}()
	_ = ws.Write(ctx, websocket.MessageText, snap)
	go func() {
		for ctx.Err() == nil {
			pause(50 * time.Millisecond)
			b.mu.Lock()
			if b.mute {
				b.mu.Unlock()
				continue
			}
			rows := [][]any{b.row(b.now + 20000), b.row(b.now + 40000)}
			b.now += 40000
			msg, _ := json.Marshal(map[string]any{"k": "live", "state": b.state(), "samples": rows})
			b.mu.Unlock()
			_ = ws.Write(ctx, websocket.MessageText, msg)
		}
	}()
	for {
		_, raw, err := ws.Read(ctx)
		if err != nil {
			return
		}
		var m struct {
			K    string `json:"k"`
			Down bool   `json:"down"`
			ID   int    `json:"id"`
		}
		_ = json.Unmarshal(raw, &m)
		b.mu.Lock()
		var reply map[string]any
		if m.Down && b.busy {
			reply = map[string]any{"k": "error", "id": m.ID, "error": map[string]any{"code": "button_busy", "message": "the button is down already"}}
		} else {
			b.edges = append(b.edges, m.Down)
			b.down, held = m.Down, m.Down
			reply = map[string]any{"k": "ack", "id": m.ID, "t": b.now}
		}
		late := b.late
		b.mu.Unlock()
		out, _ := json.Marshal(reply)
		if late == 0 {
			_ = ws.Write(ctx, websocket.MessageText, out)
			continue
		}
		go func() {
			pause(late)
			_ = ws.Write(ctx, websocket.MessageText, out)
		}()
	}
}

// drop cuts every stream; refuse keeps new ones out.
func (b *bench) drop(refuse bool) {
	b.mu.Lock()
	b.refuse = refuse
	conns := b.conns
	b.conns = map[*websocket.Conn]bool{}
	b.mu.Unlock()
	for c := range conns {
		_ = c.CloseNow()
	}
}

// goOn ends the present light as the bench does for a change: a stopped with restart, then nobody answers.
func (b *bench) goOn(target string) {
	b.mu.Lock()
	b.refuse = true
	msg, _ := json.Marshal(map[string]any{"k": "stopped", "restart": target})
	for c := range b.conns {
		_ = c.Write(context.Background(), websocket.MessageText, msg)
	}
	b.mu.Unlock()
	pause(50 * time.Millisecond)
	b.drop(true)
}

func (b *bench) set(f func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	f()
}

func (b *bench) leds() int { return max(b.count, 1) }

func (b *bench) sent() []bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]bool(nil), b.edges...)
}

func (b *bench) posted() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.posts...)
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (b *bench) catalog(w http.ResponseWriter, _ *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	id, name := "emisar-d1v2-nofet", "Emisar D1 (linear)"
	recs := recording1
	if b.led != "own-led" {
		recs = []any{}
	}
	led := func(id, typ string, own bool) map[string]any {
		tier, note := "measured", "Measured: with this LED."
		if !own {
			tier, note = "derived", "Derived: with another LED."
		}
		return map[string]any{"id": id, "tier": tier, "tier_note": note, "name": "Maker " + typ, "maker": "Maker", "house_brand": own, "type": typ, "voltage_v": 3, "rated_a": 3.0, "datasheet_to_a": 4.0, "tested_to_a": 6.0, "default": own,
			"sources": []any{map[string]any{"kind": "datasheet", "document": "Sheet 1", "revision": "Rev 2", "url": "https://example.com/sheet.pdf", "from_a": 0, "to_a": 4.0},
				map[string]any{"kind": "test", "document": "somebody's test", "url": "javascript:alert(1)", "from_a": 4.0, "to_a": 6.0}}}
	}
	if b.target == "hank/emisar-d4v2" {
		id, name = "emisar-d4v2", "Emisar D4v2 (FET+1)"
	}
	answer(w, 200, map[string]any{
		"light": map[string]any{"id": id, "name": name, "target": b.target,
			"led": map[string]any{"model": b.led, "count": 1}, "leds": []any{map[string]any{"model": b.led, "count": 1, "channels": []any{"linear"}}}, "channels": []any{}, "aux": map[string]any{"place": "button"}, "aux1": nil,
			"fresh_ui": "simple", "lumens": map[string]any{"estimate": true, "basis": "a bench test of the LED, less 15 % for the optic"}, "measured": map[string]any{"sensor_offset_c": -8.1, "source": "docs/hardware-checks/d1v2.md"}},
		"leds":  []any{led("own-led", "SFT-40", true), led("other-led", "519A", false)},
		"cells": []any{map[string]any{"id": "sony-vtc6", "form_factor": "18650", "capacity_ah": 3.0, "full_v": 4.2, "default": true}, map[string]any{"id": "other-18650", "form_factor": "18650", "capacity_ah": 2.0, "full_v": 4.2, "default": false}},
		"lights": []any{map[string]any{"id": "emisar-d1v2-nofet", "name": "Emisar D1 (linear)", "brand": "Emisar", "tier": "measured", "target": "hank/emisar-d1v2/nofet", "running": []any{map[string]any{"instance": "t", "url": b.url()}}, "command": ""},
			map[string]any{"id": "emisar-d4v2", "name": "Emisar D4v2 (FET+1)", "brand": "Emisar", "tier": "measured", "target": "hank/emisar-d4v2", "running": []any{}, "command": "asil up NAME --target hank/emisar-d4v2 --web"}},
		"recordings": recs,
	})
}

var recording1 = []any{map[string]any{"id": "r1", "title": "turbo run", "date": "2026-12-31", "level": 130, "start_s": 50.0, "end_s": 60.0, "note": "", "doc": ""}}

func (b *bench) history(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.windows = append(b.windows, r.URL.Query().Get("window_s"))
	rows := [][]any{}
	for t := int64(0); t <= b.now; t += 20000 {
		rows = append(rows, b.row(t))
	}
	answer(w, 200, map[string]any{"session": b.session, "t": b.now, "sample_us": 20000, "columns": columns, "samples": rows,
		"marks": []any{map[string]any{"n": 1, "t": 0, "k": "boot", "text": "boot 1"}}})
}

func (b *bench) recording(w http.ResponseWriter, _ *http.Request) {
	answer(w, 200, map[string]any{"id": "r1", "title": "turbo run", "level": 130, "start_s": 50.0, "end_s": 60.0, "dark_lux": 0.5, "ref_lux": 400,
		"columns": []string{"t_s", "light_pct", "lux", "head_c", "air_c"},
		"samples": [][]any{{-1, 0, 0.5, 23, 23}, {0, 101, 404, 23, 23}, {1, 100, 400, 24, 23}, {5, 90, 360, nil, nil}}})
}

func (b *bench) post(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	b.mu.Lock()
	defer b.mu.Unlock()
	op := r.PathValue("op")
	b.posts = append(b.posts, op+" "+string(raw))
	var body struct {
		Target  string   `json:"target"`
		LED     string   `json:"led"`
		Battery string   `json:"battery"`
		Soc     *float64 `json:"soc"`
		Closed  bool     `json:"closed"`
		Values  [][]any  `json:"values"`
	}
	_ = json.Unmarshal(raw, &body)
	switch op {
	case "light":
		if b.noBuild {
			b.switchEr = map[string]any{"target": body.Target, "code": "build_failed", "message": "cannot build"}
			answer(w, 500, map[string]any{"error": map[string]any{"code": "build_failed", "message": "cannot build",
				"detail": map[string]any{"tail": "first line\nfork checkout not found\n"}}})
			return
		}
		b.switchTo, b.switchEr = map[string]any{"target": body.Target, "phase": "building"}, nil
		if body.Target == "" {
			b.switchTo = map[string]any{"target": b.target, "led": body.LED, "phase": "building"}
		}
	case "cell":
		b.cell, b.soc = body.Battery, *body.Soc
	case "tailcap":
		b.closed = body.Closed
	case "set":
		if body.Values[0][0] == "sensor_offset" {
			b.offset = body.Values[0][1].(float64)
			break
		}
		answer(w, 400, map[string]any{"error": map[string]any{"code": "value_out_of_range", "message": "ambient is out of range"}})
		return
	}
	answer(w, 200, map[string]any{"t": b.now})
}
