// Package e2e runs the D3AA host firmware, built from anduril.lock, over the
// sim-bus. The firmware is built by bin/build-fw.sh on first use.
package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/bus"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/scenario"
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

// D3AA pins (hw/hank/emisar-d3aa/hwdef.h): PA6 boost enable, PD5 HDR,
// main LED level in DAC0.DATA (10 bits, left-adjusted: level 50 = 0x0A00).
const (
	pa6Boost = 6
	pd5HDR   = 5
	level50  = 0x0A00
)

// The spike's D7 scenario (spike/host-build/out/d3aa-trace.txt): boot blink
// about 50 ms, standby about 4625 ms, level 50 about 8358 ms, standby again
// about 15219 ms.
func TestD3AAClick(t *testing.T) {
	r := play(t, "d3aa-click.json", "d3aa-click", false, scenario.Options{})
	if r.end.Reason != "bye" || r.end.Status != 0 || r.end.T != 20000*ms {
		t.Fatalf("end = %+v", r.end)
	}

	// boot blink: boost on with the DAC nonzero
	blink := r.first("reg.porta_out", 0, 1000*ms, func(v float64) bool { return bit(v, pa6Boost) })
	near(t, "boot blink (PA6 high)", blink, 50*ms, 5*ms)
	if s := r.state(blink); s["reg.dac0_data"] == 0 {
		t.Errorf("DAC is 0 during the boot blink")
	}
	// power-down standby after boot
	near(t, "standby after boot", r.first("sleep", 0, 8000*ms, func(v float64) bool { return v == 3 }), 4625*ms, 5*ms)

	// click 1 -> level 50, HDR and boost on
	near(t, "level 50", r.first("reg.dac0_data", 8000*ms, 10000*ms, func(v float64) bool { return v == level50 }),
		8358*ms, 5*ms)
	s := r.state(10000*ms - 1)
	if s["reg.dac0_data"] != level50 || !bit(s["reg.portd_out"], pd5HDR) || !bit(s["reg.porta_out"], pa6Boost) {
		t.Errorf("before click 2: dac %#x, portd_out %#x, porta_out %#x; want level 50, PD5 and PA6 high",
			uint32(s["reg.dac0_data"]), uint32(s["reg.portd_out"]), uint32(s["reg.porta_out"]))
	}

	// click 2 -> off, then standby again
	s = r.state(20000 * ms)
	if s["reg.dac0_data"] != 0 || bit(s["reg.portd_out"], pd5HDR) || bit(s["reg.porta_out"], pa6Boost) || s["sleep"] != 3 {
		t.Errorf("at the end: dac %#x, portd_out %#x, porta_out %#x, sleep %v; want 0, PD5 and PA6 low, sleep 3",
			uint32(s["reg.dac0_data"]), uint32(s["reg.portd_out"]), uint32(s["reg.porta_out"]), s["sleep"])
	}
	near(t, "standby after click 2", r.first("sleep", 10100*ms, 20000*ms, func(v float64) bool { return v == 3 }),
		15219*ms, 5*ms)
}

func TestD3AADeterministic(t *testing.T) {
	a := play(t, "d3aa-click.json", "d3aa-click-a", false, scenario.Options{})
	b := play(t, "d3aa-click.json", "d3aa-click-b", false, scenario.Options{})
	if !bytes.Equal(a.raw, b.raw) {
		t.Fatal("two runs of the same scenario give different traces (build/e2e/d3aa-click-{a,b}.ndjson)")
	}
}

func TestD3AAGrantSize(t *testing.T) {
	per := play(t, "d3aa-click.json", "d3aa-click-per-change", false, scenario.Options{})
	oneMs := play(t, "d3aa-click.json", "d3aa-click-1ms", false, scenario.Options{GrantUs: 1 * ms})
	if !bytes.Equal(per.raw, oneMs.raw) {
		t.Fatal("per-change and 1 ms grants give different traces (build/e2e/d3aa-click-{per-change,1ms}.ndjson)")
	}
}

func TestD3AANoADC(t *testing.T) {
	r := play(t, "d3aa-click.json", "d3aa-no-adc", false, scenario.Options{Args: []string{"--test-no-adc"}})
	if r.end.Reason != "no_progress" || r.end.Status != 4 {
		t.Fatalf("end = %s, status %d; want no_progress, 4", r.end.Reason, r.end.Status)
	}
	near(t, "no_progress end", r.end.T, 10000*ms, 100*ms)
	if last := r.lines[len(r.lines)-1]; last.K != "end" || last.Reason != "no_progress" {
		t.Errorf("last trace line %+v, want the end", last)
	}
}

func TestD3AAUBSan(t *testing.T) {
	plain := play(t, "d3aa-click.json", "d3aa-click-plain", false, scenario.Options{})
	ub := play(t, "d3aa-click.json", "d3aa-click-ubsan", true, scenario.Options{})
	if strings.Contains(ub.end.Stderr, "runtime error") || ub.end.Status != 0 {
		t.Fatalf("UBSan run: status %d, stderr %q", ub.end.Status, ub.end.Stderr)
	}
	if !bytes.Equal(plain.raw, ub.raw) {
		t.Fatal("the UBSan build gives a different trace (build/e2e/d3aa-click-{plain,ubsan}.ndjson)")
	}
}
