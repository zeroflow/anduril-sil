// SPDX-License-Identifier: GPL-3.0-or-later

// Package control is the control API of one asil instance: the Status
// schema, the request and result types, the Control interface the
// supervisor implements, the HTTP handler that exposes it on the instance's
// Unix socket and the client the CLI uses.
//
// Copied from esphome-sil internal/control at commit 5e52905 (transport,
// operations table, client, NDJSON stream relay), with the anduril-sil
// routes of design D2 and without the fan, fault, history, logs and LAN
// parts.
package control

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/events"
	"github.com/zeroflow/anduril-sil/internal/instance"
)

// SchemaVersion is the Status.Schema value written by this version.
const SchemaVersion = 1

// Phase values of Status.Phase.
const (
	PhaseStarting = "starting"
	PhaseReady    = "ready"
	PhaseOff      = "off" // no power: the tailcap is open
	PhaseHalted   = "halted"
	PhaseStopping = "stopping"
)

// Time modes of Status.Mode.
const (
	ModeRealtime = "realtime"
	ModeManual   = "manual"
)

// Status is the view of a running instance.
type Status struct {
	Schema   int    `json:"schema"`
	Instance string `json:"instance"`
	PID      int    `json:"pid"`
	Phase    string `json:"phase"`
	// Target and Commit come from the firmware's hello ("" before the first).
	Target string `json:"target"`
	Commit string `json:"commit"`
	// Backend is host or avr, or empty when up did not know it (--fw).
	Backend string  `json:"backend"`
	Mode    string  `json:"mode"`
	Speed   float64 `json:"speed"`
	// T is the instance's sim time in µs.
	T int64 `json:"t"`
	// Inputs are the current input values; Outputs the latest value of
	// every output channel that has reported one.
	Inputs  map[string]float64 `json:"inputs"`
	Outputs map[string]float64 `json:"outputs"`
	// Boots counts firmware processes that completed the handshake; FwPID
	// is the current firmware process (0 when none runs).
	Boots int `json:"boots"`
	FwPID int `json:"fw_pid"`
	// LastEnd is the last firmware end, if there was one.
	LastEnd *End `json:"last_end"`
	// LagUs is how far sim time is behind its wall-clock target (realtime);
	// SkippedUs is the sim time skipped by moving the target after a lag
	// above the limit.
	LagUs     int64 `json:"lag_us"`
	SkippedUs int64 `json:"skipped_us"`
	// Plant is the plant's state; nil (null) when the instance runs
	// without one.
	Plant *PlantStatus `json:"plant"`
	// Paused and Tailcap ("open") are there only while they say something.
	Paused  bool   `json:"paused,omitempty"`
	Tailcap string `json:"tailcap,omitempty"`
	// Web is where the page is served; nil without --web.
	Web *instance.WebInfo `json:"web,omitempty"`
}

// PlantStatus is the plant part of Status (asil-instance "Plant state in
// status"): the models, the ambient temperature and the latest value of
// every plant.* channel.
type PlantStatus struct {
	Light     string  `json:"light"`
	LightName string  `json:"light_name"`
	LED       string  `json:"led"`
	LEDName   string  `json:"led_name"`
	Tier      string  `json:"tier"` // measured, derived or estimated: how much of the light with this LED was measured
	Battery   string  `json:"battery"`
	Ambient   float64 `json:"ambient"`
	ILedCmd   float64 `json:"i_led_cmd"`
	ILed      float64 `json:"i_led"`
	Lumens    float64 `json:"lumens"`
	VBat      float64 `json:"vbat"`
	IBat      float64 `json:"i_bat"`
	SOC       float64 `json:"soc"`
	THead     float64 `json:"t_head"`
	TDriver   float64 `json:"t_driver"`
}

