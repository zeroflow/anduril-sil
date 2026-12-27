// SPDX-License-Identifier: GPL-3.0-or-later

package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/bus"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/events"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

const ms = int64(1000) // event times are µs

type harness struct {
	d      *Driver
	sub    *events.Sub
	cancel context.CancelFunc
	mu     sync.Mutex
	evs    []events.Event
	read   chan struct{}
}

// start runs a driver for cfg (broker, log and command filled in) and
// records every event from before the boot.
func start(t *testing.T, cfg DriverConfig) *harness {
	t.Helper()
	if cfg.Broker == nil {
		cfg.Broker = events.NewBroker()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.NewManual()
	}
	if cfg.Command == nil {
		fw := fwtest.FakeFW(t)
		cfg.Command = func() *exec.Cmd { return exec.Command(fw) }
	}
	if cfg.VBat == 0 {
		cfg.VBat, cfg.Temp = 3.7, 25
	}
	if cfg.Speed == 0 {
		cfg.Speed = 1
	}
	h := &harness{d: NewDriver(cfg), read: make(chan struct{})}
	sub, err := cfg.Broker.Subscribe(nil)
	if err != nil {
		t.Fatal(err)
	}
	h.sub = sub
	go func() {
		defer close(h.read)
		for ev := range sub.C() {
			h.mu.Lock()
			h.evs = append(h.evs, ev)
			h.mu.Unlock()
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	go h.d.Run(ctx)
	t.Cleanup(h.stop)
	h.sync(t)
	return h
}

func (h *harness) stop() {
	h.cancel()
	<-h.d.Done()
	h.d.cfg.Broker.Close()
	<-h.read
}

func (h *harness) sync(t *testing.T) {
	t.Helper()
	if err := h.d.sync(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// events returns the events recorded so far (after a sync, every event the
// driver published before it).
func (h *harness) events(t *testing.T) []events.Event {
	t.Helper()
	h.sync(t)
	// Publish is synchronous into the buffered subscription; wait until the
	// reader has drained it.
	want := h.d.cfg.Broker.Seq()
	for {
		h.mu.Lock()
		n := len(h.evs)
		var last uint64
		if n > 0 {
			last = h.evs[n-1].Seq
		}
		h.mu.Unlock()
		if last >= want {
			break
		}
		runtime.Gosched()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]events.Event(nil), h.evs...)
}

func code(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func filter(evs []events.Event, k, ch string) []events.Event {
	var out []events.Event
	for _, e := range evs {
		if e.K == k && (ch == "" || e.Ch == ch) {
			out = append(out, e)
		}
	}
	return out
}

// 3.1: the handshake completes; status shows target, commit and boot 1; the
// boot inputs come as in events in the order vbat, temp, button.
func TestDriverBoot(t *testing.T) {
	h := start(t, DriverConfig{Instance: "a", Manual: true, VBat: 3.0, Temp: 30})
	st := h.d.Status()
	if st.Phase != control.PhaseReady || st.Target != "fake" || st.Commit == "" || st.Boots != 1 || st.T != 0 {
		t.Fatalf("status %+v", st)
	}
	if st.Inputs["vbat"] != 3.0 || st.Inputs["temp"] != 30 || st.Inputs["button"] != 0 || st.Mode != "manual" {
		t.Errorf("inputs %+v, mode %s", st.Inputs, st.Mode)
	}
	evs := h.events(t)
	var got []string
	for _, e := range evs {
		b, _ := json.Marshal(e)
		got = append(got, string(b))
	}
	want := []string{
		`{"t":0,"k":"in","seq":1,"ch":"vbat","v":3}`,
		`{"t":0,"k":"in","seq":2,"ch":"temp","v":30}`,
		`{"t":0,"k":"in","seq":3,"ch":"button","v":0}`,
		`{"t":0,"k":"boot","seq":4,"boots":1,"target":"fake","commit":"` + st.Commit + `"}`,
		`{"t":0,"k":"phase","seq":5,"phase":"ready"}`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("boot events\n%q\nwant\n%q", got, want)
	}
}

// manualSeq runs step 200ms, set button=1, step 10ms on a fresh manual driver
// and returns its events.
func manualSeq(t *testing.T) ([]events.Event, *harness) {
	h := start(t, DriverConfig{Instance: "a", Manual: true})
	ctx := context.Background()
	if res, err := h.d.Step(ctx, control.StepRequest{Us: 200 * ms}); err != nil || res.T != 200*ms {
		t.Fatalf("step 200ms = %+v, %v", res, err)
	}
	if res, err := h.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "button", V: 1}}}); err != nil || res.T != 200*ms {
		t.Fatalf("set = %+v, %v", res, err)
	}
	res, err := h.d.Step(ctx, control.StepRequest{Us: 10 * ms})
	if err != nil || res.T != 210*ms || res.OutChanges < 3 {
		t.Fatalf("step 10ms = %+v, %v", res, err)
	}
	return h.events(t), h
}

