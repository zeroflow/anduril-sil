// SPDX-License-Identifier: GPL-3.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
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