// Fold sets the field of a plant.* channel (others are ignored).
func (p *PlantStatus) Fold(ch string, v float64) {
	switch ch {
	case "plant.i_led_cmd":
		p.ILedCmd = v
	case "plant.i_led":
		p.ILed = v
	case "plant.lumens":
		p.Lumens = v
	case "plant.vbat":
		p.VBat = v
	case "plant.i_bat":
		p.IBat = v
	case "plant.soc":
		p.SOC = v
	case "plant.t_head":
		p.THead = v
	case "plant.t_driver":
		p.TDriver = v
	}
}

// End is how a firmware process ended.
type End struct {
	Reason string `json:"reason"`
	T      int64  `json:"t"`
	Status int    `json:"status"`
}

// DownResult is the outcome of stopping an instance.
type DownResult struct {
	Instance string `json:"instance"`
	Stopped  bool   `json:"stopped"`
}

// Input channels and their ranges (asil-sim-control "Set inputs" and
// "Ambient temperature"). vbat and temp go to the firmware unless a plant
// drives them; ambient goes to the plant.
var Inputs = []InputRange{
	{"vbat", 0, 10},
	{"temp", -40, 150},
	{"button", 0, 1},
	{"ambient", -40, 60},
	{"sensor_offset", -10, 10},
}

// InputRange is the valid range of one input channel.
type InputRange struct {
	Ch       string
	Min, Max float64
}

// CheckInput answers unknown_channel or value_out_of_range for one value.
func CheckInput(ch string, v float64) error {
	for _, in := range Inputs {
		if in.Ch != ch {
			continue
		}
		if v != v || v < in.Min || v > in.Max || (ch == "button" && v != 0 && v != 1) {
			want := fmt.Sprintf("%g to %g", in.Min, in.Max)
			if ch == "button" {
				want = "0 or 1"
			}
			return apperr.Failed("value_out_of_range", fmt.Sprintf("%s=%s is out of range (%s)", ch, events.FormatV(v), want),
				map[string]any{"ch": ch, "v": v, "min": in.Min, "max": in.Max})
		}
		return nil
	}
	names := make([]string, len(Inputs))
	for i, in := range Inputs {
		names[i] = in.Ch
	}
	return apperr.Failed("unknown_channel", fmt.Sprintf("unknown input channel %q; known: %s", ch, strings.Join(names, ", ")),
		map[string]any{"ch": ch, "known": names})
}

// Value is one input value; it travels as the pair [ch, v].
type Value struct {
	Ch string
	V  float64
}

// MarshalJSON writes [ch, v].
func (v Value) MarshalJSON() ([]byte, error) { return json.Marshal([]any{v.Ch, v.V}) }

// UnmarshalJSON reads [ch, v].
func (v *Value) UnmarshalJSON(b []byte) error {
	var pair []json.RawMessage
	if err := json.Unmarshal(b, &pair); err != nil || len(pair) != 2 {
		return errors.New(`a value is ["ch", number]`)
	}
	if err := json.Unmarshal(pair[0], &v.Ch); err != nil {
		return errors.New(`a value is ["ch", number]`)
	}
	if err := json.Unmarshal(pair[1], &v.V); err != nil {
		return errors.New(`a value is ["ch", number]`)
	}
	return nil
}

// SetRequest is the body of POST /api/v1/set: values applied in order at
// one sim time.
type SetRequest struct {
	Values []Value `json:"values"`
}

// Validate checks every value (all or nothing).
func (r SetRequest) Validate() error {
	if len(r.Values) == 0 {
		return apperr.Failed("invalid_argument", "set needs at least one CH=V", nil)
	}
	for _, v := range r.Values {
		if err := CheckInput(v.Ch, v.V); err != nil {
			return err
		}
	}
	return nil
}

// SetResult reports the sim time at which the values took effect.
type SetResult struct {
	T      int64   `json:"t"`
	Values []Value `json:"values"`
}

// Press defaults and bounds (asil-sim-control "Press with click notation").
const (
	DefaultPressMs = 60
	DefaultGapMs   = 120
	DefaultHoldMs  = 500
	MaxPressPartMs = 60_000
	MaxClicks      = 20
)

