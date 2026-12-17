// Package fwtest builds the firmware binaries that tests run.
package fwtest

import (
	"os"
	"os/exec"
	"path/filepath"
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

// AndurilDir is the fork checkout: $ANDURIL_DIR, default ~/anduril-fork.
func AndurilDir() string {
	if d := os.Getenv("ANDURIL_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "anduril-fork")
}

var (
	fakeOnce sync.Once
	fakePath string
	fakeErr  string
)

// FakeFW returns the test firmware (fork arch/host/test/fake_fw.c), built
// once per test binary with the fork's bin/build-host.sh --fake into
// build/fake. $ASIL_FAKE_FW names a prebuilt binary instead. Test binaries
// of several packages may build at once, so the build holds a file lock.
func FakeFW(t testing.TB) string {
	t.Helper()
	if p := os.Getenv("ASIL_FAKE_FW"); p != "" {
		return p
	}
	root := RepoRoot(t)
	fakeOnce.Do(func() {
		out := filepath.Join(root, "build", "fake")
		if err := os.MkdirAll(out, 0o755); err != nil {
			fakeErr = err.Error()
			return
		}
		lock, err := os.OpenFile(filepath.Join(root, "build", "fake.lock"), os.O_CREATE|os.O_RDWR, 0o644)
		if err != nil {
			fakeErr = err.Error()
			return
		}
		defer lock.Close()
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
			fakeErr = err.Error()
			return
		}
		cmd := exec.Command(filepath.Join(AndurilDir(), "bin", "build-host.sh"), "--fake", "--out", out)
		cmd.Dir = AndurilDir()
		if b, err := cmd.CombinedOutput(); err != nil {
			fakeErr = "build-host.sh --fake: " + err.Error() + "\n" + string(b)
			return
		}
		fakePath = filepath.Join(out, "anduril-host")
	})
	if fakeErr != "" {
		t.Fatal(fakeErr)
	}
	return fakePath
}
