// SPDX-License-Identifier: GPL-3.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/events"
)

// fake is a Control that records what it got and answers err when set.
type fake struct {
	err    error
	set    SetRequest
	press  PressRequest
	step   StepRequest
	watch  WatchRequest
	noStop bool // watch ends without a stopped line
	downs  int
	got    []any // the requests of the page's operations
}

func (f *fake) Status(context.Context) (Status, error) {
	if f.err != nil {
		return Status{}, f.err
	}
	return Status{Schema: 1, Instance: "a", Phase: PhaseReady, Mode: ModeManual, T: 42,
		Inputs: map[string]float64{"vbat": 3.7}, Outputs: map[string]float64{"sleep": 3}}, nil
}

func (f *fake) Down(context.Context) (DownResult, error) {
	f.downs++
	return DownResult{Instance: "a", Stopped: true}, f.err
}

func (f *fake) Set(_ context.Context, r SetRequest) (SetResult, error) {
	f.set = r
	return SetResult{T: 7, Values: r.Values}, f.err
}

func (f *fake) Press(_ context.Context, r PressRequest) (PressResult, error) {
	f.press = r
	return PressResult{Seq: r.Seq, FirstT: 1, LastT: 2, Edges: 2, T: 2}, f.err
}

func (f *fake) Step(_ context.Context, r StepRequest) (StepResult, error) {
	f.step = r
	return StepResult{T: r.Us, OutChanges: 3}, f.err
}

func (f *fake) Watch(_ context.Context, r WatchRequest, send func(any) error) error {
	f.watch = r
	if f.err != nil {
		return f.err
	}
	if err := send(SnapshotLine{T: 5, K: "snapshot", Seq: 9, Status: Status{Instance: "a"}}); err != nil {
		return err
	}
	if err := send(events.Event{T: 6, K: "out", Seq: 10, Ch: "sleep", V: 0}); err != nil {
		return err
	}
	if f.noStop {
		return nil
	}
	return send(StoppedLine{T: 6, K: "stopped"})
}

func (f *fake) Live(context.Context) (Live, error) { return Live{Session: "s", T: 5}, f.err }

func (f *fake) History(_ context.Context, r HistoryRequest) (HistoryResult, error) {
	f.got = append(f.got, r)
	nan := float32(math.NaN())
	return HistoryResult{Session: "s", Columns: Columns, Samples: []Sample{{T: 20000, V: [NCols]float32{nan, 1.5, 0, 0, 0, 0, 0, 1}}}}, f.err
}

func (f *fake) Catalog(context.Context) (Catalog, error) {
	return Catalog{Cells: []CatalogCell{{ID: "c"}}}, f.err
}

func (f *fake) Recording(_ context.Context, id string) (Recording, error) {
	f.got = append(f.got, id)
	return Recording{RecordingInfo: RecordingInfo{ID: id}}, f.err
}

func (f *fake) Tailcap(_ context.Context, r TailcapRequest) (TailcapResult, error) {
	f.got = append(f.got, *r.Closed)
	return TailcapResult{T: 1, Tailcap: TailcapOpen}, f.err
}

func (f *fake) Cell(_ context.Context, r CellRequest) (CellResult, error) {
	f.got = append(f.got, r.Battery)
	res := CellResult{Battery: r.Battery, SOC: 1}
	if r.SOC != nil {
		res.SOC = *r.SOC
	}
	return res, f.err
}

func (f *fake) Pause(context.Context) (TimeResult, error) { return TimeResult{Paused: true}, f.err }

func (f *fake) Resume(context.Context) (TimeResult, error) { return TimeResult{T: 9}, f.err }

func (f *fake) Speed(_ context.Context, r SpeedRequest) (TimeResult, error) {
	return TimeResult{Speed: r.Speed}, f.err
}

func (f *fake) Light(_ context.Context, r LightRequest) (LightResult, error) {
	return LightResult{Target: r.Target}, f.err
}

