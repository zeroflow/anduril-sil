// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// forkFile reads a file of the fork at the commit pinned in anduril.lock.
func forkFile(t *testing.T, path string) string {
	t.Helper()
	root := fwtest.RepoRoot(t)
	lock, err := os.ReadFile(filepath.Join(root, "anduril.lock"))
	if err != nil {
		t.Fatal(err)
	}
	commit := regexp.MustCompile(`(?m)^commit\s*=\s*(\S+)`).FindSubmatch(lock)
	repo := regexp.MustCompile(`(?m)^repo\s*=\s*(\S+)`).FindSubmatch(lock)
	if commit == nil || repo == nil {
		t.Fatal("anduril.lock lacks repo or commit")
	}
	dir := os.Getenv("ANDURIL_DIR")
	if dir == "" {
		dir = string(repo[1])
		if rest, ok := strings.CutPrefix(dir, "~/"); ok {
			home, _ := os.UserHomeDir()
			dir = filepath.Join(home, rest)
		}
	}
	out, err := exec.Command("git", "-C", dir, "show", string(commit[1])+":"+path).Output()
	if err != nil {
		t.Fatalf("git show %s: %v", path, err)
	}
	return string(out)
}

// levels parses a #define NAME \ list of the ramp table.
func levels(t *testing.T, src, name string) []string {
	t.Helper()
	m := regexp.MustCompile(`(?s)#define ` + name + ` (?:\\\n)?(.*?)\n\s*(?://|#)`).FindStringSubmatch(src)
	if m == nil {
		t.Fatalf("no %s in anduril.h", name)
	}
	var out []string
	for _, f := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ',' || r == '\\' || r == ' ' || r == '\n' }) {
		out = append(out, f)
	}
	return out
}

func d3aaLight(t *testing.T) *Light {
	t.Helper()
	l, found, err := Library{Root: fwtest.RepoRoot(t)}.Light("hank/emisar-d3aa")
	if err != nil || !found {
		t.Fatalf("D3AA light model: %v, %v", found, err)
	}
	return &l
}

// d3aaRegs are the D3AA's output registers at ramp level index i (0-based),
// as set_level_main() in hwdef.c sets them.
func d3aaRegs(dac int, vref string, hdr bool) map[string]float64 {
	code := map[string]float64{"V10": 0x00, "V25": 0x03}[vref]
	portd := 0.0
	if hdr {
		portd = 1 << 5
	}
	return map[string]float64{"reg.dac0_data": float64(dac << 6), "reg.vref_dac0ref": code,
		"reg.porta_out": 1 << 6, "reg.portd_out": portd}
}

// plant-model "D3AA ramp matches the firmware's design".
func TestD3AARamp(t *testing.T) {
	src := forkFile(t, "hw/hank/emisar-d3aa/anduril.h")
	pwm1, pwm2 := levels(t, src, "PWM1_LEVELS"), levels(t, src, "PWM2_LEVELS")
	if len(pwm1) != 150 || len(pwm2) != 150 {
		t.Fatalf("ramp tables have %d and %d entries, want 150", len(pwm1), len(pwm2))
	}
	l := d3aaLight(t)
	prev := 0.0
	var first, last float64
	for i := range 150 {
		dac, err := strconv.Atoi(pwm1[i])
		if err != nil {
			t.Fatal(err)
		}
		hdr := i >= 41-1 // HDR_ENABLE_LEVEL_MIN-1, compared with the 0-based level
		ma := Commanded(l, d3aaRegs(dac, pwm2[i], hdr)) * 1000
		if ma <= prev {
			t.Errorf("level %d: %.4f mA, not above level %d's %.4f mA", i+1, ma, i, prev)
		}
		prev = ma
		if i == 0 {
			first = ma
		}
		last = ma
	}
	if last < 2001*0.95 || last > 2001*1.05 {
		t.Errorf("level 150: %.1f mA, want 2001 mA ± 5 %%", last)
	}
	if first < 0.02*0.5 || first > 0.02*1.5 {
		t.Errorf("level 1: %.4f mA, want 0.02 mA ± 50 %%", first)
	}
}

// plant-model "Boost off".
func TestBoostOff(t *testing.T) {
	l := d3aaLight(t)
	r := d3aaRegs(1023, "V25", true)
	r["reg.porta_out"] = 0
	if ma := Commanded(l, r); ma != 0 {
		t.Errorf("boost off: %g A", ma)
	}
	r = d3aaRegs(1023, "V25", true)
	r["reg.portd_out"] += 1 << 4 // IN- NFET pulled up
	if ma := Commanded(l, r); ma != 0 {
		t.Errorf("IN- NFET on: %g A", ma)
	}
	if ma := Commanded(l, map[string]float64{}); ma != 0 {
		t.Errorf("reset registers: %g A", ma)
	}
}

// Design D6 step 3: below UVLO the boost hiccups and the cell sits at the
// hiccup average, below the threshold; it does not start on a cell whose
// unloaded voltage is at or below the threshold.
// (A full alkaline cell at turbo is input-limited at 0.875 V, not in UVLO.)
func TestHiccupBelowThreshold(t *testing.T) {
	cfg := d3aa(t, "alkaline-aa", 0.5)
	b := cfg.Light.Boost
	op := solve(cfg, 0.5, 0, 1.148)
	if !op.uvlo || op.vbat >= b.VinMinV || op.vbat < b.VinHiccupV-1e-9 {
		t.Errorf("turbo on alkaline: uvlo %v vbat %g; want uvlo, vbat in [%g, %g)", op.uvlo, op.vbat, b.VinHiccupV, b.VinMinV)
	}
	if op.iBat > b.IInMaxA+1e-9 || op.iLed <= 0 || op.iLed >= op.iCmd {
		t.Errorf("turbo on alkaline: iBat %g iLed %g; want iBat <= limit and 0 < iLed < iCmd", op.iBat, op.iLed)
	}
	vrc := cfg.Battery.OCV(0) - 0.65 // relaxing cell, unloaded below UVLO
	if op := solve(cfg, 0, vrc, 0.032); !op.uvlo || op.iBat != 0 || op.vbat != 0.65 {
		t.Errorf("cell at 0.65 V unloaded: %+v; want off at 0.65 V", op)
	}
}

// task 4.2: the commanded current is a pure function of a register snapshot.
func TestCommandedSnapshot(t *testing.T) {
	d, _, err := Library{Root: fwtest.RepoRoot(t)}.Light("hank/emisar-d3aa")
	if err != nil {
		t.Fatal(err)
	}
	on := map[string]float64{"reg.dac0_data": 1023 << 6, "reg.vref_dac0ref": 3, "reg.porta_out": 1 << 6, "reg.portd_out": 1 << 5}
	if i := Commanded(&d, on); math.Abs(i-2.001) > 0.01 {
		t.Errorf("turbo snapshot: %.4f A, want 2.001 A", i)
	}
	off := map[string]float64{"reg.dac0_data": 1023 << 6, "reg.vref_dac0ref": 3, "reg.porta_out": 0, "reg.portd_out": 1 << 5}
	if i := Commanded(&d, off); i != 0 {
		t.Errorf("boost off: %g A, want 0", i)
	}
	if i := Commanded(&Light{}, on); i != 0 {
		t.Errorf("a light without a driver: %g A, want 0", i)
	}
}