// PressRequest is the body of POST /api/v1/press.
type PressRequest struct {
	Seq     string `json:"seq"`
	PressMs int64  `json:"press_ms"`
	GapMs   int64  `json:"gap_ms"`
	HoldMs  int64  `json:"hold_ms"`
}

// Edge is one button change of a press, at Offset µs from its start.
type Edge struct {
	Offset int64
	V      float64
}

// Edges parses the click notation (NC, NH with N 1..20) and returns the
// button edges, or invalid_argument.
func (r PressRequest) Edges() ([]Edge, error) {
	bad := func(why string) error {
		return apperr.Failed("invalid_argument", fmt.Sprintf("bad press sequence %q: %s (use NC for N clicks or NH for N-1 clicks and a hold, N 1..%d)", r.Seq, why, MaxClicks),
			map[string]any{"seq": r.Seq})
	}
	for name, ms := range map[string]int64{"press": r.PressMs, "gap": r.GapMs, "hold": r.HoldMs} {
		if ms < 1 || ms > MaxPressPartMs {
			return nil, apperr.Failed("invalid_argument", fmt.Sprintf("--%s must be between 1 ms and %d ms, got %d ms", name, MaxPressPartMs, ms),
				map[string]any{name + "_ms": ms})
		}
	}
	s := r.Seq
	if len(s) < 2 {
		return nil, bad("too short")
	}
	kind := s[len(s)-1]
	if kind != 'C' && kind != 'H' {
		return nil, bad("it must end in C or H")
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || s[0] == '+' || s[0] == '-' || s[0] == '0' {
		return nil, bad("N is not a number")
	}
	if n < 1 || n > MaxClicks {
		return nil, bad("N is out of range")
	}
	press, gap, hold := r.PressMs*1000, r.GapMs*1000, r.HoldMs*1000
	var edges []Edge
	at := int64(0)
	for i := 0; i < n; i++ {
		if i > 0 {
			at += gap
		}
		d := press
		if kind == 'H' && i == n-1 {
			d = hold
		}
		edges = append(edges, Edge{at, 1}, Edge{at + d, 0})
		at += d
	}
	return edges, nil
}

// PressResult reports a completed press: the sim times of its first press
// and its last release.
type PressResult struct {
	Seq    string `json:"seq"`
	FirstT int64  `json:"first_t"`
	LastT  int64  `json:"last_t"`
	Edges  int    `json:"edges"`
	T      int64  `json:"t"`
}

// MaxStep is the longest step.
const MaxStep = 24 * time.Hour

// StepRequest is the body of POST /api/v1/step.
type StepRequest struct {
	Us int64 `json:"us"`
}

// Validate answers invalid_argument unless 0 < us <= 24 h.
func (r StepRequest) Validate() error {
	if r.Us <= 0 || r.Us > MaxStep.Microseconds() {
		return apperr.Failed("invalid_argument", fmt.Sprintf("a step must be greater than 0 and at most %s", MaxStep),
			map[string]any{"us": r.Us})
	}
	return nil
}

// StepResult reports the sim time reached and the output changes on the way.
type StepResult struct {
	T          int64 `json:"t"`
	OutChanges int   `json:"out_changes"`
}

// SnapshotLine is the first line of a watch stream: the full state, with the
// seq of the last event it includes. The Status fields sit at its top level,
// exactly as `asil status` prints them.
type SnapshotLine struct {
	T   int64  `json:"t"`
	K   string `json:"k"` // always "snapshot"
	Seq uint64 `json:"seq"`
	Status
}

// StoppedLine is the last line of every stream: the instance stopped.
type StoppedLine struct {
	T int64  `json:"t"`
	K string `json:"k"` // always "stopped"
	// Restart is the target that the instance goes on with at once (asil light).
	Restart string `json:"restart,omitempty"`
}

// WatchRequest selects the events of a watch stream: kinds (empty = all)
// and a shell-style channel pattern for in and out events ("" = all). The
// snapshot, lagged and stopped lines always come.
type WatchRequest struct {
	Kinds []string
	Ch    string
}

// Validate answers invalid_argument for an unknown kind or a bad pattern.
func (r WatchRequest) Validate() error {
	if k := events.UnknownKind(r.Kinds); k != "" {
		return apperr.Failed("invalid_argument", fmt.Sprintf("unknown event kind %q; known: %s", k, strings.Join(events.Kinds, ", ")),
			map[string]any{"kind": k, "known": events.Kinds})
	}
	if r.Ch != "" {
		if _, err := path.Match(r.Ch, ""); err != nil {
			return apperr.Failed("invalid_argument", fmt.Sprintf("bad channel pattern %q", r.Ch), map[string]any{"ch": r.Ch})
		}
	}
	return nil
}

// Match reports whether ev passes the filter (kinds are checked by the
// broker subscription; this checks the channel of in and out events).
func (r WatchRequest) Match(ev events.Event) bool {
	if r.Ch == "" || (ev.K != "in" && ev.K != "out") {
		return true
	}
	ok, _ := path.Match(r.Ch, ev.Ch)
	return ok
}

// WatchPath is the request path of a watch stream (for Client.Stream).
func (r WatchRequest) WatchPath() string {
	q := url.Values{}
	if len(r.Kinds) > 0 {
		q.Set("kind", strings.Join(r.Kinds, ","))
	}
	if r.Ch != "" {
		q.Set("ch", r.Ch)
	}
	if len(q) == 0 {
		return "/api/v1/watch"
	}
	return "/api/v1/watch?" + q.Encode()
}

// Control is implemented by the supervisor (and by Client over the socket).
type Control interface {
	// Status returns the current status; it never waits for a grant.
	Status(ctx context.Context) (Status, error)
	// Down stops the instance; the reply is sent before the process exits.
	Down(ctx context.Context) (DownResult, error)
	// Set validates all values, then applies them at one sim time, in order.
	Set(ctx context.Context, r SetRequest) (SetResult, error)
	// Press applies a click sequence and returns after its last release.
	Press(ctx context.Context, r PressRequest) (PressResult, error)
	// Step advances sim time in manual mode.
	Step(ctx context.Context, r StepRequest) (StepResult, error)
	// Watch sends the snapshot line, then one value per event that passes
	// the filter, then the stopped line when the instance stops. It returns
	// when the instance stops, ctx ends or send fails. An error before the
	// first send becomes a normal error reply.
	Watch(ctx context.Context, r WatchRequest, send func(v any) error) error

	// Live and History are for the web page and answer wrong_mode without it.
	Live(ctx context.Context) (Live, error)
	History(ctx context.Context, r HistoryRequest) (HistoryResult, error)
	// Catalog lists lights, cells and recordings; Recording returns one of the latter.
	Catalog(ctx context.Context) (Catalog, error)
	Recording(ctx context.Context, id string) (Recording, error)
	// Tailcap cuts the power or gives it back; Cell swaps the cell.
	Tailcap(ctx context.Context, r TailcapRequest) (TailcapResult, error)
	Cell(ctx context.Context, r CellRequest) (CellResult, error)
	// Pause, Resume and Speed change how real time runs.
	Pause(ctx context.Context) (TimeResult, error)
	Resume(ctx context.Context) (TimeResult, error)
	Speed(ctx context.Context, r SpeedRequest) (TimeResult, error)
	Light(ctx context.Context, r LightRequest) (LightResult, error)
}

type errorBody struct {
	Error *apperr.Error `json:"error"`
}

// NewHandler exposes c over every row of Operations. An *apperr.Error
// becomes {"error":{...}} with HTTP 4xx (exit class 1) or 5xx (exit class 2).
func NewHandler(c Control) http.Handler {
	mux := http.NewServeMux()
	for _, op := range Operations {
		mux.HandleFunc(op.Method+" "+op.Path, op.handler(c))
	}
	return mux
}

// NewWebHandler is NewHandler for the web listener: a row marked Local answers 403
// operation_not_allowed there, and one request moves time by at most WebMaxStep.
func NewWebHandler(c Control) http.Handler {
	c = webLimits{c}
	mux := http.NewServeMux()
	for _, op := range Operations {
		h := op.handler(c)
		if op.Local {
			name := op.Name
			h = func(w http.ResponseWriter, _ *http.Request) {
				WriteError(w, http.StatusForbidden, apperr.Failed("operation_not_allowed",
					name+" is not served on the web port; use asil "+name, map[string]any{"operation": name}))
			}
		}
		mux.HandleFunc(op.Method+" "+op.Path, h)
	}
	return mux
}

// WebMaxStep is the longest step, and the longest press sequence, that the web listener
// takes: it has no login, and the driver serves nobody else during a step.
const WebMaxStep = time.Minute

type webLimits struct{ Control }

func tooLong(us int64) error {
	return apperr.Failed("invalid_argument", fmt.Sprintf("the web port takes at most %s of sim time per request; asil has no such limit", WebMaxStep),
		map[string]any{"us": us, "max_us": WebMaxStep.Microseconds()})
}

func (l webLimits) Step(ctx context.Context, r StepRequest) (StepResult, error) {
	if r.Us > WebMaxStep.Microseconds() {
		return StepResult{}, tooLong(r.Us)
	}
	return l.Control.Step(ctx, r)
}

func (l webLimits) Press(ctx context.Context, r PressRequest) (PressResult, error) {
	edges, err := r.Edges()
	if err != nil {
		return PressResult{}, err
	}
	if last := edges[len(edges)-1].Offset; last > WebMaxStep.Microseconds() {
		return PressResult{}, tooLong(last)
	}
	return l.Control.Press(ctx, r)
}

// WriteError replies err with the given HTTP status.
func WriteError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorBody{Error: apperr.AsError(err)})
}

