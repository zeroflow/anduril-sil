// SPDX-License-Identifier: GPL-3.0-or-later

package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/events"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/instance"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// serveFake starts Serve for a manual fake-firmware instance "a" in isolated
// XDG directories (short paths for the socket) and waits until it is ready.
func serveFake(t *testing.T) (*control.Client, instance.Paths, chan error) {
	t.Helper()
	return serveFakeWith(t, Options{}, func(*instance.Spec) {})
}

func serveFakeWith(t *testing.T, opt Options, edit func(*instance.Spec)) (*control.Client, instance.Paths, chan error) {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "asv-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "s"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "r"))
	p, err := instance.PathsFor("a")
	if err != nil {
		t.Fatal(err)
	}
	if err := instance.EnsureStateDir(p); err != nil {
		t.Fatal(err)
	}
	if err := instance.ResetRunDir(p); err != nil {
		t.Fatal(err)
	}
	spec := instance.Spec{Schema: 1, Instance: "a", Firmware: fwtest.FakeFW(t), Target: "fake", Manual: true, Speed: 1,
		VBat: 3.7, Temp: 25, WallLimitS: 10, EEPROM: p.EEPROM()}
	edit(&spec)
	if err := instance.WriteSpec(p, spec); err != nil {
		t.Fatal(err)
	}
	errc := make(chan error, 1)
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	go func() { errc <- Serve(context.Background(), "a", log, opt) }()
	c := control.Dial(p.APISock())
	clk := clock.NewReal()
	ctx, cancel := clock.WithTimeout(context.Background(), clk, 30*time.Second)
	defer cancel()
	for {
		st, err := c.Status(ctx)
		if err == nil && st.Phase == control.PhaseReady {
			break
		}
		if clk.Sleep(ctx, 10*time.Millisecond) != nil {
			t.Fatalf("not ready: %+v, %v", st, err)
		}
	}
	return c, p, errc
}

// watcher collects the lines of one watch stream.
type watcher struct {
	mu    sync.Mutex
	lines []string
	done  chan error
}

func watch(c *control.Client, r control.WatchRequest, count int) *watcher {
	w := &watcher{done: make(chan error, 1)}
	n := 0
	go func() {
		w.done <- c.Watch(context.Background(), r, func(v any) error {
			line := string(v.(json.RawMessage))
			w.mu.Lock()
			w.lines = append(w.lines, line)
			w.mu.Unlock()
			if count > 0 && !strings.Contains(line, `"k":"snapshot"`) && !strings.Contains(line, `"k":"lagged"`) {
				if n++; n == count {
					return control.ErrStopRelay
				}
			}
			return nil
		})
	}()
	return w
}

func (w *watcher) get() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.lines...)
}

// waitLines waits until w has at least n lines.
func (w *watcher) waitLines(t *testing.T, n int) []string {
	t.Helper()
	clk := clock.NewReal()
	ctx, cancel := clock.WithTimeout(context.Background(), clk, 10*time.Second)
	defer cancel()
	for {
		if l := w.get(); len(l) >= n {
			return l
		}
		if clk.Sleep(ctx, 5*time.Millisecond) != nil {
			t.Fatalf("watch has %d lines, want %d: %q", len(w.get()), n, w.get())
		}
	}
}

type line struct {
	T   int64  `json:"t"`
	K   string `json:"k"`
	Seq uint64 `json:"seq"`
	Ch  string `json:"ch"`
}

func parse(t *testing.T, s string) line {
	t.Helper()
	var l line
	if err := json.Unmarshal([]byte(s), &l); err != nil {
		t.Fatalf("%q: %v", s, err)
	}
	return l
}

