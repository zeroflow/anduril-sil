// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/kong"

	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// TestMain doubles as asil: up re-executes the test binary as "serve NAME".
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "serve" {
		os.Exit(Main(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func isolate(t *testing.T) {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "acli-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "s"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "r"))
	t.Setenv(envInstance, "")
}

// run executes asil and returns stdout, stderr and the exit status.
func run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Execute(args, &out, &errb)
	return out.String(), errb.String(), code
}

// one runs asil and asserts exactly one JSON object on stdout and the exit
// status; it returns the decoded object.
func one(t *testing.T, want int, args ...string) map[string]any {
	t.Helper()
	out, errs, code := run(t, args...)
	if code != want {
		t.Fatalf("asil %v: exit %d, want %d\nstdout %s\nstderr %s", args, code, want, out, errs)
	}
	dec := json.NewDecoder(strings.NewReader(out))
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("asil %v: stdout %q: %v", args, out, err)
	}
	if dec.More() {
		t.Fatalf("asil %v: more than one JSON value on stdout: %q", args, out)
	}
	if want != 0 {
		e, _ := v["error"].(map[string]any)
		if e == nil || e["code"] == "" || e["message"] == "" {
			t.Fatalf("asil %v: no error object: %q", args, out)
		}
		if n := strings.Count(strings.TrimSpace(errs), "\n"); errs == "" || n != 0 {
			t.Errorf("asil %v: stderr is not one line: %q", args, errs)
		}
	}
	return v
}

func errCode(v map[string]any) string {
	e, _ := v["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}

func keys(t *testing.T, v map[string]any, ks ...string) {
	t.Helper()
	for _, k := range ks {
		if _, ok := v[k]; !ok {
			t.Errorf("missing %q in %v", k, v)
		}
	}
}

func TestContract(t *testing.T) {
	isolate(t)
	if v := one(t, 1, "status", "--bogus"); errCode(v) != "invalid_argument" {
		t.Errorf("unknown flag: %v", v)
	}
	if v := one(t, 1, "frobnicate"); errCode(v) != "invalid_argument" {
		t.Errorf("unknown command: %v", v)
	}
	out, errs, code := run(t, "--help")
	if code != 0 || strings.TrimSpace(out) != `{"help":true}` || !strings.Contains(errs, "Usage") {
		t.Errorf("--help: exit %d stdout %q stderr %q", code, out, errs)
	}
	if v := one(t, 1, "status", "nope"); errCode(v) != "not_running" {
		t.Errorf("status of a stopped instance: %v", v)
	}
	if v := one(t, 1, "status"); errCode(v) != "instance_ambiguous" {
		t.Errorf("status without instances: %v", v)
	}
	if v := one(t, 1, "status", "a", "-i", "b"); errCode(v) != "invalid_argument" {
		t.Errorf("positional vs -i: %v", v)
	}
	if v := one(t, 1, "set", "volume=3"); errCode(v) != "unknown_channel" {
		t.Errorf("set unknown channel: %v", v)
	}
	if v := one(t, 1, "set", "vbat=x"); errCode(v) != "value_out_of_range" {
		t.Errorf("set non-number: %v", v)
	}
	if v := one(t, 1, "press", "21C"); errCode(v) != "invalid_argument" {
		t.Errorf("press 21C: %v", v)
	}
	if v := one(t, 1, "up", "Bad_Name", "--target", "fake"); errCode(v) != "invalid_name" {
		t.Errorf("up bad name: %v", v)
	}
	// plant flags: all fail before anything is built or started
	for _, c := range []struct {
		code string
		args []string
	}{
		{"invalid_argument", []string{"up", "a", "--backend", "qemu"}},
		{"invalid_argument", []string{"up", "a", "--backend", "avr", "--fw", "/bin/true"}},
		{"backend_unavailable", []string{"up", "a", "--target", "fake", "--backend", "avr"}},
		{"backend_unavailable", []string{"up", "a", "--target", "hank/emisar-d4k-3ch", "--backend", "host"}},
		{"backend_unavailable", []string{"check", "--target", "hank/emisar-d4k-3ch", "--backend", "host", "--out", t.TempDir()}},
		{"backend_unavailable", []string{"compare", "--target", "hank/emisar-d4k-3ch", "--backends", "host,yasimavr", "--out", t.TempDir()}},
		{"backend_unavailable", []string{"compare", "--target", "fake", "--out", t.TempDir()}},
		{"backend_unavailable", []string{"up", "a", "--target", "hank/emisar-d3aa", "--backend", "simavr"}},
		{"invalid_argument", []string{"compare", "--target", "hank/emisar-d4k-3ch", "--backends", "avr,yasimavr", "--out", t.TempDir()}},
		{"invalid_argument", []string{"compare", "--target", "hank/emisar-d4k-3ch", "--backends", "simavr", "--out", t.TempDir()}},
		{"invalid_argument", []string{"check", "--target", "hank/emisar-d4k-3ch", "--backend", "simavr", "--update-golden", "--out", t.TempDir()}},
		{"invalid_argument", []string{"compare", "--target", "fireflies/lume-x1/attiny1616"}},
		{"invalid_argument", []string{"compare", "--out", t.TempDir()}},
		{"invalid_argument", []string{"compare", "--target", "fireflies/lume-x1/attiny1616", "--out", t.TempDir(), "--only", "no-such-scenario"}},
		{"invalid_argument", []string{"up", "a", "--plant", "maybe"}},
		{"invalid_argument", []string{"up", "a", "--vbat", "3.0"}},
		{"invalid_argument", []string{"up", "a", "--plant", "none", "--battery", "nimh-aa"}},
		{"value_out_of_range", []string{"up", "a", "--soc", "1.5"}},
		{"value_out_of_range", []string{"up", "a", "--ambient", "70"}},
		{"unknown_model", []string{"up", "a", "--battery", "nimh"}},
		{"battery_incompatible", []string{"up", "a", "--battery", "samsung-50s"}},
		{"no_light_model", []string{"up", "a", "--target", "fake", "--plant", "on"}},
		{"value_out_of_range", []string{"set", "ambient=70"}},
		{"value_out_of_range", []string{"cell", "--soc", "1.5"}},
		{"invalid_argument", []string{"tailcap", "ajar"}},
		{"invalid_argument", []string{"speed", "0"}},
		{"invalid_argument", []string{"history", "--window", "2h"}},
		{"invalid_argument", []string{"history", "--window", "60"}},
		{"invalid_argument", []string{"history", "--points", "1"}},
		{"invalid_argument", []string{"recording"}},
		{"invalid_argument", []string{"up", "a", "--web-port", "9000"}},
		{"invalid_argument", []string{"up", "a", "--listen", "0.0.0.0"}},
		{"invalid_argument", []string{"up", "a", "--web", "--listen", "here"}},
		{"invalid_argument", []string{"up", "a", "--web", "--allow-host", "a_b"}},
		{"invalid_argument", []string{"up", "a", "--web", "--ui-dir", "/nonexistent"}},
		{"invalid_argument", []string{"up", "a", "--web", "--web-port", "80", "--target", "fake", "--fw", fwtest.FakeFW(t)}},
	} {
		v := one(t, 1, c.args...)
		if errCode(v) != c.code {
			t.Errorf("asil %v: %v, want %s", c.args, v, c.code)
		}
		d, _ := v["error"].(map[string]any)["detail"].(map[string]any)
		switch c.code {
		case "unknown_model":
			if !strings.Contains(fmt.Sprint(d["candidates"]), "nimh-aa") {
				t.Errorf("candidates %v", d["candidates"])
			}
		case "battery_incompatible":
			if d["form_factor"] != "21700" || !strings.Contains(fmt.Sprint(d["accepted"]), "14500") {
				t.Errorf("detail %v", d)
			}
		}
	}

	// --quiet success: stdout one value, stderr empty
	out, errs, code = run(t, "--quiet", "list")
	if code != 0 || strings.TrimSpace(out) != `{"instances":[]}` || errs != "" {
		t.Errorf("--quiet list: exit %d stdout %q stderr %q", code, out, errs)
	}
	// --quiet failure still prints the error object and its stderr line
	if v := one(t, 1, "--quiet", "down", "-i", "Bad_Name"); errCode(v) != "invalid_name" {
		t.Errorf("--quiet failure: %v", v)
	}
}

// TestCommands runs each instance command once against a live fake-firmware
// instance and checks its JSON shape.
func TestCommands(t *testing.T) {
	isolate(t)
	fw := fwtest.FakeFW(t)
	up := one(t, 0, "--quiet", "up", "a", "--target", "fake", "--fw", fw, "--manual")
	t.Cleanup(func() { run(t, "down", "a") })
	keys(t, up, "instance", "pid", "target", "commit", "backend", "mode", "speed")
	if up["instance"] != "a" || up["mode"] != "manual" || up["target"] != "fake" || up["backend"] != "host" {
		t.Errorf("up: %v", up)
	}
	if v := one(t, 1, "up", "a", "--target", "fake", "--fw", fw, "--manual"); errCode(v) != "already_running" {
		t.Errorf("second up: %v", v)
	}

	st := one(t, 0, "status") // the single live instance
	keys(t, st, "schema", "instance", "pid", "phase", "target", "commit", "backend", "mode", "speed", "t", "inputs", "outputs", "boots", "last_end", "lag_us", "skipped_us")
	if st["phase"] != "ready" || st["instance"] != "a" || st["backend"] != "host" {
		t.Errorf("status: %v", st)
	}

	ls := one(t, 0, "list")
	insts, _ := ls["instances"].([]any)
	if len(insts) != 1 {
		t.Fatalf("list: %v", ls)
	}
	keys(t, insts[0].(map[string]any), "instance", "pid", "phase", "target", "mode", "t")

	set := one(t, 0, "set", "vbat=3.2", "temp=45")
	keys(t, set, "t", "values")

	step := one(t, 0, "step", "150ms")
	keys(t, step, "t", "out_changes")
	if step["t"] != float64(150000) {
		t.Errorf("step: %v", step)
	}

	press := one(t, 0, "press", "2C", "-i", "a")
	keys(t, press, "seq", "first_t", "last_t", "edges", "t")
	if press["edges"] != float64(4) {
		t.Errorf("press: %v", press)
	}

	// watch: the snapshot line, then one matching event, then the relay stops
	t.Setenv(envInstance, "a")
	pr, pw := io.Pipe()
	codec := make(chan int, 1)
	go func() {
		var errb bytes.Buffer
		codec <- Execute([]string{"watch", "--kind", "in", "--ch", "temp", "--count", "1"}, pw, &errb)
		pw.Close()
	}()
	sc := bufio.NewScanner(pr)
	var lines []map[string]any
	for sc.Scan() {
		var v map[string]any
		if err := json.Unmarshal(sc.Bytes(), &v); err != nil {
			t.Fatalf("watch line %q: %v", sc.Text(), err)
		}
		lines = append(lines, v)
		if len(lines) == 1 {
			one(t, 0, "set", "vbat=3.0") // filtered out
			one(t, 0, "set", "temp=30")
		}
	}
	if c := <-codec; c != 0 {
		t.Errorf("watch exit %d", c)
	}
	if len(lines) != 2 || lines[0]["k"] != "snapshot" || lines[1]["k"] != "in" || lines[1]["ch"] != "temp" || lines[1]["v"] != float64(30) {
		t.Errorf("watch lines: %v", lines)
	}

	down := one(t, 0, "down")
	if down["instance"] != "a" || down["stopped"] != true {
		t.Errorf("down: %v", down)
	}
	if down := one(t, 0, "down", "a"); down["stopped"] != false {
		t.Errorf("second down: %v", down)
	}
}

// fakeScenario as in internal/scenario: boot, a press at 200 ms, release at
// 300 ms, end at 400 ms.
const fakeScenario = `{
  "initial": [{"ch": "vbat", "v": 3.7}, {"ch": "temp", "v": 25}],
  "events": [{"t_ms": 200, "ch": "button", "v": 1}, {"t_ms": 300, "ch": "button", "v": 0}],
  "end_ms": 400
}`

func TestRun(t *testing.T) {
	dir := t.TempDir()
	sc := filepath.Join(dir, "sc.json")
	if err := os.WriteFile(sc, []byte(fakeScenario), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"events": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(dir, "trace.ndjson")

	if v := one(t, 1, "run", sc); errCode(v) != "invalid_argument" {
		t.Errorf("run without --trace: %v", v)
	}
	// the scenario is checked before the firmware: a missing --fw is not reached
	if v := one(t, 1, "run", bad, "--trace", trace, "--fw", filepath.Join(dir, "missing")); errCode(v) != "invalid_scenario" {
		t.Errorf("invalid scenario: %v", v)
	}
	if _, err := os.Stat(trace); err == nil {
		t.Errorf("trace written for an invalid scenario")
	}

	fw := fwtest.FakeFW(t)
	v := one(t, 0, "run", sc, "--trace", trace, "--target", "fake", "--fw", fw, "--grant-us", "7000")
	keys(t, v, "end", "target", "commit", "trace")
	end, _ := v["end"].(map[string]any)
	if end["reason"] != "bye" || end["t"] != float64(400000) || end["status"] != float64(0) || v["trace"] != trace || v["commit"] == "" || v["target"] == "" {
		t.Errorf("run result: %v", v)
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	lines := ndjson(t, string(data))
	if len(lines) != 18 || lines[17]["k"] != "end" || lines[17]["reason"] != "bye" {
		t.Errorf("trace: %s", data)
	}
}

func ndjson(t *testing.T, s string) []map[string]any {
	t.Helper()
	var out []map[string]any
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		var v map[string]any
		if err := json.Unmarshal(sc.Bytes(), &v); err != nil {
			t.Fatalf("line %q: %v", sc.Text(), err)
		}
		out = append(out, v)
	}
	return out
}

// asil check: --out is required (nothing is built), a target without a
// manifest is no_suite, --only must name a scenario or replay, and help
// lists the commands.
func TestCheckFlags(t *testing.T) {
	isolate(t)
	if v := one(t, 1, "check"); errCode(v) != "invalid_argument" {
		t.Errorf("check without --out: %v", v)
	}
	if v := one(t, 1, "check", "--target", "hank/no-such-light", "--out", t.TempDir()); errCode(v) != "no_suite" {
		t.Errorf("check of a target without a suite: %v", v)
	}
	if _, err := os.Stat(filepath.Join(fwtest.RepoRoot(t), "suite", "hank", "emisar-d3aa", "suite.toml")); err == nil {
		if v := one(t, 1, "check", "--out", t.TempDir(), "--only", "no-such-scenario"); errCode(v) != "invalid_argument" {
			t.Errorf("check --only unknown: %v", v)
		}
	}
	_, errs, code := run(t, "--help")
	for _, c := range []string{"up", "down", "status", "list", "set", "press", "step", "watch", "run", "check", "compare",
		"tailcap", "cell", "pause", "resume", "speed", "live", "history", "catalog", "recording"} {
		if code != 0 || !strings.Contains(errs, "\n  "+c) {
			t.Errorf("help does not list %s:\n%s", c, errs)
		}
	}
	if strings.Contains(errs, "\n  serve") {
		t.Error("help lists the hidden serve command")
	}
	_, errs, code = run(t, "check", "--help")
	for _, f := range []string{"--target", "--backend", "--out", "--update-golden", "--only"} {
		if code != 0 || !strings.Contains(errs, f) {
			t.Errorf("check --help lacks %s:\n%s", f, errs)
		}
	}
}

// Every operation has its command: the CLI column of its row parses and names it.
func TestEveryOperationHasACommand(t *testing.T) {
	for _, op := range control.Operations {
		var c CLI
		parser, err := kong.New(&c, kong.Name("asil"))
		if err != nil {
			t.Fatal(err)
		}
		ctx, err := parser.Parse(strings.Fields(op.CLI))
		if err != nil {
			t.Errorf("%s: asil %s: %v", op.Name, op.CLI, err)
			continue
		}
		if got := strings.Fields(ctx.Command())[0]; got != op.Name {
			t.Errorf("operation %s has the command %s", op.Name, got)
		}
	}
}

// The page's commands against an instance with --web and without a plant.
func TestPageCommands(t *testing.T) {
	isolate(t)
	fw := fwtest.FakeFW(t)
	up := one(t, 0, "--quiet", "up", "a", "--target", "fake", "--fw", fw, "--web")
	t.Cleanup(func() { run(t, "down", "a") })
	web, _ := up["web"].(map[string]any)
	url, _ := web["url"].(string)
	if !strings.HasPrefix(url, "http://127.0.0.1:") || web["listen"] != "127.0.0.1" {
		t.Fatalf("up: %v", up)
	}
	st := one(t, 0, "status")
	if w, _ := st["web"].(map[string]any); w["url"] != url {
		t.Errorf("status: %v", st["web"])
	}
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(page), "<html") {
		t.Errorf("page: %d %s", res.StatusCode, page)
	}

	if v := one(t, 0, "pause"); v["paused"] != true {
		t.Errorf("pause: %v", v)
	}
	if v := one(t, 1, "press", "1C"); errCode(v) != "paused" {
		t.Errorf("press while paused: %v", v)
	}
	one(t, 0, "step", "100ms")
	if v := one(t, 0, "speed", "5"); v["speed"] != float64(5) || v["paused"] != true {
		t.Errorf("speed: %v", v)
	}
	if v := one(t, 0, "resume"); v["paused"] != false {
		t.Errorf("resume: %v", v)
	}
	one(t, 0, "press", "2C")
	live := one(t, 0, "live")
	clicks, _ := live["clicks"].([]any)
	if len(clicks) != 1 || clicks[0].(map[string]any)["seq"] != "2C" {
		t.Errorf("clicks: %v", live["clicks"])
	}
	if live["cell"] != nil || live["aux"] != nil || live["tailcap"] != "closed" {
		t.Errorf("live without a plant: %v", live)
	}
	hist := one(t, 0, "history", "--window", "10s", "--points", "50")
	if rows, _ := hist["samples"].([]any); len(rows) == 0 || len(rows) > 50 {
		t.Errorf("history: %d rows", len(rows))
	}
	if v := one(t, 0, "tailcap", "open"); v["tailcap"] != "open" {
		t.Errorf("tailcap: %v", v)
	}
	if st := one(t, 0, "status"); st["phase"] != "off" || st["tailcap"] != "open" {
		t.Errorf("status: %v", st)
	}
	one(t, 0, "tailcap", "closed")
	if v := one(t, 1, "cell"); errCode(v) != "wrong_mode" {
		t.Errorf("cell without a plant: %v", v)
	}
	cat := one(t, 0, "catalog")
	if lights, _ := cat["lights"].([]any); len(lights) != 7 || cat["light"] != nil {
		t.Errorf("catalog: %v", cat)
	}
	if v := one(t, 1, "recording", "d1v2-turbo-run3"); errCode(v) != "unknown_recording" {
		t.Errorf("recording without a light: %v", v)
	}
	// the port belongs to the instance, whatever holds it
	one(t, 0, "down", "a")
	port := strings.Trim(strings.TrimPrefix(url, "http://127.0.0.1:"), "/")
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	if v := one(t, 2, "up", "a", "--target", "fake", "--fw", fw, "--web"); errCode(v) != "port_in_use" {
		t.Errorf("up on a taken port: %v", v)
	}
	_ = ln.Close()
	up = one(t, 0, "up", "a", "--target", "fake", "--fw", fw, "--web", "--fresh-eeprom")
	if w, _ := up["web"].(map[string]any); w["url"] != url {
		t.Errorf("the port moved: %v", up)
	}
	one(t, 0, "down", "a")
	up = one(t, 0, "up", "a", "--target", "fake", "--fw", fw)
	if _, there := up["web"]; there {
		t.Errorf("a page without --web: %v", up)
	}
	if v := one(t, 1, "live"); errCode(v) != "wrong_mode" {
		t.Errorf("live without --web: %v", v)
	}
}