// 3.2: set then step gives the fake's port changes at the expected sim
// times, and the same commands give the same event stream.
func TestDriverManualSetStep(t *testing.T) {
	evs, h := manualSeq(t)
	var porta [][2]int64
	for _, e := range filter(evs, "out", "reg.porta_out") {
		porta = append(porta, [2]int64{e.T, int64(e.V)})
	}
	want := [][2]int64{{100 * ms, 1}, {110 * ms, 3}, {110 * ms, 2}, {200 * ms, 6}, {205 * ms, 14}}
	if !reflect.DeepEqual(porta, want) {
		t.Errorf("porta_out %v, want %v", porta, want)
	}
	if in := filter(evs, "in", "button"); len(in) != 2 || in[1].T != 200*ms || in[1].V != 1 {
		t.Errorf("button in events %+v", in)
	}
	st := h.d.Status()
	if st.T != 210*ms || st.Outputs["reg.porta_out"] != 14 || st.Inputs["button"] != 1 {
		t.Errorf("status %+v", st)
	}

	again, _ := manualSeq(t)
	if !reflect.DeepEqual(evs, again) {
		t.Errorf("two identical command sequences differ:\n%v\n%v", evs, again)
	}
}

func TestDriverSetValidation(t *testing.T) {
	h := start(t, DriverConfig{Instance: "a"})
	ctx := context.Background()
	if _, err := h.d.Step(ctx, control.StepRequest{Us: ms}); code(err) != "wrong_mode" || apperr.ExitCode(err) != 1 {
		t.Errorf("step in real time = %v", err)
	}
	// all-or-nothing validation happens before the driver (control handler);
	// the driver applies a valid request in order at one sim time
	res, err := h.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "vbat", V: 3.2}, {Ch: "temp", V: 45}}})
	if err != nil {
		t.Fatal(err)
	}
	evs := h.events(t)
	in := filter(evs, "in", "")
	last := in[len(in)-2:]
	if last[0].Ch != "vbat" || last[1].Ch != "temp" || last[0].T != res.T || last[1].T != res.T {
		t.Errorf("set events %+v at %d", last, res.T)
	}
	if st := h.d.Status(); st.Inputs["vbat"] != 3.2 || st.Inputs["temp"] != 45 {
		t.Errorf("inputs %+v", st.Inputs)
	}
}