// streamNDJSON answers 200 application/x-ndjson and runs fn, whose send
// writes one JSON value per line and flushes it at once. An error returned
// before the first send is replied as a normal JSON error; after it the
// stream just ends (the client treats an end without a stopped line as a
// lost connection).
func streamNDJSON(w http.ResponseWriter, fn func(send func(any) error) error) {
	fl, ok := w.(http.Flusher)
	if !ok {
		reply(w, nil, apperr.Infra("internal", "the control connection cannot stream", nil))
		return
	}
	started := false
	send := func(v any) error {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(v); err != nil {
			return err
		}
		if !started {
			w.Header().Set("Content-Type", "application/x-ndjson")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			started = true
		}
		if _, err := w.Write(buf.Bytes()); err != nil {
			return err
		}
		fl.Flush()
		return nil
	}
	if err := fn(send); err != nil && !started {
		reply(w, nil, err)
	}
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		ae := apperr.AsError(err)
		code := http.StatusInternalServerError
		if ae.Exit == apperr.ExitFailed {
			code = http.StatusBadRequest
		}
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(errorBody{Error: ae})
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// Listen creates the Unix socket at sockPath (replacing a stale file) with
// mode 0600.
func Listen(sockPath string) (net.Listener, error) {
	if err := os.Remove(sockPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, apperr.Infra("control_listen_failed", "cannot remove stale control socket", map[string]any{"path": sockPath, "error": err.Error()})
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sockPath, Net: "unix"})
	if err != nil {
		return nil, apperr.Infra("control_listen_failed", "cannot listen on the control socket", map[string]any{"path": sockPath, "error": err.Error()})
	}
	if err := os.Chmod(sockPath, 0o600); err != nil {
		_ = ln.Close()
		return nil, apperr.Infra("control_listen_failed", "cannot restrict the control socket to its owner", map[string]any{"path": sockPath, "error": err.Error()})
	}
	return ln, nil
}

