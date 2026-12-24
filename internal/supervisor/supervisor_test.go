// SPDX-License-Identifier: GPL-3.0-or-later

package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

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
	if err := instance.WriteSpec(p, spec); err != nil {
		t.Fatal(err)
	}
	errc := make(chan error, 1)
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	go func() { errc <- Serve(context.Background(), "a", log, Options{}) }()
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
