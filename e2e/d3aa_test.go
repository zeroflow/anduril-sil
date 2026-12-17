// Package e2e runs the D3AA host firmware, built from anduril.lock, over the
// sim-bus. The firmware is built by bin/build-fw.sh on first use.
package e2e

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/bus"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

const target = "hank/emisar-d3aa"

// lockCommit is the commit line of anduril.lock.
func lockCommit(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fwtest.RepoRoot(t), "anduril.lock"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^commit\s*=\s*(\S+)`).FindSubmatch(b)
	if m == nil {
		t.Fatal("anduril.lock has no commit line")
	}
	return string(m[1])
}

func TestD3AAHandshake(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	s := bus.NewSession(bus.Options{})
	if err := s.Start(ctx, exec.Command(fwtest.Firmware(t, target, false))); err != nil {
		t.Fatal(err)
	}
	h := s.Hello()
	if h.Name != target || h.Commit != lockCommit(t) {
		t.Errorf("hello names %s @ %s, want %s @ %s", h.Name, h.Commit, target, lockCommit(t))
	}
	if _, err := s.RunUntil(0); err != nil {
		t.Fatal(err)
	}
	if end, err := s.Stop(); err != nil || end.Status != 0 {
		t.Fatalf("Stop = %+v, %v", end, err)
	}
}
