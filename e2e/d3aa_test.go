// SPDX-License-Identifier: GPL-3.0-or-later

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
	"slices"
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

// The spike's D7 scenario (spike/host-build, removed after ef6a91a): boot blink
// about 50 ms, standby about 4625 ms, level 50 about 8358 ms, standby again
// about 15219 ms. Since upstream 4154e46 (IN_NFET_DELAY_TIME 4 ms after the
// level goes to zero) both standby entries come one 16 ms tick later. Since
// the host build charges the ADC interrupt (fork 12e2d00, 9 % of the delays
// before the first temperature measurement), the blink comes 6.8 ms later,
// after 72 ms of delays; the ticks after boot start that much later too. Since
// it charges the code time in the boot load test (fork aae2bd5), the test
// lasts 16 ms longer and the standby after boot comes one tick later, as on
// the AVR image (4672.9 ms).
func TestD3AAClick(t *testing.T) {
	r := play(t, "d3aa-click.json", "d3aa-click", false, scenario.Options{})
	if r.end.Reason != "bye" || r.end.Status != 0 || r.end.T != 20000*ms {
		t.Fatalf("end = %+v", r.end)
	}

	// boot blink: boost on with the DAC nonzero
	blink := r.first("reg.porta_out", 0, 1000*ms, func(v float64) bool { return bit(v, pa6Boost) })
	near(t, "boot blink (PA6 high)", blink, 57*ms, 5*ms)
	if s := r.state(blink); s["reg.dac0_data"] == 0 {
		t.Errorf("DAC is 0 during the boot blink")
	}
	// power-down standby after boot
	near(t, "standby after boot", r.first("sleep", 0, 8000*ms, func(v float64) bool { return v == 3 }), 4672*ms, 5*ms)

	// click 1 -> level 50, HDR and boost on
	near(t, "level 50", r.first("reg.dac0_data", 8000*ms, 10000*ms, func(v float64) bool { return v == level50 }),
		8365*ms, 5*ms)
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
		15234*ms, 5*ms)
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

// D3AA draws the post-off voltage display as PWM (USE_SMOOTH_POVD) on the
// TCA0 split compares: R = HCMP0 (PA3), G = LCMP2 (PA2), B = LCMP0 (PA0),
// written R, G, B per frame (hwdef.c set_auxrgb_pwm). At 3.7 V the colour
// lies between green (3.5 V) and cyan (3.7 V) in ui/anduril/aux-leds.h, so
// voltage_to_rgb_t(p) gives R = 0, G = p and B = p*ratio/256 with one ratio
// from the measured voltage: ratio = ((v16 - v16/30 - 175*128) * 2) / 10,
// v16 in 1/6400 V. 3.68..3.75 V gives 73..160.
func TestD3AAAuxColour(t *testing.T) {
	r := play(t, "d3aa-click.json", "d3aa-aux", false, scenario.Options{})
	const (
		chR, chG, chB = "reg.tca0_split_hcmp0", "reg.tca0_split_lcmp2", "reg.tca0_split_lcmp0"
		from, to      = 10100 * ms, 20000 * ms // after click 2: off, then the display
	)
	var g, b float64
	frames := 0
	lo, hi := 73, 160 // feasible ratios, narrowed by every frame
	for i, l := range r.lines {
		if l.K != "out" || l.T < from || l.T > to {
			continue
		}
		switch l.Ch {
		case chR:
			t.Errorf("R PWM changed to %v at %.3f ms; red is off at 3.7 V", l.V, float64(l.T)/ms)
		case chG:
			g = l.V
		case chB:
			b = l.V
			// G is written before B in a frame: a B change after a G change at the same time
			for j := i + 1; j < len(r.lines) && r.lines[j].T == l.T; j++ {
				if r.lines[j].Ch == chG {
					t.Errorf("G written after B at %.3f ms", float64(l.T)/ms)
				}
			}
		default:
			continue
		}
		// a frame ends at the last change of its time
		if i+1 < len(r.lines) && r.lines[i+1].T == l.T {
			continue
		}
		frames++
		// B = floor(G*ratio/256)  <=>  256*B <= G*ratio < 256*(B+1)
		for lo <= hi && int(g)*lo < 256*int(b) {
			lo++
		}
		for hi >= lo && int(g)*hi >= 256*(int(b)+1) {
			hi--
		}
		if lo > hi {
			t.Fatalf("frame at %.3f ms: G %v, B %v fits no green-cyan ratio for 3.68..3.75 V", float64(l.T)/ms, g, b)
		}
	}
	if frames < 10 {
		t.Fatalf("only %d PWM frames in the post-off display", frames)
	}
	if g != 0 || b != 0 {
		t.Errorf("display ends with G %v, B %v; want dark", g, b)
	}
	t.Logf("%d frames, green-cyan ratio %d..%d (3.729 V gives about 134)", frames, lo, hi)
}

