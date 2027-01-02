// SPDX-License-Identifier: GPL-3.0-or-later

package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/instance"
	"github.com/zeroflow/anduril-sil/internal/supervisor"
)

// TestMain doubles as the supervisor: Up re-executes the test binary as
// "serve NAME".
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "serve" {
		log := slog.New(slog.NewTextHandler(os.Stderr, nil))
		if err := supervisor.Serve(context.Background(), os.Args[2], log, supervisor.Options{}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func code(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func isolate(t *testing.T) {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "alc-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "s"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "r"))
}

func fakeUp(t *testing.T, name string) UpOptions {
	return UpOptions{Name: name, Target: "fake", FW: fwtest.FakeFW(t), Manual: true, Speed: 1, VBat: f(3.7), Temp: f(25), WallLimitS: 10}
}

func TestUpStatusDown(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	res, err := Up(ctx, fakeUp(t, "a"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = Down(ctx, "a") })
	if res.Instance != "a" || res.PID == 0 || res.Target != "fake" || res.Commit == "" || res.Mode != "manual" || res.Speed != 1 || res.Plant != nil {
		t.Errorf("up result %+v", res)
	}
	p, _ := instance.PathsFor("a")
	rf, err := instance.ReadRunFile(p)
	if err != nil || rf.PID != res.PID {
		t.Fatalf("run.json %+v, %v", rf, err)
	}
	if live, err := instance.Live(); err != nil || len(live) != 1 || live[0] != "a" {
		t.Errorf("live %v, %v", live, err)
	}
	st, err := control.Dial(p.APISock()).Status(ctx)
	if err != nil || st.Phase != control.PhaseReady || st.FwPID == 0 {
		t.Fatalf("status %+v, %v", st, err)
	}

	if _, err := Up(ctx, fakeUp(t, "a")); code(err) != "already_running" || apperr.ExitCode(err) != 1 {
		t.Errorf("second up = %v", err)
	}
	if _, err := control.Dial(p.APISock()).Status(ctx); err != nil {
		t.Errorf("the live instance was disturbed: %v", err)
	}

	d, err := Down(ctx, "a")
	if err != nil || !d.Stopped {
		t.Fatalf("down = %+v, %v", d, err)
	}
	if instance.Alive(res.PID) || instance.Alive(st.FwPID) {
		t.Errorf("supervisor %d or firmware %d still alive", res.PID, st.FwPID)
	}
	if _, err := os.Stat(p.RunDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("run dir left behind")
	}
	if d, err := Down(ctx, "a"); err != nil || d.Stopped {
		t.Errorf("down of a stopped instance = %+v, %v", d, err)
	}
	if _, err := os.Stat(p.IdentityJSON()); err != nil {
		t.Errorf("identity.json gone after down: %v", err)
	}
}

func TestTargetMismatch(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	if _, err := Up(ctx, fakeUp(t, "a")); err != nil {
		t.Fatal(err)
	}
	if _, err := Down(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	p, _ := instance.PathsFor("a")
	if err := os.WriteFile(p.EEPROM(), []byte{1, 2, 3}, 0o600); err != nil {
		t.Fatal(err)
	}
	o := fakeUp(t, "a")
	o.Target, o.Plant = DefaultTarget, PlantNone // the fake firmware under the D3AA name
	if _, err := Up(ctx, o); code(err) != "target_mismatch" || apperr.ExitCode(err) != 1 {
		t.Fatalf("up with another target = %v", err)
	}
	if _, err := os.Stat(p.EEPROM()); err != nil {
		t.Errorf("a refused up touched the EEPROM: %v", err)
	}
	o.FreshEEPROM = true
	if _, err := Up(ctx, o); err != nil {
		t.Fatalf("up --fresh-eeprom: %v", err)
	}
	t.Cleanup(func() { _, _ = Down(ctx, "a") })
	if id, _, _ := instance.ReadIdentity(p); id.Target != DefaultTarget {
		t.Errorf("identity target %q after --fresh-eeprom", id.Target)
	}
}

func TestServeFailed(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	o := fakeUp(t, "a")
	o.FW = "/bin/false"
	_, err := Up(ctx, o)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != "serve_failed" || ae.Exit != 2 {
		t.Fatalf("up with a firmware that exits = %v", err)
	}
	if _, ok := ae.Detail["serve_log"]; !ok {
		t.Errorf("no serve_log in %v", ae.Detail)
	}
	if live, _ := instance.Live(); len(live) != 0 {
		t.Errorf("live after serve_failed: %v", live)
	}
	p, _ := instance.PathsFor("a")
	if _, err := os.Stat(p.RunDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("run dir left behind after serve_failed")
	}
}

func f(v float64) *float64 { return &v }

const d3aa = "hank/emisar-d3aa"

func TestUpValidation(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	for _, c := range []struct {
		mod  func(*UpOptions)
		code string
	}{
		{func(o *UpOptions) { o.Name = "Bad_Name" }, "invalid_name"},
		{func(o *UpOptions) { o.VBat = f(11) }, "value_out_of_range"},
		{func(o *UpOptions) { o.Temp = f(-41) }, "value_out_of_range"},
		// plant flags (asil-instance "Plant mode at up", "Plant boot inputs")
		{func(o *UpOptions) { o.Plant = "maybe" }, "invalid_argument"},
		{func(o *UpOptions) { o.Plant = PlantOn }, "invalid_argument"}, // with --vbat
		{func(o *UpOptions) { o.Plant, o.VBat, o.Temp = PlantOn, nil, nil }, "no_light_model"},
		{func(o *UpOptions) { o.Plant, o.Battery = PlantNone, "nimh-aa" }, "invalid_argument"},
		{func(o *UpOptions) { o.Plant, o.SOC = PlantNone, f(0.5) }, "invalid_argument"},
		{func(o *UpOptions) { o.Ambient = f(30) }, "invalid_argument"}, // auto, fake has no light model
		{func(o *UpOptions) { o.SOC = f(1.5) }, "value_out_of_range"},
		{func(o *UpOptions) { o.Ambient = f(61) }, "value_out_of_range"},
		// the D3AA has a light model: the plant is on by default
		{func(o *UpOptions) { o.Target = d3aa }, "invalid_argument"}, // with --vbat
		{func(o *UpOptions) { o.Target, o.VBat, o.Temp, o.Battery = d3aa, nil, nil, "nimh" }, "unknown_model"},
		{func(o *UpOptions) { o.Target, o.VBat, o.Temp, o.LED = d3aa, nil, nil, "nope" }, "unknown_model"},
		{func(o *UpOptions) { o.Target, o.VBat, o.Temp, o.LED = d3aa, nil, nil, "luminus-sft40-6500k" }, "led_incompatible"}, // fitted to the D1
		{func(o *UpOptions) { o.Plant, o.LED = PlantNone, "nichia-519a-5000k-r9080" }, "invalid_argument"},
		{func(o *UpOptions) { o.Speed = 1001 }, "invalid_argument"},
		{func(o *UpOptions) { o.FW = "/nonexistent" }, "invalid_argument"},
	} {
		o := fakeUp(t, "v")
		c.mod(&o)
		if _, err := Up(ctx, o); code(err) != c.code {
			t.Errorf("up %+v = %v, want %s", o, err, c.code)
		}
	}
}

// stubRepo makes a directory that looks like the repo, with a build script.
func stubRepo(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"anduril.lock", "go.mod"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Mkdir(filepath.Join(dir, "bin"), 0o755)
	if err := os.WriteFile(filepath.Join(dir, "bin", "build-fw.sh"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestResolveFirmware(t *testing.T) {
	ctx := context.Background()
	repo := stubRepo(t, `echo "building $1" >&2; echo /bin/true`)
	t.Setenv("ASIL_REPO", repo)
	log := filepath.Join(t.TempDir(), "build.log")
	fw, err := ResolveFirmware(ctx, "", "fake", "", log)
	if err != nil || fw != "/bin/true" {
		t.Fatalf("ResolveFirmware = %q, %v", fw, err)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "building --fake") {
		t.Errorf("build log %q: target fake must map to --fake", b)
	}

	failing := stubRepo(t, `for i in $(seq 1 50); do echo "line $i" >&2; done; exit 1`)
	t.Setenv("ASIL_REPO", failing)
	_, err = ResolveFirmware(ctx, "", "no/such-target", "", log)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != "build_failed" || ae.Exit != 2 {
		t.Fatalf("failing build = %v", err)
	}
	tail, _ := ae.Detail["tail"].(string)
	if lines := strings.Split(tail, "\n"); len(lines) != 40 || lines[0] != "line 11" || lines[39] != "line 50" {
		t.Errorf("tail %q", tail)
	}

	t.Setenv("ASIL_REPO", t.TempDir())
	if _, err := ResolveFirmware(ctx, "", "fake", "", log); code(err) != "repo_not_found" || apperr.ExitCode(err) != 1 {
		t.Errorf("ASIL_REPO without a repo = %v", err)
	}
	t.Setenv("ASIL_REPO", "")
	t.Chdir(t.TempDir())
	if root, err := RepoRoot(); err == nil {
		t.Errorf("RepoRoot outside the repo = %q (the test binary must not sit in a repo)", root)
	} else if code(err) != "repo_not_found" {
		t.Errorf("RepoRoot = %v", err)
	}
	t.Chdir(repo)
	if root, err := RepoRoot(); err != nil || root != repo {
		t.Errorf("RepoRoot from the repo dir = %q, %v", root, err)
	}
}

// task 3.2: patch options map to build-fw.sh arguments and reach the script.
func TestBuildArgsPatch(t *testing.T) {
	cases := []struct {
		target, backend string
		p               *Patch
		want            string
	}{
		{"hank/emisar-d3aa", "", nil, "hank/emisar-d3aa"},
		{"hank/emisar-d3aa", "host", nil, "hank/emisar-d3aa --backend host"},
		{"a/b", "avr", &Patch{File: "/p/a.patch"}, "a/b --backend avr --patch /p/a.patch"},
		{"hank/emisar-d3aa", "", &Patch{File: "/p/a.patch"}, "hank/emisar-d3aa --patch /p/a.patch"},
		{"hank/emisar-d3aa", "", &Patch{File: "/p/a.patch", Reverse: true}, "hank/emisar-d3aa --patch /p/a.patch --reverse"},
		{"fake", "", &Patch{File: "/p/a.patch"}, "--fake"},
	}
	for _, c := range cases {
		if got := strings.Join(BuildArgs(c.target, c.backend, c.p), " "); got != c.want {
			t.Errorf("BuildArgs(%s, %+v) = %q, want %q", c.target, c.p, got, c.want)
		}
	}
	repo := stubRepo(t, `echo "args $*" >&2; [ "$2" = --patch ] && exit 1; echo /bin/true`)
	t.Setenv("ASIL_REPO", repo)
	log := filepath.Join(t.TempDir(), "build.log")
	_, err := ResolvePatchedFirmware(context.Background(), "", "hank/emisar-d3aa", "", &Patch{File: "/p/a.patch", Reverse: true}, log)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != "build_failed" || ae.Detail["patch"] != "/p/a.patch" || ae.Detail["reverse"] != true {
		t.Fatalf("failed patched build = %v", err)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "args hank/emisar-d3aa --patch /p/a.patch --reverse") {
		t.Errorf("build log %q", b)
	}
}

// asil-cli "Backend selection": the defaults, a missing backend, --fw.
func TestResolveBackend(t *testing.T) {
	ctx := context.Background()
	t.Setenv("ASIL_REPO", stubRepo(t, `[ "$2" = --backends ] || exit 1
case "$1" in both) echo host avr ;; emulated) echo yasimavr simavr ;; compiled) echo host ;; esac`))
	bin := filepath.Join(t.TempDir(), "fw")
	record := func(l string) {
		if err := os.WriteFile(filepath.Join(filepath.Dir(bin), "build-record.txt"), []byte("target x\n"+l), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ target, want, backend, code string }{
		{"both", "", "host", ""}, {"both", "avr", "avr", ""}, {"both", "host", "host", ""},
		{"emulated", "", "yasimavr", ""}, {"emulated", "avr", "yasimavr", ""}, {"emulated", "host", "", "backend_unavailable"},
		{"emulated", "simavr", "simavr", ""}, {"emulated", "yasimavr", "yasimavr", ""},
		{"both", "yasimavr", "avr", ""}, {"both", "simavr", "", "backend_unavailable"},
		{"compiled", "", "host", ""}, {"compiled", "avr", "", "backend_unavailable"},
		{"fake", "", "host", ""}, {"fake", "avr", "", "backend_unavailable"},
		{"unknown", "", "", ""}, // the build says why
		{"both", "qemu", "", "invalid_argument"},
	} {
		got, err := ResolveBackend(ctx, "", c.target, c.want)
		if got != c.backend || (err != nil || c.code != "") && code(err) != c.code {
			t.Errorf("%s --backend %q = %q, %v; want %q, %s", c.target, c.want, got, err, c.backend, c.code)
		}
	}
	if _, err := ResolveBackend(ctx, bin, "both", "avr"); code(err) != "invalid_argument" {
		t.Errorf("--backend with --fw = %v", err)
	}
	if got, err := ResolveBackend(ctx, bin, "both", ""); got != "" || err != nil {
		t.Errorf("--fw without a record = %q, %v", got, err)
	}
	for l, want := range map[string]string{"backend host\n": "host", "mcu attiny1616\nbackend yasimavr\nyasimavr 1\n": "avr",
		"mcu attiny1634\nbackend yasimavr\nyasimavr 1\n": "yasimavr", "backend simavr\nsimavr 1\n": "simavr"} {
		record(l)
		if got, err := ResolveBackend(ctx, bin, "both", ""); got != want || err != nil {
			t.Errorf("--fw, record %q = %q, %v", l, got, err)
		}
	}
}