// serve starts the handler for f on a socket in a temp dir and returns a client.
func serve(t *testing.T, f *fake) (*Client, string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "asil-ctl-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "api.sock")
	ln, err := Listen(sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = ServeListener(ctx, ln, NewHandler(f)); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return Dial(sock), sock
}

func code(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func TestRoundTrip(t *testing.T) {
	f := &fake{}
	c, sock := serve(t, f)
	ctx := context.Background()
	if fi, err := os.Stat(sock); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode %v, %v", fi.Mode(), err)
	}

	st, err := c.Status(ctx)
	if err != nil || st.Instance != "a" || st.T != 42 || st.Inputs["vbat"] != 3.7 || st.Outputs["sleep"] != 3 {
		t.Errorf("Status = %+v, %v", st, err)
	}
	if res, err := c.Down(ctx); err != nil || !res.Stopped || f.downs != 1 {
		t.Errorf("Down = %+v, %v", res, err)
	}
	vals := []Value{{"vbat", 3.2}, {"temp", 45}}
	if res, err := c.Set(ctx, SetRequest{Values: vals}); err != nil || res.T != 7 || !reflect.DeepEqual(f.set.Values, vals) {
		t.Errorf("Set = %+v, %v; fake got %+v", res, err, f.set)
	}
	pr := PressRequest{Seq: "3C", PressMs: 60, GapMs: 120, HoldMs: 500}
	if res, err := c.Press(ctx, pr); err != nil || res.Seq != "3C" || f.press != pr {
		t.Errorf("Press = %+v, %v; fake got %+v", res, err, f.press)
	}
	if res, err := c.Step(ctx, StepRequest{Us: 8_000_000}); err != nil || res.T != 8_000_000 || res.OutChanges != 3 {
		t.Errorf("Step = %+v, %v", res, err)
	}

	var lines []string
	err = c.Watch(ctx, WatchRequest{Kinds: []string{"out", "in"}, Ch: "reg.*"}, func(v any) error {
		lines = append(lines, string(v.(json.RawMessage)))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.watch, WatchRequest{Kinds: []string{"out", "in"}, Ch: "reg.*"}) {
		t.Errorf("watch request arrived as %+v", f.watch)
	}
	want := []string{
		`{"t":5,"k":"snapshot","seq":9,"schema":0,"instance":"a","pid":0,"phase":"","target":"","commit":"","backend":"","mode":"","speed":0,"inputs":null,"outputs":null,"boots":0,"fw_pid":0,"last_end":null,"lag_us":0,"skipped_us":0,"plant":null}`,
		`{"t":6,"k":"out","seq":10,"ch":"sleep","v":0}`,
		`{"t":6,"k":"stopped"}`,
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("watch lines:\n%q\nwant\n%q", lines, want)
	}

	// --count: the relay ends early without an error
	n := 0
	err = c.Watch(ctx, WatchRequest{}, func(any) error {
		n++
		if n == 2 {
			return ErrStopRelay
		}
		return nil
	})
	if err != nil || n != 2 {
		t.Errorf("early stop: %v after %d lines", err, n)
	}

	// a stream without a stopped line is control_unreachable
	f.noStop = true
	err = c.Watch(ctx, WatchRequest{}, func(any) error { return nil })
	if code(err) != "control_unreachable" || apperr.ExitCode(err) != 2 {
		t.Errorf("watch without stopped = %v", err)
	}
}

// A 4xx apperr is exit 1 at the client, a 5xx one exit 2.
func TestErrorClasses(t *testing.T) {
	f := &fake{}
	c, _ := serve(t, f)
	ctx := context.Background()

	f.err = apperr.Failed("halted", "the firmware ended", map[string]any{"reason": "no_progress"})
	_, err := c.Step(ctx, StepRequest{Us: 1000})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != "halted" || ae.Exit != 1 || ae.Detail["reason"] != "no_progress" {
		t.Errorf("Failed through the socket = %#v", err)
	}
	if err := c.Watch(ctx, WatchRequest{}, func(any) error { return nil }); code(err) != "halted" || apperr.ExitCode(err) != 1 {
		t.Errorf("watch error before the first line = %v", err)
	}

	f.err = apperr.Infra("too_many_streams", "too many", nil)
	if _, err := c.Status(ctx); code(err) != "too_many_streams" || apperr.ExitCode(err) != 2 {
		t.Errorf("Infra through the socket = %v (exit %d)", err, apperr.ExitCode(err))
	}
	f.err = errors.New("boom")
	if _, err := c.Status(ctx); code(err) != "internal" || apperr.ExitCode(err) != 2 {
		t.Errorf("foreign error = %v", err)
	}
	f.err = nil

	// validation happens in the handler, before the Control is called
	f.set = SetRequest{}
	if _, err := c.Set(ctx, SetRequest{Values: []Value{{"vbat", 3}, {"bogus", 1}}}); code(err) != "unknown_channel" || apperr.ExitCode(err) != 1 {
		t.Errorf("Set with an unknown channel = %v", err)
	}
	if _, err := c.Set(ctx, SetRequest{Values: []Value{{"vbat", 3}, {"temp", 999}}}); code(err) != "value_out_of_range" {
		t.Errorf("Set out of range = %v", err)
	}
	if f.set.Values != nil {
		t.Errorf("a rejected set reached the Control: %+v", f.set)
	}
	if _, err := c.Press(ctx, PressRequest{Seq: "3X", PressMs: 60, GapMs: 120, HoldMs: 500}); code(err) != "invalid_argument" {
		t.Errorf("Press 3X = %v", err)
	}
	if _, err := c.Step(ctx, StepRequest{Us: 0}); code(err) != "invalid_argument" {
		t.Errorf("Step 0 = %v", err)
	}
	if err := c.Watch(ctx, WatchRequest{Kinds: []string{"nope"}}, func(any) error { return nil }); code(err) != "invalid_argument" {
		t.Errorf("watch of an unknown kind = %v", err)
	}
	if err := c.Watch(ctx, WatchRequest{Ch: "["}, func(any) error { return nil }); code(err) != "invalid_argument" {
		t.Errorf("watch with a bad pattern = %v", err)
	}
}

func TestUnreachable(t *testing.T) {
	c := Dial(filepath.Join(t.TempDir(), "none.sock"))
	if _, err := c.Status(context.Background()); code(err) != "control_unreachable" || apperr.ExitCode(err) != 2 {
		t.Fatalf("Status on a missing socket = %v", err)
	}
}

func TestCheckInput(t *testing.T) {
	for _, ok := range []Value{{"vbat", 0}, {"vbat", 10}, {"temp", -40}, {"temp", 150}, {"button", 0}, {"button", 1}, {"ambient", -40}, {"ambient", 60}} {
		if err := CheckInput(ok.Ch, ok.V); err != nil {
			t.Errorf("CheckInput(%v) = %v", ok, err)
		}
	}
	for _, bad := range []Value{{"vbat", -0.1}, {"vbat", 10.1}, {"temp", 151}, {"button", 0.5}, {"button", 2}, {"ambient", 60.1}, {"ambient", -41}} {
		if err := CheckInput(bad.Ch, bad.V); code(err) != "value_out_of_range" {
			t.Errorf("CheckInput(%v) = %v", bad, err)
		}
	}
	if err := CheckInput("sleep", 1); code(err) != "unknown_channel" {
		t.Errorf("CheckInput(sleep) = %v", err)
	}
}

func TestEdges(t *testing.T) {
	def := func(seq string) PressRequest {
		return PressRequest{Seq: seq, PressMs: DefaultPressMs, GapMs: DefaultGapMs, HoldMs: DefaultHoldMs}
	}
	ms := int64(1000)
	cases := []struct {
		req  PressRequest
		want []Edge
	}{
		{def("1C"), []Edge{{0, 1}, {60 * ms, 0}}},
		{def("3C"), []Edge{{0, 1}, {60 * ms, 0}, {180 * ms, 1}, {240 * ms, 0}, {360 * ms, 1}, {420 * ms, 0}}},
		{def("1H"), []Edge{{0, 1}, {500 * ms, 0}}},
		{PressRequest{Seq: "4H", PressMs: 60, GapMs: 120, HoldMs: 2000},
			[]Edge{{0, 1}, {60 * ms, 0}, {180 * ms, 1}, {240 * ms, 0}, {360 * ms, 1}, {420 * ms, 0}, {540 * ms, 1}, {2540 * ms, 0}}},
	}
	for _, c := range cases {
		got, err := c.req.Edges()
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: %v, %v; want %v", c.req, got, err, c.want)
		}
	}
	if got, err := def("20C").Edges(); err != nil || len(got) != 40 {
		t.Errorf("20C: %d edges, %v", len(got), err)
	}
	for _, bad := range []string{"", "C", "3X", "0C", "21C", "-1C", "+1C", "01C", "1c", "1h", "C1", "1.5C", " 1C"} {
		if _, err := def(bad).Edges(); code(err) != "invalid_argument" {
			t.Errorf("Edges(%q) = %v, want invalid_argument", bad, err)
		}
	}
	for _, bad := range []PressRequest{
		{Seq: "1C", PressMs: 0, GapMs: 120, HoldMs: 500},
		{Seq: "1C", PressMs: 60, GapMs: 0, HoldMs: 500},
		{Seq: "1H", PressMs: 60, GapMs: 120, HoldMs: 60001},
	} {
		if _, err := bad.Edges(); code(err) != "invalid_argument" {
			t.Errorf("Edges(%+v) = %v, want invalid_argument", bad, err)
		}
	}
}

func TestValueJSON(t *testing.T) {
	b, _ := json.Marshal(SetRequest{Values: []Value{{"vbat", 3.2}, {"temp", 45}}})
	if string(b) != `{"values":[["vbat",3.2],["temp",45]]}` {
		t.Errorf("SetRequest JSON %s", b)
	}
	var r SetRequest
	if err := json.Unmarshal([]byte(`{"values":[["vbat","x"]]}`), &r); err == nil {
		t.Error("a string value decoded")
	}
}

// The page's operations through the client and back.
func TestPageOperations(t *testing.T) {
	f := &fake{}
	c, _ := serve(t, f)
	ctx := context.Background()
	if l, err := c.Live(ctx); err != nil || l.Session != "s" || l.T != 5 {
		t.Errorf("Live %+v, %v", l, err)
	}
	h, err := c.History(ctx, HistoryRequest{WindowS: 1.5, Points: 100})
	if err != nil || len(h.Samples) != 1 || h.Samples[0].T != 20000 || h.Samples[0].V[ColHead] != 1.5 || h.Samples[0].V[ColButton] != 1 {
		t.Errorf("History %+v, %v", h, err)
	}
	if v := h.Samples[0].V[ColLumens]; v == v {
		t.Errorf("an unknown value came back as %g", v)
	}
	if cat, err := c.Catalog(ctx); err != nil || len(cat.Cells) != 1 {
		t.Errorf("Catalog %+v, %v", cat, err)
	}
	if r, err := c.Recording(ctx, "a b&c"); err != nil || r.ID != "a b&c" {
		t.Errorf("Recording %+v, %v", r, err)
	}
	closed, soc := false, 0.5
	if r, err := c.Tailcap(ctx, TailcapRequest{Closed: &closed}); err != nil || r.Tailcap != TailcapOpen {
		t.Errorf("Tailcap %+v, %v", r, err)
	}
	if r, err := c.Cell(ctx, CellRequest{Battery: "x", SOC: &soc}); err != nil || r.SOC != 0.5 {
		t.Errorf("Cell %+v, %v", r, err)
	}
	if r, err := c.Pause(ctx); err != nil || !r.Paused {
		t.Errorf("Pause %+v, %v", r, err)
	}
	if r, err := c.Resume(ctx); err != nil || r.T != 9 {
		t.Errorf("Resume %+v, %v", r, err)
	}
	if r, err := c.Speed(ctx, SpeedRequest{Speed: 5}); err != nil || r.Speed != 5 {
		t.Errorf("Speed %+v, %v", r, err)
	}
	if want := []any{HistoryRequest{WindowS: 1.5, Points: 100}, "a b&c", false, "x"}; !reflect.DeepEqual(f.got, want) {
		t.Errorf("the Control got %v, want %v", f.got, want)
	}

	f.got = nil
	h2 := NewHandler(f)
	for _, bad := range []struct{ method, path, body, code string }{
		{"GET", "/api/v1/history?window_s=0", "", "invalid_argument"},
		{"GET", "/api/v1/history?window_s=NaN", "", "invalid_argument"},
		{"GET", "/api/v1/history?window_s=3601", "", "invalid_argument"},
		{"GET", "/api/v1/history?window_s=x", "", "invalid_argument"},
		{"GET", "/api/v1/history?points=5", "", "invalid_argument"},
		{"GET", "/api/v1/history?points=x", "", "invalid_argument"},
		{"GET", "/api/v1/recording", "", "invalid_argument"},
		{"POST", "/api/v1/tailcap", "{}", "invalid_argument"},
		{"POST", "/api/v1/tailcap", `{"open": true}`, "invalid_argument"},
		{"POST", "/api/v1/cell", `{"soc": 1.1}`, "value_out_of_range"},
		{"POST", "/api/v1/speed", `{"speed": 0}`, "invalid_argument"},
		{"POST", "/api/v1/speed", `{"speed": 1001}`, "invalid_argument"},
	} {
		rec := httptest.NewRecorder()
		h2.ServeHTTP(rec, httptest.NewRequest(bad.method, bad.path, strings.NewReader(bad.body)))
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"`+bad.code+`"`) {
			t.Errorf("%s %s %s: %d %s, want %s", bad.method, bad.path, bad.body, rec.Code, rec.Body, bad.code)
		}
	}
	if f.got != nil {
		t.Errorf("a bad request reached the Control: %v", f.got)
	}
}

// The web listener serves every row but down.
func TestWebHandler(t *testing.T) {
	f := &fake{}
	h := NewWebHandler(f)
	for _, op := range Operations {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(op.Method, op.Path, strings.NewReader("{}")))
		if refused := rec.Code == http.StatusForbidden; refused != (op.Name == "down") || rec.Code == 404 {
			t.Errorf("%s: %d %s", op.Name, rec.Code, rec.Body)
		}
	}
	if f.downs != 0 {
		t.Error("down reached the Control")
	}
	// a request without a login moves time by a minute at most; the socket has no such limit
	f.step, f.press = StepRequest{}, PressRequest{}
	post := func(h http.Handler, op, body string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/"+op, strings.NewReader(body)))
		return rec.Code
	}
	const long = `{"seq": "2H", "press_ms": 1000, "gap_ms": 1000, "hold_ms": 60000}`
	if c := post(h, "step", `{"us": 60000001}`); c != 400 || f.step.Us != 0 {
		t.Errorf("a long step: %d, %+v", c, f.step)
	}
	if c := post(h, "press", long); c != 400 || f.press.Seq != "" {
		t.Errorf("a long press: %d, %+v", c, f.press)
	}
	if c := post(h, "step", `{"us": 60000000}`); c != 200 || f.step.Us != 60_000_000 {
		t.Errorf("a minute: %d, %+v", c, f.step)
	}
	local := NewHandler(f)
	if post(local, "step", `{"us": 86400000000}`) != 200 || post(local, "press", long) != 200 {
		t.Error("the limit holds on the socket too")
	}
}
