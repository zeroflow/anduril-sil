// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// ------------------------------------------------------------------ harness

// wall is the e2e tests' wall clock (internal/lint: only internal/clock reads it).
var wall = clock.NewReal()

var (
	asilOnce sync.Once
	asilBin  string
	asilErr  error
)

// asilPath builds cmd/asil once per test binary into build/e2e/asil.
func asilPath(t *testing.T) string {
	t.Helper()
	root := fwtest.RepoRoot(t)
	asilOnce.Do(func() {
		asilBin = filepath.Join(root, "build", "e2e", "asil")
		out, err := exec.Command("go", "build", "-o", asilBin, filepath.Join(root, "cmd", "asil")).CombinedOutput()
		if err != nil {
			asilErr = fmt.Errorf("go build asil: %v\n%s", err, out)
		}
	})
	if asilErr != nil {
		t.Fatal(asilErr)
	}
	return asilBin
}

// isolateAsil gives the test its own XDG state and runtime dirs under a short
// /tmp path (the socket path limit), and points asil at this repo.
func isolateAsil(t *testing.T) {
	t.Helper()
	asilPath(t)
	root, err := os.MkdirTemp("/tmp", "ae2e-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "s"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "r"))
	t.Setenv("ASIL_REPO", fwtest.RepoRoot(t))
	t.Setenv("ASIL_INSTANCE", "")
}

type obj = map[string]any

// Asil runs asil and asserts exactly one JSON value on stdout and the exit
// status; it returns the value.
func Asil(t *testing.T, want int, args ...string) obj {
	t.Helper()
	return asilWithin(t, 3*time.Minute, want, args...)
}

// asilWithin is Asil with another limit for the process.
func asilWithin(t *testing.T, limit time.Duration, want int, args ...string) obj {
	t.Helper()
	ctx, cancel := clock.WithTimeout(context.Background(), wall, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, asilPath(t), args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("asil %v: %v", args, err)
	}
	if code != want {
		t.Fatalf("asil %v: exit %d, want %d\nstdout %s\nstderr %s", args, code, want, out.String(), errb.String())
	}
	dec := json.NewDecoder(&out)
	var v obj
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("asil %v: stdout is not JSON: %v", args, err)
	}
	if dec.More() {
		t.Fatalf("asil %v: more than one JSON value on stdout", args)
	}
	return v
}

func errCode(v obj) string {
	e, _ := v["error"].(obj)
	s, _ := e["code"].(string)
	return s
}

func num(v obj, k string) int64 {
	f, _ := v[k].(float64)
	return int64(f)
}

// Up starts an instance and stops it when the test ends.
func Up(t *testing.T, name string, args ...string) obj {
	t.Helper()
	v := Asil(t, 0, append([]string{"up", name}, args...)...)
	t.Cleanup(func() { Down(t, name) })
	return v
}

// Down stops an instance (no-op when it is not running).
func Down(t *testing.T, name string) obj {
	t.Helper()
	return Asil(t, 0, "down", name)
}

// Watch follows an instance with `asil watch ARGS`. StartWatch returns after
// the snapshot line; the following lines are read in the background (so the
// pipe never fills) and Rest returns them once the watch has ended.
type Watch struct {
	cmd   *exec.Cmd
	Snap  obj
	lines []obj
	bad   error
	done  chan struct{}
}