func TestServe(t *testing.T) {
	c, p, errc := serveFake(t)
	ctx := context.Background()
	if fi, err := os.Stat(p.APISock()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("api.sock: %v %v", fi.Mode(), err)
	}
	if rf, err := instance.LoadRunFile(p); err != nil || rf.PID != os.Getpid() || rf.Mode != "manual" {
		t.Fatalf("run.json %+v, %v", rf, err)
	}
	st, err := c.Status(ctx)
	if err != nil || st.Target != "fake" || st.Boots != 1 || st.FwPID == 0 || st.T != 0 {
		t.Fatalf("status %+v, %v", st, err)
	}
	fwPID := st.FwPID

	all := watch(c, control.WatchRequest{}, 0)
	all.waitLines(t, 1)
	porta := watch(c, control.WatchRequest{Ch: "reg.porta_*"}, 2)
	porta.waitLines(t, 1)

	if res, err := c.Step(ctx, control.StepRequest{Us: 200_000}); err != nil || res.T != 200_000 {
		t.Fatalf("step = %+v, %v", res, err)
	}
	// a watcher that joins mid-run: seq continues from the snapshot
	mid := watch(c, control.WatchRequest{}, 0)
	snap := parse(t, mid.waitLines(t, 1)[0])
	if snap.K != "snapshot" || snap.T != 200_000 {
		t.Errorf("mid-run snapshot %+v", snap)
	}
	if res, err := c.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "button", V: 1}}}); err != nil || res.T != 200_000 {
		t.Fatalf("set = %+v, %v", res, err)
	}
	if _, err := c.Step(ctx, control.StepRequest{Us: 10_000}); err != nil {
		t.Fatal(err)
	}
	if next := parse(t, mid.waitLines(t, 2)[1]); next.Seq != snap.Seq+1 || next.K != "in" || next.Ch != "button" {
		t.Errorf("first line after the snapshot %+v, want seq %d (in button)", next, snap.Seq+1)
	}

	// --ch 'reg.porta_*' --count 2 ends after two matching events
	if err := <-porta.done; err != nil {
		t.Fatalf("porta watch: %v", err)
	}
	pl := porta.get()
	if len(pl) != 3 {
		t.Fatalf("porta watch lines %q", pl)
	}
	for _, s := range pl[1:] {
		if l := parse(t, s); l.K != "out" || !strings.HasPrefix(l.Ch, "reg.porta_") {
			t.Errorf("porta watch line %s", s)
		}
	}

	st, _ = c.Status(ctx)
	if st.T != 210_000 || st.Inputs["button"] != 1 || st.Outputs["reg.porta_out"] != 14 {
		t.Errorf("status after the click %+v", st)
	}

	res, err := c.Down(ctx)
	if err != nil || !res.Stopped || res.Instance != "a" {
		t.Fatalf("down = %+v, %v", res, err)
	}
	if err := <-errc; err != nil {
		t.Fatalf("Serve returned %v", err)
	}
	if err := <-all.done; err != nil {
		t.Fatalf("watch ended with %v", err)
	}
	lines := all.get()
	if last := parse(t, lines[len(lines)-1]); last.K != "stopped" {
		t.Errorf("last line %s, want stopped", lines[len(lines)-1])
	}
	// seq increases by one per event; removing seq from in/out/end gives the trace line
	seqRE := regexp.MustCompile(`,"seq":\d+`)
	var prev uint64
	sawEnd := false
	for i, s := range lines {
		l := parse(t, s)
		if i > 0 && l.K != "stopped" && l.Seq != prev+1 {
			t.Errorf("line %d seq %d after %d", i, l.Seq, prev)
		}
		prev = l.Seq
		var ev events.Event
		_ = json.Unmarshal([]byte(s), &ev)
		trace := seqRE.ReplaceAllString(s, "")
		switch l.K {
		case "in":
			if want := fmt.Sprintf(`{"t":%d,"k":"in","ch":%q,"v":%s}`, ev.T, ev.Ch, scenario.FormatV(ev.V)); trace != want {
				t.Errorf("in line %s is not the trace line %s", trace, want)
			}
		case "out":
			if want := fmt.Sprintf(`{"t":%d,"k":"out","ch":%q,"v":%s}`, ev.T, ev.Ch, scenario.FormatV(ev.V)); trace != want {
				t.Errorf("out line %s is not the trace line %s", trace, want)
			}
		case "end":
			sawEnd = true
			if trace != `{"t":210000,"k":"end","reason":"bye","status":0}` {
				t.Errorf("end line %s", trace)
			}
		}
	}
	if !sawEnd {
		t.Error("no end line before stopped")
	}
	if instance.Alive(fwPID) {
		t.Errorf("firmware %d still runs after down", fwPID)
	}
	if _, err := os.Stat(p.RunJSON()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("run.json left behind: %v", err)
	}
	if _, err := c.Status(ctx); err == nil {
		t.Error("status answers after down")
	}
}