// ServeListener serves h on ln until ctx is done, then shuts the server down
// gracefully (in-flight requests such as the response to Down are finished)
// and returns nil. The http.Server has a Handler only: the wall-clock lint
// bans the stdlib timeout fields.
func ServeListener(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := &http.Server{Handler: h}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	sctx, cancel := clock.WithTimeout(context.Background(), clock.NewReal(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		_ = srv.Close()
	}
	<-done
	return nil
}

// Client implements Control over a Unix socket.
type Client struct {
	sock string
	http *http.Client
}

// Dial returns a client for the control socket at sockPath. Nothing is
// connected until a call is made; request deadlines come from the caller's
// context (clock.WithTimeout).
func Dial(sockPath string) *Client {
	dialer := &net.Dialer{}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", sockPath)
		},
		DisableKeepAlives: true,
	}
	return &Client{sock: sockPath, http: &http.Client{Transport: tr}}
}

// Status implements Control.
func (c *Client) Status(ctx context.Context) (Status, error) {
	var st Status
	err := c.do(ctx, http.MethodGet, "/api/v1/status", nil, &st)
	return st, err
}

// Down implements Control.
func (c *Client) Down(ctx context.Context) (DownResult, error) {
	var res DownResult
	err := c.do(ctx, http.MethodPost, "/api/v1/down", nil, &res)
	return res, err
}