func StartWatch(t *testing.T, args ...string) *Watch {
	t.Helper()
	cmd := exec.Command(asilPath(t), append([]string{"watch"}, args...)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	w := &Watch{cmd: cmd, done: make(chan struct{})}
	t.Cleanup(func() { _ = cmd.Process.Kill(); <-w.done })
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	if !sc.Scan() {
		close(w.done)
		t.Fatalf("watch %v: no snapshot line", args)
	}
	if err := json.Unmarshal(sc.Bytes(), &w.Snap); err != nil || w.Snap["k"] != "snapshot" {
		close(w.done)
		t.Fatalf("watch %v: first line %q", args, sc.Text())
	}
	go func() {
		defer close(w.done)
		for sc.Scan() {
			var v obj
			if err := json.Unmarshal(sc.Bytes(), &v); err != nil && w.bad == nil {
				w.bad = fmt.Errorf("watch line %q: %v", sc.Text(), err)
			}
			w.lines = append(w.lines, v)
		}
		_ = cmd.Wait()
	}()
	return w
}

// Ended is closed when the watch has ended.
func (w *Watch) Ended() <-chan struct{} { return w.done }

// Rest waits until the watch ends and returns its lines after the snapshot,
// with its exit status.
func (w *Watch) Rest(t *testing.T) ([]obj, int) {
	t.Helper()
	<-w.done
	if w.bad != nil {
		t.Fatal(w.bad)
	}
	return w.lines, w.cmd.ProcessState.ExitCode()
}

// traceLines turns watch in/out lines into trace lines.
func traceLines(lines []obj) []scenario.Line {
	var out []scenario.Line
	for _, l := range lines {
		k, _ := l["k"].(string)
		if k != "in" && k != "out" {
			continue
		}
		ch, _ := l["ch"].(string)
		v, _ := l["v"].(float64)
		str, _ := l["s"].(string) // string channels (dbg.state)
		out = append(out, scenario.Line{T: num(l, "t"), K: k, Ch: ch, V: v, S: str})
	}
	return out
}

// playManual runs a scenario file on a manual instance with set and step
// (the asil-sim-control equivalence sequence), and returns the in/out events
// that watch saw from boot to down.
func playManual(t *testing.T, name, file string, upArgs ...string) run {
	t.Helper()
	sc, err := scenario.Load(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	Up(t, name, append([]string{"--manual", "--plant", "none"}, upArgs...)...) // the scenario files fix vbat and temp
	w := StartWatch(t, name)
	if num(w.Snap, "t") != 0 {
		t.Fatalf("snapshot at t=%d, want 0", num(w.Snap, "t"))
	}
	now := int64(0)
	for i := 0; i < len(sc.Events); {
		at := sc.Events[i].TMs
		if at > now {
			Asil(t, 0, "step", strconv.FormatInt(at-now, 10)+"ms", "-i", name)
			now = at
		}
		args := []string{"set", "-i", name}
		for ; i < len(sc.Events) && sc.Events[i].TMs == at; i++ {
			args = append(args, fmt.Sprintf("%s=%g", sc.Events[i].Ch, sc.Events[i].V))
		}
		Asil(t, 0, args...)
	}
	if sc.EndMs > now {
		Asil(t, 0, "step", strconv.FormatInt(sc.EndMs-now, 10)+"ms", "-i", name)
	}
	Down(t, name)
	lines, code := w.Rest(t)
	if code != 0 || len(lines) == 0 || lines[len(lines)-1]["k"] != "stopped" {
		t.Fatalf("watch ended with exit %d, last line %v", code, lines[len(lines)-1:])
	}
	// The boot inputs (seq 1..3, t=0, in the order vbat, temp, button) are
	// published before up returns, so the watch sees them in its snapshot.
	for _, l := range lines {
		if l["k"] == "lagged" {
			t.Fatalf("watch lagged: %v (the subscriber queue is too small for one step)", l)
		}
	}
	ins, _ := w.Snap["inputs"].(obj)
	var boot []scenario.Line
	for _, ch := range []string{"vbat", "temp", "button"} {
		v, ok := ins[ch].(float64)
		if !ok {
			t.Fatalf("snapshot inputs %v", ins)
		}
		boot = append(boot, scenario.Line{T: 0, K: "in", Ch: ch, V: v})
	}
	if num(w.Snap, "seq") < 3 {
		t.Fatalf("snapshot seq %d does not cover the boot inputs", num(w.Snap, "seq"))
	}
	return run{lines: append(boot, traceLines(lines)...)}
}

// ------------------------------------------------------------------ 6.1

func TestAsilSmoke(t *testing.T) {
	isolateAsil(t)
	up := Up(t, "a", "--manual")
	if up["target"] != target || up["commit"] != lockCommit(t) || up["mode"] != "manual" {
		t.Errorf("up: %v", up)
	}
	st := Asil(t, 0, "status", "a")
	if st["phase"] != "ready" || num(st, "boots") != 1 || num(st, "t") != 0 {
		t.Errorf("status: %v", st)
	}
	if d := Down(t, "a"); d["stopped"] != true {
		t.Errorf("down: %v", d)
	}
	if v := Asil(t, 1, "status", "a"); errCode(v) != "not_running" {
		t.Errorf("status after down: %v", v)
	}
}

// ------------------------------------------------------------------ 6.2

func TestAsilTwoInstances(t *testing.T) {
	isolateAsil(t)
	Up(t, "a", "--manual")
	Up(t, "b", "--manual")

	Asil(t, 0, "step", "1s", "-i", "a")
	if st := Asil(t, 0, "status", "a"); num(st, "t") != 1000000 {
		t.Errorf("a: %v", st)
	}
	if st := Asil(t, 0, "status", "b"); num(st, "t") != 0 {
		t.Errorf("b moved with a: %v", st)
	}

	v := Asil(t, 1, "status")
	e, _ := v["error"].(obj)
	d, _ := e["detail"].(obj)
	if errCode(v) != "instance_ambiguous" || fmt.Sprint(d["candidates"]) != "[a b]" {
		t.Errorf("ambiguous: %v", v)
	}
	t.Setenv("ASIL_INSTANCE", "b")
	if st := Asil(t, 0, "status"); st["instance"] != "b" {
		t.Errorf("ASIL_INSTANCE=b: %v", st)
	}
	if st := Asil(t, 0, "status", "a"); st["instance"] != "a" {
		t.Errorf("positional a over ASIL_INSTANCE=b: %v", st)
	}
	t.Setenv("ASIL_INSTANCE", "")

	Down(t, "a")
	if st := Asil(t, 0, "status"); st["instance"] != "b" || st["phase"] != "ready" {
		t.Errorf("b after down a: %v", st)
	}
}

func alive(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	// field 3 is the state; Z is a zombie
	f := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:]))
	return len(f) > 0 && f[0] != "Z"
}