// holdDAC is the DAC sequence while the button is held in d3aa-ramp-hold.json.
func holdDAC(r run) []float64 {
	var d []float64
	for _, l := range r.lines {
		if l.K == "out" && l.Ch == "reg.dac0_data" && l.T >= 9000*ms && l.T <= 10500*ms {
			d = append(d, l.V)
		}
	}
	return d
}

func distinct(v []float64) int {
	m := map[float64]bool{}
	for _, x := range v {
		m[x] = true
	}
	return len(m)
}

// Run 1 turns the light on, toggles the ramp style with 3C (smooth ->
// stepped, saved to EEPROM) and turns it off. Run 2 starts with the same
// EEPROM file and holds the button to ramp: the stepped ramp passes far fewer
// DAC levels than a fresh EEPROM. A control run 1 without the 3C leaves the
// ramp as fresh.
func TestD3AAEEPROMPersists(t *testing.T) {
	dir := t.TempDir()
	ee, ctl := filepath.Join(dir, "toggled.eeprom"), filepath.Join(dir, "control.eeprom")

	play(t, "d3aa-ramp-toggle.json", "d3aa-ramp-toggle", false, scenario.Options{EEPROM: ee})
	b, err := os.ReadFile(ee)
	if err != nil || len(b) == 0 {
		t.Fatalf("EEPROM file after run 1: %d bytes, %v", len(b), err)
	}
	if bytes.Count(b, []byte{0xFF}) == len(b) {
		t.Fatal("run 1 left the EEPROM erased: the setting was not saved")
	}
	play(t, "d3aa-on-off.json", "d3aa-on-off", false, scenario.Options{EEPROM: ctl})

	fresh := holdDAC(play(t, "d3aa-ramp-hold.json", "d3aa-ramp-hold-fresh", false, scenario.Options{}))
	toggled := holdDAC(play(t, "d3aa-ramp-hold.json", "d3aa-ramp-hold-toggled", false, scenario.Options{EEPROM: ee}))
	control := holdDAC(play(t, "d3aa-ramp-hold.json", "d3aa-ramp-hold-control", false, scenario.Options{EEPROM: ctl}))

	if distinct(toggled) >= distinct(fresh) {
		t.Errorf("hold after the toggle passes %d DAC levels, fresh %d: want fewer (stepped ramp)",
			distinct(toggled), distinct(fresh))
	}
	if !slices.Equal(control, fresh) {
		t.Errorf("control run (no 3C) changed the ramp: %d levels, fresh %d", distinct(control), distinct(fresh))
	}
	t.Logf("DAC levels during the hold: fresh %d, after 3C %d, control %d",
		distinct(fresh), distinct(toggled), distinct(control))
}

// Documents current Anduril behaviour, not a requirement (README: "Known
// firmware behaviour"; git show ef6a91a:spike/host-build/FINDINGS.md section 4.3,
// finding 1 of the spike):
// a click within about 4 s of power-up reaches level 50 and then steps down,
// because the temperature low-pass starts from 0 and reads about 213 C until
// it settles. If Anduril fixes this, this test fails and should be inverted.
func TestD3AAEarlyClickStepsDown(t *testing.T) {
	r := play(t, "d3aa-early-click.json", "d3aa-early-click", false, scenario.Options{})
	at50 := r.first("reg.dac0_data", 3000*ms, 6000*ms, func(v float64) bool { return v == level50 })
	if at50 < 0 {
		t.Fatal("the early click never reaches level 50")
	}
	down := r.first("reg.dac0_data", at50, 6000*ms, func(v float64) bool { return v > 0 && v < level50 })
	if down < 0 {
		t.Fatal("level 50 holds after an early click: the boot thermal step-down is gone (FINDINGS finding 1)")
	}
	s := r.state(6000 * ms)
	if s["reg.dac0_data"] >= level50 || !bit(s["reg.porta_out"], pa6Boost) {
		t.Errorf("at 6 s: dac %#x, porta_out %#x; want on, below level 50",
			uint32(s["reg.dac0_data"]), uint32(s["reg.porta_out"]))
	}
	t.Logf("level 50 at %.3f ms, first step down at %.3f ms, dac %#x at 6 s",
		float64(at50)/ms, float64(down)/ms, uint32(s["reg.dac0_data"]))
}