// 3.3: a manual 3C lands each edge at T, T+60, T+180, ... and leaves sim
// time at the last release.
func TestDriverManualPress(t *testing.T) {
	h := start(t, DriverConfig{Instance: "a", Manual: true})
	ctx := context.Background()
	if _, err := h.d.Step(ctx, control.StepRequest{Us: 300 * ms}); err != nil {
		t.Fatal(err)
	}
	T := 300 * ms
	res, err := h.d.Press(ctx, control.PressRequest{Seq: "3C", PressMs: 60, GapMs: 120, HoldMs: 500})
	if err != nil {
		t.Fatal(err)
	}
	if res.FirstT != T || res.LastT != T+420*ms || res.T != T+420*ms || res.Edges != 6 {
		t.Errorf("press result %+v", res)
	}
	var edges [][2]int64
	for _, e := range filter(h.events(t), "in", "button")[1:] {
		edges = append(edges, [2]int64{e.T - T, int64(e.V)})
	}
	want := [][2]int64{{0, 1}, {60 * ms, 0}, {180 * ms, 1}, {240 * ms, 0}, {360 * ms, 1}, {420 * ms, 0}}
	if !reflect.DeepEqual(edges, want) {
		t.Errorf("edges %v, want %v", edges, want)
	}
	if st := h.d.Status(); st.T != T+420*ms || st.Inputs["button"] != 0 {
		t.Errorf("status after press %+v", st)
	}
	// button held by set: press is busy
	if _, err := h.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "button", V: 1}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.d.Press(ctx, control.PressRequest{Seq: "1C", PressMs: 60, GapMs: 120, HoldMs: 500}); code(err) != "button_busy" {
		t.Errorf("press while held = %v", err)
	}
}

// slowClock is a Manual clock whose Now also counts the wall time the slow
// session spent, so the driver's per-tick budget sees a slow firmware.
type slowClock struct {
	*clock.Manual
	extra atomic.Int64
}

func (c *slowClock) Now() time.Duration { return c.Manual.Now() + time.Duration(c.extra.Load()) }

// slowSession costs 1 µs of wall time per factor µs of sim time.
type slowSession struct {
	*bus.Session
	clk    *slowClock
	factor int64
	at     int64
}

func (s *slowSession) RunUntil(until int64) ([]bus.Out, error) {
	s.clk.extra.Add(int64(time.Duration(until-s.at) * time.Microsecond / time.Duration(s.factor)))
	s.at = until
	return s.Session.RunUntil(until)
}

// reachSession closes reached when the firmware has run up to sim time at.
type reachSession struct {
	Session
	at      int64
	reached chan struct{}
	once    sync.Once
}

func (s *reachSession) RunUntil(until int64) ([]bus.Out, error) {
	outs, err := s.Session.RunUntil(until)
	if err == nil && until >= s.at {
		s.once.Do(func() { close(s.reached) })
	}
	return outs, err
}

// waitReached waits until the driver has granted s.at and finished that tick.
// Advance returns when the driver has taken the last tick, not when it has
// processed it, and a tick yields to waiting requests: a sync sent right after
// Advance can end the last tick before its grant. So the sync goes out only
// when no grant is left to yield. The timeout only bounds a failing test.
func (h *harness) waitReached(t *testing.T, s *reachSession) {
	t.Helper()
	timeout := clock.NewReal().NewTimer(10 * time.Second)
	defer timeout.Stop()
	select {
	case <-s.reached:
		h.sync(t)
	case <-timeout.C():
		h.sync(t) // also ends a tick that is stuck in its grant loop
		st := h.d.Status()
		t.Fatalf("the driver did not reach %d us: t %d lag %d skipped %d", s.at, st.T, st.LagUs, st.SkippedUs)
	}
}