// Set implements Control.
func (c *Client) Set(ctx context.Context, r SetRequest) (SetResult, error) {
	var res SetResult
	err := c.post(ctx, "/api/v1/set", r, &res)
	return res, err
}

// Press implements Control.
func (c *Client) Press(ctx context.Context, r PressRequest) (PressResult, error) {
	var res PressResult
	err := c.post(ctx, "/api/v1/press", r, &res)
	return res, err
}

// Step implements Control.
func (c *Client) Step(ctx context.Context, r StepRequest) (StepResult, error) {
	var res StepResult
	err := c.post(ctx, "/api/v1/step", r, &res)
	return res, err
}

var _ Control = (*Client)(nil)

// Live implements Control.
func (c *Client) Live(ctx context.Context) (Live, error) {
	var res Live
	err := c.do(ctx, http.MethodGet, "/api/v1/live", nil, &res)
	return res, err
}

// History implements Control.
func (c *Client) History(ctx context.Context, r HistoryRequest) (HistoryResult, error) {
	var res HistoryResult
	err := c.do(ctx, http.MethodGet, r.Path(), nil, &res)
	return res, err
}

// Catalog implements Control.
func (c *Client) Catalog(ctx context.Context) (Catalog, error) {
	var res Catalog
	err := c.do(ctx, http.MethodGet, "/api/v1/catalog", nil, &res)
	return res, err
}

// Recording implements Control.
func (c *Client) Recording(ctx context.Context, id string) (Recording, error) {
	var res Recording
	err := c.do(ctx, http.MethodGet, "/api/v1/recording?id="+url.QueryEscape(id), nil, &res)
	return res, err
}

// Tailcap implements Control.
func (c *Client) Tailcap(ctx context.Context, r TailcapRequest) (TailcapResult, error) {
	var res TailcapResult
	err := c.post(ctx, "/api/v1/tailcap", r, &res)
	return res, err
}

// Cell implements Control.
func (c *Client) Cell(ctx context.Context, r CellRequest) (CellResult, error) {
	var res CellResult
	err := c.post(ctx, "/api/v1/cell", r, &res)
	return res, err
}

// Pause implements Control.
func (c *Client) Pause(ctx context.Context) (TimeResult, error) {
	var res TimeResult
	err := c.post(ctx, "/api/v1/pause", struct{}{}, &res)
	return res, err
}

// Resume implements Control.
func (c *Client) Resume(ctx context.Context) (TimeResult, error) {
	var res TimeResult
	err := c.post(ctx, "/api/v1/resume", struct{}{}, &res)
	return res, err
}

// Speed implements Control.
func (c *Client) Speed(ctx context.Context, r SpeedRequest) (TimeResult, error) {
	var res TimeResult
	err := c.post(ctx, "/api/v1/speed", r, &res)
	return res, err
}

// Light implements Control.
func (c *Client) Light(ctx context.Context, r LightRequest) (LightResult, error) {
	var res LightResult
	err := c.post(ctx, "/api/v1/light", r, &res)
	return res, err
}

