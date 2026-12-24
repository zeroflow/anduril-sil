// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

const x4Target = "fireflies/lume-x1/attiny1616"

// x4Regs are the 0461's output registers at the 1-based ramp level, as
// set_level_udr() and set_power_path() in hwdef.c set them: the lower paths
// stay on.
func x4Regs(level, dac int, vref string) map[string]float64 {
	porta, portb := 1<<7, 1<<3
	if level >= 10 {
		portb |= 1 << 5
	}
	if level >= 51 {
		portb |= 1 << 4
	}
	return map[string]float64{"reg.dac0_data": float64(dac), "reg.vref_dac0refsel": map[string]float64{"V05": 0, "V25": 2}[vref],
		"reg.porta_out": float64(porta), "reg.portb_out": float64(portb)}
}

// plant-model "Driver current through three UDR paths".
func TestX4Ramp(t *testing.T) {
	src := forkFile(t, "hw/fireflies/lume-x1/attiny1616/anduril.h")
	pwm1, pwm2 := levels(t, src, "PWM1_LEVELS"), levels(t, src, "PWM2_LEVELS")
	if len(pwm1) != 150 || len(pwm2) != 150 {
		t.Fatalf("ramp tables have %d and %d entries, want 150", len(pwm1), len(pwm2))
	}
	l, found, err := Library{Root: fwtest.RepoRoot(t)}.Light(x4Target)
	if err != nil || !found {
		t.Fatalf("light model: %v, %v", found, err)
	}
	prev := 0.0
	for i := range 150 {
		dac, err := strconv.Atoi(pwm1[i])
		if err != nil {
			t.Fatal(err)
		}
		a := Commanded(&l, x4Regs(i+1, dac, pwm2[i]))
		if a <= prev {
			t.Errorf("level %d: %g A, not above level %d's %g A", i+1, a, i, prev)
		}
		prev = a
	}
	if math.Abs(prev-5.5) > 5.5*0.05 {
		t.Errorf("level 150: %.3f A, want 5.5 A ± 5 %%", prev)
	}
	off := x4Regs(150, 255, "V25")
	off["reg.portb_out"] = 1<<4 | 1<<5
	if a := Commanded(&l, off); a != 0 {
		t.Errorf("boost off: %g A", a)
	}
	noPath := x4Regs(150, 255, "V25")
	noPath["reg.porta_out"], noPath["reg.portb_out"] = 0, 1<<3
	if a := Commanded(&l, noPath); a != 0 {
		t.Errorf("no path on: %g A", a)
	}
}

// plant-library "Two strings": each LED carries half the driver current.
func TestParallelStrings(t *testing.T) {
	cfg, _, err := Library{Root: fwtest.RepoRoot(t)}.Resolve(x4Target, Choice{SOC: 1, Ambient: 25})
	if err != nil {
		t.Fatal(err)
	}
	if r := cfg.Light.LED; r.Series != 2 || r.strings() != 2 {
		t.Fatalf("X4 Stellar LEDs: %d in series, %d strings; want 2 and 2", r.Series, r.strings())
	}
	op := solve(cfg, 1, 0, 2)
	if op.limited || op.iLed != 2 {
		t.Fatalf("2 A: %+v", op)
	}
	if want := 2 * cfg.LED.vf(1) * 2; math.Abs(op.pLed-want) > 1e-9 {
		t.Errorf("LED power %g W, want two forward voltages at 1 A times 2 A = %g W", op.pLed, want)
	}
	if want := 4 * cfg.LED.flux(1); math.Abs(op.lumens-want) > 1e-9 {
		t.Errorf("%g lm, want four LEDs at 1 A = %g lm", op.lumens, want)
	}
	// the inverse agrees, and one string is the default
	if i := currentFor(&cfg.LED, cfg.Light.LED, op.pLed, 5); math.Abs(i-2) > 1e-6 {
		t.Errorf("currentFor(%g W) = %g A, want 2", op.pLed, i)
	}
	if n := (LEDRef{Series: 3}).strings(); n != 1 {
		t.Errorf("no parallel key: %d strings, want 1", n)
	}
}

// plant-library "Invalid count".
func TestParallelZero(t *testing.T) {
	const file = "plant/lights/test-light.toml"
	bad := strings.Replace(testLight, "series = 3\n", "series = 3\nparallel = 0\n", 1)
	_, _, err := testRepo(t, map[string]string{file: bad}).Light("test/light")
	d := apperr.AsError(err).Detail
	if code(err) != "invalid_model" || d["param"] != "led.parallel" || d["file"] != file {
		t.Errorf("err = %v (%v), want invalid_model on led.parallel of %s", err, d, file)
	}
}