// 3.4: real time on the injected clock.
func TestDriverRealtime(t *testing.T) {
	t.Run("speed 10", func(t *testing.T) {
		clk := clock.NewManual()
		sess := &reachSession{Session: bus.NewSession(bus.Options{}), at: 10_000 * ms, reached: make(chan struct{})}
		h := start(t, DriverConfig{Instance: "a", Speed: 10, Clock: clk, NewSession: func() Session { return sess }})
		clk.BlockUntil(1)
		clk.Advance(time.Second)
		h.waitReached(t, sess)
		st := h.d.Status()
		if st.T != 10_000*ms || st.LagUs != 0 || st.SkippedUs != 0 {
			t.Errorf("after 1 s at speed 10: t %d lag %d skipped %d", st.T, st.LagUs, st.SkippedUs)
		}
	})
	t.Run("slow firmware lags, then the target moves", func(t *testing.T) {
		clk := &slowClock{Manual: clock.NewManual()}
		h := start(t, DriverConfig{Instance: "a", Speed: 10, Clock: clk, NewSession: func() Session {
			return &slowSession{Session: bus.NewSession(bus.Options{}), clk: clk, factor: 5}
		}})
		clk.BlockUntil(1)
		clk.Advance(50 * time.Millisecond)
		h.sync(t)
		if st := h.d.Status(); st.LagUs <= 0 || st.SkippedUs != 0 {
			t.Errorf("after 5 ticks: lag %d skipped %d, want a lag and nothing skipped yet", st.LagUs, st.SkippedUs)
		}
		clk.Advance(time.Second)
		h.sync(t)
		st := h.d.Status()
		if st.SkippedUs <= 0 || st.LagUs <= 0 || st.LagUs > MaxLag.Microseconds() {
			t.Errorf("after 105 ticks: lag %d skipped %d, want lag in (0, 2 s] and skipped > 0", st.LagUs, st.SkippedUs)
		}
		// outputs keep their order and sim times
		var last int64
		for _, e := range h.events(t) {
			if e.T < last {
				t.Fatalf("event %+v goes back in time (last %d)", e, last)
			}
			last = e.T
		}
	})
	t.Run("press 1C at speed 1", func(t *testing.T) {
		clk := clock.NewManual()
		h := start(t, DriverConfig{Instance: "a", Speed: 1, Clock: clk})
		clk.BlockUntil(1)
		type result struct {
			res control.PressResult
			err error
		}
		done := make(chan result, 1)
		go func() {
			res, err := h.d.Press(context.Background(), control.PressRequest{Seq: "1C", PressMs: 60, GapMs: 120, HoldMs: 500})
			done <- result{res, err}
		}()
		for h.d.Status().Inputs["button"] != 1 {
			h.sync(t)
		}
		clk.Advance(50 * time.Millisecond)
		h.sync(t)
		select {
		case r := <-done:
			t.Fatalf("press completed after 50 ms: %+v", r)
		default:
		}
		// a second press is busy while the first is in progress
		if _, err := h.d.Press(context.Background(), control.PressRequest{Seq: "1C", PressMs: 60, GapMs: 120, HoldMs: 500}); code(err) != "button_busy" {
			t.Errorf("overlapping press = %v", err)
		}
		clk.Advance(10 * time.Millisecond)
		r := <-done
		if r.err != nil || r.res.FirstT != 0 || r.res.LastT != 60*ms || r.res.T != 60*ms {
			t.Errorf("press result %+v, %v", r.res, r.err)
		}
	})
}

// scriptSession is a firmware that ends with reason at session time endAt
// (0: never) and otherwise reports no outputs.
type scriptSession struct {
	reason string
	endAt  int64
	grants *[]int64
	now    int64
	ended  bool
}

func (s *scriptSession) Set(string, float64)                    {}
func (s *scriptSession) Start(context.Context, *exec.Cmd) error { return nil }
func (s *scriptSession) Hello() bus.Hello                       { return bus.Hello{Name: "script", Commit: "c0ffee"} }
func (s *scriptSession) RunUntil(until int64) ([]bus.Out, error) {
	*s.grants = append(*s.grants, until)
	if s.endAt > 0 && until > s.endAt {
		s.ended = true
		return []bus.Out{{Ch: "x", V: 1, T: s.endAt}}, &bus.EndedError{Reason: s.reason, T: s.endAt}
	}
	s.now = until
	return nil, nil
}
func (s *scriptSession) Stop() (bus.End, error) {
	if s.ended {
		return bus.End{Reason: s.reason, T: s.endAt, Status: 5}, nil
	}
	return bus.End{Reason: "bye", T: s.now}, nil
}

