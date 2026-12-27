// SPDX-License-Identifier: GPL-3.0-or-later

// Package fwtest builds the firmware binaries that tests run.
package fwtest

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
)

// RepoRoot is the directory of go.mod above the working directory.
func RepoRoot(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("fwtest: no go.mod above the working directory")
		}
		dir = parent
	}
}

var (
	mu    sync.Mutex
	built = map[string]string{}
)

// Firmware returns the firmware for target ("hank/emisar-d3aa", "fake" for
// the fork's arch/host/test/fake_fw.c, "test/NAME" and "yasimavr-test/NAME"
// for the AVR test program NAME.c in backend/attiny1634/test and
// backend/yasimavr/test ("yasimavr-test/avr32dd20/NAME" for that chip instead
// of the attiny1616), or a target with "@avr" for its AVR image or
// "@yasimavr" for that image in yasimavr), built
// from the commit in anduril.lock by bin/build-fw.sh, once per test binary. Test binaries of
// several packages may build at once, so the build holds a file lock.
func Firmware(t testing.TB, target string, ubsan bool) string {
	t.Helper()
	root := RepoRoot(t)
	key := target
	args := []string{target}
	if target == "fake" {
		args = []string{"--fake"}
	}
	if name, ok := strings.CutPrefix(target, "test/"); ok {
		args = []string{"--simavr-test", name}
	}
	if name, ok := strings.CutPrefix(target, "yasimavr-test/"); ok {
		args = []string{"--yasimavr-test", name}
	}
	if name, ok := strings.CutSuffix(target, "@yasimavr"); ok {
		args = []string{name, "--backend", "yasimavr"}
	}
	if name, ok := strings.CutSuffix(target, "@avr"); ok {
		args = []string{name, "--backend", "avr"}
	}
	if ubsan {
		key += "-ubsan"
		args = append(args, "--ubsan")
	}
	mu.Lock()
	defer mu.Unlock()
	if p, ok := built[key]; ok {
		return p
	}
	if err := os.MkdirAll(filepath.Join(root, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(root, "build", "build-fw.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd := exec.Command(filepath.Join(root, "bin", "build-fw.sh"), args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bin/build-fw.sh %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	p := lines[len(lines)-1]
	built[key] = p
	return p
}

// FakeFW returns the fake test firmware; $ASIL_FAKE_FW names a prebuilt
// binary instead.
func FakeFW(t testing.TB) string {
	t.Helper()
	if p := os.Getenv("ASIL_FAKE_FW"); p != "" {
		return p
	}
	return Firmware(t, "fake", false)
}
