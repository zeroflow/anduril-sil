// SPDX-License-Identifier: GPL-3.0-or-later

package instance

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/clock"
)

// TestMain doubles as a stand-in supervisor: with ASIL_TEST_BLOCK set, the
// test binary blocks forever, so a test can start "<test binary> serve NAME".
func TestMain(m *testing.M) {
	if os.Getenv("ASIL_TEST_BLOCK") != "" {
		for { // select {} would end as a deadlock at once
			_ = syscall.Pause()
		}
	}
	os.Exit(m.Run())
}

// code returns the apperr code of err ("" for nil, "?" for a foreign error).
func code(err error) string {
	if err == nil {
		return ""
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return "?"
}

// isolate points XDG_STATE_HOME and XDG_RUNTIME_DIR at fresh temp dirs.
func isolate(t *testing.T) (state, runtime string) {
	t.Helper()
	root := t.TempDir()
	state, runtime = filepath.Join(root, "s"), filepath.Join(root, "r")
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	return state, runtime
}

func TestValidateName(t *testing.T) {
	for _, ok := range []string{"a", "dev", "e2e-tracer", "a1", "a-b-c", strings.Repeat("a", 32)} {
		if err := ValidateName(ok); err != nil {
			t.Errorf("ValidateName(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{"", "A", "Bad_Name", "a_b", "-a", "a-", "a/b", "..", "a b", "ä", strings.Repeat("a", 33)} {
		err := ValidateName(bad)
		if code(err) != "invalid_name" {
			t.Errorf("ValidateName(%q) = %v, want invalid_name", bad, err)
		}
		if ae := apperr.AsError(err); ae != nil && ae.Exit != apperr.ExitFailed {
			t.Errorf("ValidateName(%q) exit class %d, want 1", bad, ae.Exit)
		}
	}
	for name, want := range map[string]string{"": "empty", strings.Repeat("a", 33): "33 characters", "Ab": "upper case", "a-": "start and end"} {
		if err := ValidateName(name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ValidateName(%q) = %v, want message containing %q", name, err, want)
		}
	}
}

func TestPathsForFallbacks(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/s")
	fallback := fmt.Sprintf("/tmp/asil-%d", os.Getuid())
	for _, rt := range []string{"", "relative/dir"} {
		t.Setenv("XDG_RUNTIME_DIR", rt)
		p, err := PathsFor("a")
		if err != nil {
			t.Fatal(err)
		}
		if p.RunDir != filepath.Join(fallback, "a") {
			t.Errorf("XDG_RUNTIME_DIR=%q: run dir %q, want %q", rt, p.RunDir, filepath.Join(fallback, "a"))
		}
		if p.StateDir != "/s/asil/a" {
			t.Errorf("state dir %q, want /s/asil/a", p.StateDir)
		}
	}
	t.Setenv("XDG_STATE_HOME", "relative")
	t.Setenv("HOME", "/h")
	p, err := PathsFor("a")
	if err != nil {
		t.Fatal(err)
	}
	if p.StateDir != "/h/.local/state/asil/a" {
		t.Errorf("state dir fallback %q", p.StateDir)
	}
	t.Setenv("XDG_RUNTIME_DIR", "/r")
	if p, _ := PathsFor("a"); p.RunDir != "/r/asil/a" || p.EEPROM() != "/h/.local/state/asil/a/eeprom.bin" {
		t.Errorf("paths %+v", p)
	}
}

// A bad name fails before anything is created on disk.
func TestBadNameCreatesNothing(t *testing.T) {
	state, runtime := isolate(t)
	if _, err := PathsFor("Bad_Name"); code(err) != "invalid_name" {
		t.Fatalf("PathsFor = %v", err)
	}
	for _, d := range []string{state, runtime} {
		if _, err := os.Stat(d); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s exists after a bad name", d)
		}
	}
}

func TestCheckSocketPath(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "/"+strings.Repeat("r", 90))
	p, err := PathsFor(strings.Repeat("a", 20))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.CheckSocketPath(); code(err) != "socket_path_too_long" {
		t.Fatalf("CheckSocketPath = %v, want socket_path_too_long", err)
	}
	t.Setenv("XDG_RUNTIME_DIR", "/r")
	p, _ = PathsFor("a")
	if err := p.CheckSocketPath(); err != nil {
		t.Fatal(err)
	}
}

// A runtime or state base with mode 0755 is refused.
func TestUnsafeBase(t *testing.T) {
	state, runtime := isolate(t)
	p, _ := PathsFor("a")
	if err := os.MkdirAll(filepath.Join(runtime, "asil"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(filepath.Join(runtime, "asil"), 0o755)
	if err := ResetRunDir(p); code(err) != "unsafe_runtime_dir" {
		t.Errorf("ResetRunDir = %v, want unsafe_runtime_dir", err)
	}
	if apperr.ExitCode(ResetRunDir(p)) != 2 {
		t.Error("unsafe_runtime_dir must be exit 2")
	}
	if _, err := Live(); code(err) != "unsafe_runtime_dir" {
		t.Errorf("Live = %v, want unsafe_runtime_dir", err)
	}
	if err := os.MkdirAll(filepath.Join(state, "asil"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(filepath.Join(state, "asil"), 0o755)
	if _, err := LockInstance(p); code(err) != "unsafe_runtime_dir" {
		t.Errorf("LockInstance = %v, want unsafe_runtime_dir", err)
	}
	// a symlink is refused too
	_ = os.RemoveAll(filepath.Join(runtime, "asil"))
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(runtime, "asil")); err != nil {
		t.Fatal(err)
	}
	if err := ResetRunDir(p); code(err) != "unsafe_runtime_dir" {
		t.Errorf("ResetRunDir on a symlink = %v, want unsafe_runtime_dir", err)
	}
}

func TestResetRunDir(t *testing.T) {
	_, runtime := isolate(t)
	p, _ := PathsFor("a")
	if err := ResetRunDir(p); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.RunDir, "old"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ResetRunDir(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.RunDir, "old")); !errors.Is(err, os.ErrNotExist) {
		t.Error("ResetRunDir kept an old file")
	}
	for _, d := range []string{filepath.Join(runtime, "asil"), p.RunDir} {
		if fi, err := os.Stat(d); err != nil || fi.Mode().Perm() != 0o700 {
			t.Errorf("%s: %v %v, want mode 0700", d, fi.Mode(), err)
		}
	}
}

func TestLockContention(t *testing.T) {
	isolate(t)
	p, _ := PathsFor("a")
	release, err := LockInstance(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LockInstance(p); code(err) != "instance_busy" || apperr.ExitCode(err) != 1 {
		t.Fatalf("second LockInstance = %v, want instance_busy (exit 1)", err)
	}
	q, _ := PathsFor("b")
	rb, err := LockInstance(q)
	if err != nil {
		t.Fatalf("another instance's lock: %v", err)
	}
	rb()
	release()
	r2, err := LockInstance(p)
	if err != nil {
		t.Fatalf("LockInstance after release: %v", err)
	}
	r2()
}

func TestIdentity(t *testing.T) {
	isolate(t)
	p, _ := PathsFor("a")
	if _, exists, err := ReadIdentity(p); exists || err != nil {
		t.Fatalf("ReadIdentity on first use = %v, %v", exists, err)
	}
	if err := EnsureStateDir(p); err != nil {
		t.Fatal(err)
	}
	id, err := WriteIdentity(p, "hank/emisar-d3aa")
	if err != nil {
		t.Fatal(err)
	}
	got, exists, err := ReadIdentity(p)
	if err != nil || !exists || got != id || got.Target != "hank/emisar-d3aa" || got.Created == "" {
		t.Fatalf("ReadIdentity = %+v %v %v, want %+v", got, exists, err, id)
	}
	if fi, _ := os.Stat(p.IdentityJSON()); fi.Mode().Perm() != 0o600 {
		t.Errorf("identity.json mode %v", fi.Mode())
	}
	_ = os.WriteFile(p.IdentityJSON(), []byte("{"), 0o600)
	if _, _, err := ReadIdentity(p); code(err) != "identity_corrupt" {
		t.Fatalf("corrupt identity: %v", err)
	}
}

func TestSpecRoundTrip(t *testing.T) {
	isolate(t)
	p, _ := PathsFor("a")
	if err := ResetRunDir(p); err != nil {
		t.Fatal(err)
	}
	s := Spec{Schema: 1, Instance: "a", Firmware: "/fw", Target: "fake", Speed: 1, VBat: 3.7, Temp: 25, WallLimitS: 10, EEPROM: "/e"}
	if err := WriteSpec(p, s); err != nil {
		t.Fatal(err)
	}
	got, err := ReadSpec(p)
	if err != nil || got.Firmware != s.Firmware || got.Speed != 1 || got.EEPROM != "/e" {
		t.Fatalf("ReadSpec = %+v, %v", got, err)
	}
	_ = os.WriteFile(p.SpecJSON(), []byte(`{"schema":1}`), 0o600)
	if _, err := ReadSpec(p); code(err) != "spec_invalid" {
		t.Fatalf("ReadSpec of an empty spec = %v", err)
	}
}

// startServe starts the test binary as "serve NAME" (it blocks until killed).
func startServe(t *testing.T, name string) *exec.Cmd {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "serve", name)
	cmd.Env = append(os.Environ(), "ASIL_TEST_BLOCK=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	// Start returns when the exec has succeeded, and for a moment after that
	// the process has no arguments, or not all, in /proc yet.
	file := fmt.Sprintf("/proc/%d/cmdline", cmd.Process.Pid)
	for range 1000 {
		if raw, err := os.ReadFile(file); err != nil || strings.HasSuffix(string(raw), "\x00serve\x00"+name+"\x00") {
			return cmd
		}
		_ = clock.NewReal().Sleep(t.Context(), 5*time.Millisecond)
	}
	t.Fatalf("%s never shows the arguments", file)
	return cmd
}

func TestRunFileAndLiveness(t *testing.T) {
	isolate(t)
	p, _ := PathsFor("a")
	if _, err := ReadRunFile(p); code(err) != "not_running" {
		t.Fatalf("ReadRunFile without run.json = %v, want not_running", err)
	}
	if err := ResetRunDir(p); err != nil {
		t.Fatal(err)
	}

	// a stale run.json with a dead PID
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	rf := RunFile{Schema: 1, Instance: "a", PID: dead.Process.Pid, RunDir: p.RunDir, APISock: p.APISock(), Target: "fake", Mode: "manual"}
	if err := WriteRunFile(p, rf); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRunFile(p); code(err) != "not_running" {
		t.Errorf("ReadRunFile with a dead PID = %v, want not_running", err)
	}
	if got, err := LoadRunFile(p); err != nil || got.PID != rf.PID {
		t.Errorf("LoadRunFile = %+v, %v", got, err)
	}
	if live, err := Live(); err != nil || len(live) != 0 {
		t.Errorf("Live with a stale run.json = %v, %v", live, err)
	}

	// a live process that is not "serve a" does not count
	other := startServe(t, "b")
	rf.PID = other.Process.Pid
	_ = WriteRunFile(p, rf)
	if _, err := ReadRunFile(p); code(err) != "not_running" {
		t.Errorf("ReadRunFile naming serve b = %v, want not_running", err)
	}

	// the right one does
	srv := startServe(t, "a")
	rf.PID = srv.Process.Pid
	_ = WriteRunFile(p, rf)
	if got, err := ReadRunFile(p); err != nil || got.PID != rf.PID {
		t.Errorf("ReadRunFile of a live supervisor = %+v, %v", got, err)
	}
	if live, err := Live(); err != nil || len(live) != 1 || live[0] != "a" {
		t.Errorf("Live = %v, %v, want [a]", live, err)
	}

	_ = os.WriteFile(p.RunJSON(), []byte("garbage"), 0o600)
	if _, err := LoadRunFile(p); code(err) != "run_file_invalid" {
		t.Errorf("LoadRunFile of garbage = %v", err)
	}
}

func TestLiveWithoutBase(t *testing.T) {
	isolate(t)
	if live, err := Live(); err != nil || live == nil || len(live) != 0 {
		t.Fatalf("Live without a runtime base = %#v, %v", live, err)
	}
}