// scripted returns a NewSession that hands out the given sessions in order.
func scripted(grants *[]int64, ss ...*scriptSession) func() Session {
	i := 0
	return func() Session {
		s := ss[i]
		s.grants = grants
		i++
		return s
	}
}

// 3.5: a reset reboots and sim time continues; another end halts.
func TestDriverReset(t *testing.T) {
	var grants []int64
	h := start(t, DriverConfig{Instance: "a", Manual: true,
		Command:    func() *exec.Cmd { return exec.Command("true") },
		NewSession: scripted(&grants, &scriptSession{reason: "reset", endAt: 1000 * ms}, &scriptSession{})})
	res, err := h.d.Step(context.Background(), control.StepRequest{Us: 3000 * ms})
	if err != nil || res.T != 3000*ms {
		t.Fatalf("step over a reset = %+v, %v", res, err)
	}
	if !reflect.DeepEqual(grants, []int64{3000 * ms, 2000 * ms}) {
		t.Errorf("grants %v: the second session must be granted 2 s of its own time", grants)
	}
	st := h.d.Status()
	if st.Boots != 2 || st.T != 3000*ms || st.Phase != control.PhaseReady || st.LastEnd == nil || st.LastEnd.Reason != "reset" || st.LastEnd.T != 1000*ms {
		t.Errorf("status %+v (last end %+v)", st, st.LastEnd)
	}
	var kinds []string
	for _, e := range h.events(t)[5:] {
		kinds = append(kinds, e.K+"@"+time.Duration(e.T*1000).String())
	}
	want := []string{"out@1s", "end@1s", "in@1s", "in@1s", "in@1s", "boot@1s"}
	if !reflect.DeepEqual(kinds, want) {
		t.Errorf("events after the first boot %v, want %v", kinds, want)
	}
}

func TestDriverHalt(t *testing.T) {
	var grants []int64
	h := start(t, DriverConfig{Instance: "a", Manual: true,
		Command:    func() *exec.Cmd { return exec.Command("true") },
		NewSession: scripted(&grants, &scriptSession{reason: "no_progress", endAt: 500 * ms})})
	ctx := context.Background()
	if _, err := h.d.Step(ctx, control.StepRequest{Us: 1000 * ms}); code(err) != "halted" {
		t.Errorf("step into no_progress = %v", err)
	}
	st := h.d.Status()
	if st.Phase != control.PhaseHalted || st.LastEnd == nil || st.LastEnd.Reason != "no_progress" || st.T != 500*ms {
		t.Errorf("status %+v (last end %+v)", st, st.LastEnd)
	}
	if _, err := h.d.Step(ctx, control.StepRequest{Us: 1000 * ms}); code(err) != "halted" || apperr.ExitCode(err) != 1 {
		t.Errorf("step after halt = %v", err)
	}
	if _, err := h.d.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "vbat", V: 3}}}); code(err) != "halted" {
		t.Errorf("set after halt = %v", err)
	}
	if _, err := h.d.Press(ctx, control.PressRequest{Seq: "1C", PressMs: 60, GapMs: 120, HoldMs: 500}); code(err) != "halted" {
		t.Errorf("press after halt = %v", err)
	}
	if st := h.d.Status(); st.Inputs["vbat"] != 3.7 {
		t.Errorf("a refused set changed vbat: %+v", st.Inputs)
	}
}

// A firmware that exits before the handshake halts the instance at once.
func TestDriverStartFailure(t *testing.T) {
	h := start(t, DriverConfig{Instance: "a", Manual: true, Command: func() *exec.Cmd { return exec.Command("false") }})
	st := h.d.Status()
	if st.Phase != control.PhaseHalted || st.Boots != 0 || st.LastEnd == nil || st.LastEnd.Reason != "start_failed" {
		t.Errorf("status %+v (last end %+v)", st, st.LastEnd)
	}
}