func TestAsilKillSupervisor(t *testing.T) {
	isolateAsil(t)
	Up(t, "a")
	st := Asil(t, 0, "status", "a")
	pid, fw := int(num(st, "pid")), int(num(st, "fw_pid"))
	if pid == 0 || fw == 0 || !alive(fw) {
		t.Fatalf("status: %v", st)
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	start := wall.Now()
	for alive(fw) || alive(pid) {
		if wall.Now()-start > 5*time.Second {
			t.Fatalf("after SIGKILL of the supervisor %d: supervisor alive %v, firmware %d alive %v", pid, alive(pid), fw, alive(fw))
		}
		_ = wall.Sleep(context.Background(), 20*time.Millisecond)
	}
	if v := Asil(t, 1, "status", "a"); errCode(v) != "not_running" {
		t.Errorf("status after SIGKILL: %v", v)
	}
	if v := Asil(t, 0, "list"); fmt.Sprint(v["instances"]) != "[]" {
		t.Errorf("list after SIGKILL: %v", v)
	}
	// the instance can be started again
	Up(t, "a", "--manual")
}

// The ramp toggle of d3aa-ramp-toggle.json saves the stepped ramp into the
// instance's EEPROM; after down and up, a hold ramps in fewer DAC levels than
// with --fresh-eeprom (as TestD3AAEEPROMPersists does with scenario files).
func TestAsilEEPROMSurvivesDownUp(t *testing.T) {
	isolateAsil(t)
	playManual(t, "a", "d3aa-ramp-toggle.json")
	ee := filepath.Join(os.Getenv("XDG_STATE_HOME"), "asil", "a", "eeprom.bin")
	b, err := os.ReadFile(ee)
	if err != nil || len(b) == 0 || bytes.Count(b, []byte{0xFF}) == len(b) {
		t.Fatalf("eeprom.bin after the toggle: %d bytes, %v", len(b), err)
	}
	toggled := holdDAC(playManual(t, "a", "d3aa-ramp-hold.json"))
	fresh := holdDAC(playManual(t, "a", "d3aa-ramp-hold.json", "--fresh-eeprom"))
	if distinct(toggled) >= distinct(fresh) || distinct(fresh) == 0 {
		t.Errorf("hold after the toggle passes %d DAC levels, with --fresh-eeprom %d: want fewer", distinct(toggled), distinct(fresh))
	}
	t.Logf("DAC levels during the hold: toggled %d, fresh %d", distinct(toggled), distinct(fresh))
}

// ------------------------------------------------------------------ 6.3

// The step/set sequence of asil-sim-control "Manual-mode equivalence" gives
// the in/out events of the d3aa-click.json trace up to 20000 ms.
func TestAsilManualEquivalence(t *testing.T) {
	isolateAsil(t)
	got := playManual(t, "a", "d3aa-click.json").lines
	want := play(t, "d3aa-click.json", "d3aa-click-ref", false, scenario.Options{}).lines
	want = slices.DeleteFunc(want, func(l scenario.Line) bool { return l.K != "in" && l.K != "out" || l.T > 20000*ms })
	got = slices.DeleteFunc(got, func(l scenario.Line) bool { return l.T > 20000*ms })
	if len(got) != len(want) {
		t.Errorf("%d events, scenario trace %d", len(got), len(want))
	}
	for i := range min(len(got), len(want)) {
		if got[i] != want[i] {
			t.Fatalf("event %d: %+v, scenario trace %+v", i, got[i], want[i])
		}
	}
}

// A manual press 1C with the default timing turns the main LED on.
func TestAsilManualPress1C(t *testing.T) {
	isolateAsil(t)
	Up(t, "a", "--manual")
	Asil(t, 0, "step", "8s")
	p := Asil(t, 0, "press", "1C")
	if num(p, "first_t") != 8000*ms || num(p, "last_t") != 8060*ms || num(p, "t") != 8060*ms {
		t.Errorf("press: %v", p)
	}
	Asil(t, 0, "step", "1s")
	st := Asil(t, 0, "status")
	outs, _ := st["outputs"].(obj)
	if outs["reg.dac0_data"] != float64(level50) {
		t.Errorf("after press 1C: dac0_data %v, want level 50 (%#x)", outs["reg.dac0_data"], level50)
	}
}

// ------------------------------------------------------------------ 6.4

func TestAsilRealtimePress(t *testing.T) {
	isolateAsil(t)
	Up(t, "a", "--speed", "10")
	// standby after boot is at 4.6 s sim, 0.46 s wall at speed 10
	start := wall.Now()
	for num(Asil(t, 0, "status"), "t") < 5000*ms {
		if wall.Now()-start > 10*time.Second {
			t.Fatal("sim time did not reach 5 s")
		}
		_ = wall.Sleep(context.Background(), 50*time.Millisecond)
	}
	w := StartWatch(t, "--ch", "reg.dac0_data", "--count", "1")
	p := Asil(t, 0, "press", "1C")
	if num(p, "last_t")-num(p, "first_t") != 60*ms {
		t.Errorf("press: %v", p)
	}
	timeout := wall.NewTimer(10 * time.Second)
	defer timeout.Stop()
	select {
	case <-w.Ended():
	case <-timeout.C():
		t.Fatal("no DAC change within 10 s after press 1C")
	}
	lines, code := w.Rest(t)
	if code != 0 || len(lines) != 1 || lines[0]["ch"] != "reg.dac0_data" || lines[0]["v"] == float64(0) || num(lines[0], "t") < num(p, "first_t") {
		t.Errorf("watch: exit %d, lines %v", code, lines)
	}
	st := Asil(t, 0, "status")
	if lag := num(st, "lag_us"); lag >= 2000000 || num(st, "skipped_us") != 0 {
		t.Errorf("lag %d µs, skipped %d µs", lag, num(st, "skipped_us"))
	}
}

func TestAsilRunIdentical(t *testing.T) {
	isolateAsil(t)
	trace := filepath.Join(t.TempDir(), "click.ndjson")
	v := Asil(t, 0, "run", "testdata/d3aa-click.json", "--trace", trace)
	end, _ := v["end"].(obj)
	if end["reason"] != "bye" || num(end, "t") != 20000*ms || num(end, "status") != 0 || v["target"] != target || v["commit"] != lockCommit(t) {
		t.Errorf("run: %v", v)
	}
	got, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	want := play(t, "d3aa-click.json", "d3aa-click-run", false, scenario.Options{}).raw
	if !bytes.Equal(got, want) {
		t.Errorf("asil run trace (%d bytes) differs from the scenario driver's (%d bytes)", len(got), len(want))
	}
}