// Watch implements Control: every line of the stream is handed to send as a
// json.RawMessage. It returns nil after the stopped line and
// control_unreachable when the stream ends without one.
func (c *Client) Watch(ctx context.Context, r WatchRequest, send func(v any) error) error {
	rc, err := c.Stream(ctx, r.WatchPath())
	if err != nil {
		return err
	}
	defer rc.Close()
	sc := bufio.NewScanner(rc)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	sc.Split(ScanCompleteLines)
	for sc.Scan() {
		line := append([]byte(nil), sc.Bytes()...)
		if err := send(json.RawMessage(line)); err != nil {
			if errors.Is(err, ErrStopRelay) {
				return nil
			}
			return err
		}
		if IsStoppedLine(line) {
			return nil
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return apperr.Infra("control_unreachable", "the stream ended without a stopped line", map[string]any{"socket": c.sock})
}

// ErrStopRelay may be returned by a Watch send function to end the stream
// early without an error (watch --count).
var ErrStopRelay = errors.New("stop relay")

// ScanCompleteLines is a bufio.SplitFunc for NDJSON streams: it yields
// newline-terminated lines only, so a line that the connection cut off in
// the middle is dropped instead of being passed on as a (broken) value.
func ScanCompleteLines(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		return i + 1, bytes.TrimSuffix(data[:i], []byte("\r")), nil
	}
	if atEOF {
		return len(data), nil, nil
	}
	return 0, nil, nil
}

// IsStoppedLine reports whether line is the {"k":"stopped"} line that ends
// every stream.
func IsStoppedLine(line []byte) bool {
	if !bytes.Contains(line, []byte(`"stopped"`)) {
		return false
	}
	var h struct {
		K string `json:"k"`
	}
	return json.Unmarshal(line, &h) == nil && h.K == "stopped"
}

// Stream opens a GET stream at path (an NDJSON route) and returns its body,
// to be read line by line until it ends. The caller's ctx ends it. A non-2xx
// answer is parsed like any other control error.
func (c *Client) Stream(ctx context.Context, path string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://asil"+path, nil)
	if err != nil {
		return nil, apperr.Infra("control_unreachable", "cannot build the control request", map[string]any{"error": err.Error()})
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, apperr.Infra("control_unreachable", "cannot reach the instance control socket", map[string]any{"socket": c.sock, "error": err.Error()})
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return nil, errorFromResponse(resp, raw)
	}
	return resp.Body, nil
}

// errorFromResponse turns a 4xx/5xx control answer into an *apperr.Error.
func errorFromResponse(resp *http.Response, raw []byte) error {
	var eb errorBody
	if json.Unmarshal(raw, &eb) != nil || eb.Error == nil {
		return apperr.Infra("control_error", fmt.Sprintf("unexpected control response %s", resp.Status), nil)
	}
	eb.Error.Exit = apperr.ExitInfra
	if resp.StatusCode < 500 {
		eb.Error.Exit = apperr.ExitFailed
	}
	return eb.Error
}

func (c *Client) post(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return apperr.Infra("internal", err.Error(), nil)
	}
	return c.do(ctx, http.MethodPost, path, body, out)
}

func (c *Client) do(ctx context.Context, method, path string, in []byte, out any) error {
	var body io.Reader
	if in != nil {
		body = bytes.NewReader(in)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://asil"+path, body)
	if err != nil {
		return apperr.Infra("control_unreachable", "cannot build the control request", map[string]any{"error": err.Error()})
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return apperr.Infra("control_unreachable", "cannot reach the instance control socket", map[string]any{"socket": c.sock, "error": err.Error()})
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20)) // a long history
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return apperr.Infra("control_unreachable", "control response was cut off", map[string]any{"socket": c.sock, "error": err.Error()})
	}
	if resp.StatusCode >= 400 {
		return errorFromResponse(resp, raw)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return apperr.Infra("control_error", "control response is not valid JSON", map[string]any{"error": err.Error()})
	}
	return nil
}
