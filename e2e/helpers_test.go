// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/bus"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

type run struct {
	raw   []byte
	lines []scenario.Line
	end   bus.End
}

// play runs a scenario file from testdata against the D3AA build and keeps
// the trace in build/e2e/<name>.ndjson for inspection.
func play(t *testing.T, file, name string, ubsan bool, opt scenario.Options) run {
	t.Helper()
	sc, err := scenario.Load(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var buf bytes.Buffer
	end, err := scenario.Run(ctx, fwtest.Firmware(t, target, ubsan), sc, &buf, opt)
	if err != nil {
		t.Fatalf("%s: %v (stderr %q)", name, err, end.Stderr)
	}
	dir := filepath.Join(fwtest.RepoRoot(t), "build", "e2e")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, name+".ndjson"), buf.Bytes(), 0o644)
	lines, err := scenario.ReadTrace(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return run{buf.Bytes(), lines, end}
}

const ms = 1000 // trace times are µs

// state returns every output's value at sim time t (after all changes at t).
func (r run) state(t int64) map[string]float64 {
	s := map[string]float64{}
	for _, l := range r.lines {
		if l.T > t {
			break
		}
		if l.K == "out" {
			s[l.Ch] = l.V
		}
	}
	return s
}

// first returns the time of the first out change on ch in [from, to] for
// which ok holds, or -1.
func (r run) first(ch string, from, to int64, ok func(v float64) bool) int64 {
	for _, l := range r.lines {
		if l.K == "out" && l.Ch == ch && l.T >= from && l.T <= to && ok(l.V) {
			return l.T
		}
	}
	return -1
}

func bit(v float64, n uint) bool { return uint32(v)&(1<<n) != 0 }

func near(t *testing.T, what string, got, want, tol int64) {
	t.Helper()
	if got < 0 || got < want-tol || got > want+tol {
		t.Errorf("%s at %.3f ms, want %.3f ms ± %.0f ms", what, float64(got)/ms, float64(want)/ms, float64(tol)/ms)
	}
}

// runSc runs an in-memory scenario against the D3AA build.
func runSc(t *testing.T, sc *scenario.Scenario) []byte {
	t.Helper()
	if err := sc.Validate(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var buf bytes.Buffer
	if _, err := scenario.Run(ctx, fwtest.Firmware(t, target, false), sc, &buf, scenario.Options{}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