func TestWatchStreamCap(t *testing.T) {
	c, _, errc := serveFake(t)
	var ws []*watcher
	for i := 0; i < events.MaxSubscribers; i++ {
		w := watch(c, control.WatchRequest{}, 0)
		w.waitLines(t, 1)
		ws = append(ws, w)
	}
	err := c.Watch(context.Background(), control.WatchRequest{}, func(any) error { return nil })
	if code(err) != "too_many_streams" {
		t.Errorf("17th watch = %v", err)
	}
	if _, err := c.Step(context.Background(), control.StepRequest{Us: 200_000}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Down(context.Background()); err != nil {
		t.Fatal(err)
	}
	<-errc
	for _, w := range ws {
		if err := <-w.done; err != nil {
			t.Errorf("watcher ended with %v", err)
		}
		if len(w.get()) < 3 {
			t.Errorf("watcher saw %d lines", len(w.get()))
		}
	}
}

// Another light in the same instance: the old one goes on while the new one is prepared and stays
// when that fails; a firmware that does not start brings the old light back; each run has its own
// session and run.json never goes away.
func TestSwitchLight(t *testing.T) {
	var broken string // a firmware that does not start
	prepare := make(chan struct{})
	opt := Options{Switch: func(_ context.Context, p instance.Paths, spec instance.Spec, r control.LightRequest) (instance.Spec, error) {
		target := r.Target
		<-prepare
		switch target {
		case "nobuild":
			return spec, apperr.Infra("build_failed", "no build", map[string]any{"tail": "cc: why"})
		case "nostart":
			spec.Firmware = broken
		}
		if r.LED == "nostart" {
			spec.Firmware = broken
		}
		spec.Target = target
		spec.EEPROM = filepath.Join(p.StateDir, "eeprom-"+target+".bin")
		return spec, nil
	}}
	c, p, errc := serveFakeWith(t, opt, func(s *instance.Spec) { s.Web = testWeb(t); s.Speed = 3 })
	broken = filepath.Join(p.StateDir, "broken")
	if err := os.WriteFile(broken, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewReal()
	ctx, cancel := clock.WithTimeout(context.Background(), clk, 30*time.Second)
	defer cancel()
	// until polls live; while one run hands over to the next nobody answers
	until := func(what string, ok func(control.Live) bool) control.Live {
		t.Helper()
		for {
			l, err := c.Live(ctx)
			if err == nil && ok(l) {
				return l
			}
			if _, err := instance.LoadRunFile(p); err != nil {
				t.Fatalf("%s: run.json: %v", what, err)
			}
			if clk.Sleep(ctx, 5*time.Millisecond) != nil {
				t.Fatalf("%s: last %+v, %v", what, l, err)
			}
		}
	}
	runTarget := func() string {
		rf, err := instance.LoadRunFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return rf.Target
	}
	old := until("ready", func(l control.Live) bool { return l.Phase == control.PhaseReady })
	type answer struct {
		res control.LightResult
		err error
	}
	request := func(r control.LightRequest) chan answer {
		ch := make(chan answer, 1)
		go func() {
			res, err := c.Light(ctx, r)
			ch <- answer{res, err}
		}()
		return ch
	}
	light := func(target string) chan answer { return request(control.LightRequest{Target: target}) }

	// the build fails: same session, and the error is in the state
	ans := light("nobuild")
	l := until("building", func(l control.Live) bool { return l.Switching != nil })
	if *l.Switching != (control.Switching{Target: "nobuild", Phase: control.SwitchBuilding}) || l.Session != old.Session {
		t.Errorf("while building: %+v, session %s", l.Switching, l.Session)
	}
	if _, err := c.Light(ctx, control.LightRequest{Target: "b"}); code(err) != "light_switching" {
		t.Errorf("a second switch: %v", err)
	}
	prepare <- struct{}{}
	if a := <-ans; code(a.err) != "build_failed" {
		t.Errorf("answer %+v", a)
	}
	l = until("build failed", func(l control.Live) bool { return l.Switching == nil })
	if l.Session != old.Session || l.SwitchError == nil || l.SwitchError.Target != "nobuild" || l.SwitchError.Code != "build_failed" || l.SwitchError.Detail["tail"] != "cc: why" {
		t.Errorf("after the failed build: session %s, %+v", l.Session, l.SwitchError)
	}

	// it works: the stream names the light that follows, the web port stays
	w := watch(c, control.WatchRequest{}, 0)
	w.waitLines(t, 1)
	ans = light("b")
	prepare <- struct{}{}
	if a := <-ans; a.err != nil || a.res.Target != "b" {
		t.Errorf("answer %+v", a)
	}
	l = until("the other light", func(l control.Live) bool {
		return l.Session != old.Session && l.Phase == control.PhaseReady && l.Switching == nil
	})
	if l.SwitchError != nil || l.Speed != 3 || l.Boots != 1 || runTarget() != "b" {
		t.Errorf("other light %+v, run.json %s", l, runTarget())
	}
	if err := <-w.done; err != nil {
		t.Error(err)
	}
	if lines := w.get(); !strings.Contains(lines[len(lines)-1], `"restart":"b"`) {
		t.Errorf("last line %s", lines[len(lines)-1])
	}

	// the firmware does not start: the light before comes back
	second := l.Session
	ans = light("nostart")
	prepare <- struct{}{}
	<-ans
	l = until("the old light again", func(l control.Live) bool {
		return l.SwitchError != nil && l.Phase == control.PhaseReady && l.Session != second
	})
	if l.SwitchError.Target != "nostart" || l.SwitchError.Code != "firmware_start_failed" || runTarget() != "b" {
		t.Errorf("fallback: %+v, run.json %s", l.SwitchError, runTarget())
	}
	// the same with another LED in the same light: the request names no target
	again := l.Session
	ans = request(control.LightRequest{LED: "nostart"})
	l = until("building with an LED", func(l control.Live) bool { return l.Switching != nil })
	if *l.Switching != (control.Switching{Target: "b", LED: "nostart", Phase: control.SwitchBuilding}) {
		t.Errorf("while building: %+v", l.Switching)
	}
	prepare <- struct{}{}
	<-ans
	l = until("the old LED again", func(l control.Live) bool {
		return l.SwitchError != nil && l.SwitchError.LED != "" && l.Phase == control.PhaseReady && l.Session != again
	})
	if l.SwitchError.Target != "b" || l.SwitchError.LED != "nostart" || l.SwitchError.Code != "firmware_start_failed" || runTarget() != "b" {
		t.Errorf("fallback: %+v, run.json %s", l.SwitchError, runTarget())
	}
	// and the instance can still be switched and stopped
	third := l.Session
	ans = light("c")
	prepare <- struct{}{}
	<-ans
	until("a light after the fallback", func(l control.Live) bool {
		return l.Session != third && l.Phase == control.PhaseReady && l.SwitchError == nil && l.Switching == nil
	})
	if runTarget() != "c" {
		t.Errorf("run.json %s", runTarget())
	}
	if _, err := c.Down(ctx); err != nil {
		t.Error(err)
	}
	if err := <-errc; err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(p.RunJSON()); !os.IsNotExist(err) {
		t.Errorf("run.json after down: %v", err)
	}
}

// testWeb is a page on a free port of this machine.
func testWeb(t *testing.T) *instance.WebSpec {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return &instance.WebSpec{WebInfo: instance.WebInfo{URL: instance.WebURL("127.0.0.1", port), Listen: "127.0.0.1", Port: port}}
}

// What the user has set lives on through a change of the light: speed, room temperature and the pause
// with the new one, and everything when the new one does not start and the old light comes back. The
// light starts cold either way.
func TestSwitchKeepsSettings(t *testing.T) {
	good := fwtest.FakeFW(t)
	broken := filepath.Join(t.TempDir(), "broken")
	if err := os.WriteFile(broken, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	other := testPlant().Battery
	other.ID = "other-cell"
	// as `up` would make them: nothing of the running light in it
	opt := Options{Switch: func(_ context.Context, p instance.Paths, spec instance.Spec, r control.LightRequest) (instance.Spec, error) {
		target := r.Target
		spec.Target, spec.Firmware, spec.Speed, spec.Paused, spec.Plant = target, good, 1, false, testPlant()
		if target == "nostart" {
			spec.Firmware = broken
		}
		spec.EEPROM = filepath.Join(p.StateDir, "eeprom-"+target+".bin")
		return spec, nil
	}}
	c, _, errc := serveFakeWith(t, opt, func(s *instance.Spec) {
		s.Web, s.Manual, s.Plant = testWeb(t), false, testPlant()
		s.Plant.Battery = other // a cell that up --battery chose
	})
	clk := clock.NewReal()
	ctx, cancel := clock.WithTimeout(context.Background(), clk, 30*time.Second)
	defer cancel()
	next := func(session string) control.Live {
		t.Helper()
		for {
			l, err := c.Live(ctx)
			if err == nil && l.Session != session && l.Phase == control.PhaseReady && l.Switching == nil {
				return l
			}
			if clk.Sleep(ctx, 5*time.Millisecond) != nil {
				t.Fatalf("no new run: %+v, %v", l, err)
			}
		}
	}
	old := next("")
	soc := 0.45
	for _, err := range []error{
		second(c.Cell(ctx, control.CellRequest{SOC: &soc})),
		second(c.Set(ctx, control.SetRequest{Values: []control.Value{{Ch: "ambient", V: 35}, {Ch: "sensor_offset", V: -3}}})),
		second(c.Speed(ctx, control.SpeedRequest{Speed: 5})),
		second(c.Pause(ctx)),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	if _, err := c.Light(ctx, control.LightRequest{Target: "nostart"}); err != nil {
		t.Fatal(err)
	}
	l := next(old.Session)
	if l.SwitchError == nil || l.Target == "nostart" {
		t.Fatalf("no fallback: %+v", l)
	}
	if l.Speed != 5 || !l.Paused || l.Cell.ID != "other-cell" || *l.Cell.SOC != 0.45 || *l.Heat.AmbientC != 35 || *l.Heat.SensorOffsetC != -3 || *l.Heat.HeadC != 35 {
		t.Errorf("the old light came back with speed %g, paused %v, cell %s at %g, heat %g C in %g C, sensor %g C",
			l.Speed, l.Paused, l.Cell.ID, *l.Cell.SOC, *l.Heat.HeadC, *l.Heat.AmbientC, *l.Heat.SensorOffsetC)
	}

	if _, err := c.Light(ctx, control.LightRequest{Target: "b"}); err != nil {
		t.Fatal(err)
	}
	l = next(l.Session)
	if l.SwitchError != nil || l.Speed != 5 || !l.Paused || *l.Heat.AmbientC != 35 || *l.Heat.HeadC != 35 {
		t.Errorf("the other light: %v, speed %g, paused %v, heat %g C in %g C", l.SwitchError, l.Speed, l.Paused, *l.Heat.HeadC, *l.Heat.AmbientC)
	}
	if l.Cell.ID != testPlant().Battery.ID || *l.Cell.SOC != testPlant().SOC || *l.Heat.SensorOffsetC != 0 {
		t.Errorf("the other light has cell %s at %g, sensor %g C; want its own", l.Cell.ID, *l.Cell.SOC, *l.Heat.SensorOffsetC)
	}
	// paused is paused, and it goes on from there
	if again, err := c.Live(ctx); err != nil || again.T != l.T {
		t.Errorf("time moved while paused: %d, then %d (%v)", l.T, again.T, err)
	}
	if _, err := c.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	for l.T < 100*ms {
		if clk.Sleep(ctx, 5*time.Millisecond) != nil {
			t.Fatal("time does not go on after resume")
		}
		l, _ = c.Live(ctx)
	}
	if _, err := c.Down(ctx); err != nil {
		t.Error(err)
	}
	if err := <-errc; err != nil {
		t.Error(err)
	}
}

func second[T any](_ T, err error) error { return err }
