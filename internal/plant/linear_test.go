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

const d4kTarget = "hank/emisar-d4k-3ch"

func d4k(t *testing.T, soc float64) *Config {
	t.Helper()
	cfg, found, err := Library{Root: fwtest.RepoRoot(t)}.Resolve(d4kTarget, Choice{SOC: soc, Ambient: 25})
	if err != nil || !found {
		t.Fatalf("D4K plant: %v, %v", found, err)
	}
	return cfg
}

// d4kRegs: all three channels on at one duty (channel mode "all").
func d4kRegs(duty int) map[string]float64 {
	return map[string]float64{"pwm.main2": float64(duty), "pwm.led3": float64(duty), "pwm.led4": float64(duty), "reg.porta": 3, "reg.portb": 1}
}

func d4kLevels(t *testing.T) []int {
	t.Helper()
	var out []int
	for _, f := range levels(t, forkFile(t, "hw/hank/emisar-d4k-3ch/anduril.h"), "PWM1_LEVELS") {
		n, err := strconv.Atoi(f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	if len(out) != 150 {
		t.Fatalf("ramp table has %d entries, want 150", len(out))
	}
	return out
}

// plant-library "Default start", plant-model "D4K ramp".
func TestD4KRamp(t *testing.T) {
	cfg := d4k(t, 1)
	if cfg.Light.ID != "emisar-d4k-3ch" || cfg.Battery.ID != "samsung-50s" {
		t.Errorf("light %s, battery %s", cfg.Light.ID, cfg.Battery.ID)
	}
	prev := -1.0
	for i, duty := range d4kLevels(t) {
		a := Commanded(&cfg.Light, d4kRegs(duty))
		if a <= prev {
			t.Errorf("level %d: %g A, not above level %d's %g A", i+1, a, i, prev)
		}
		prev = a
	}
	if math.Abs(prev-8) > 0.08 {
		t.Errorf("level 150: %.3f A, want the 8 A of all channels ± 1 %%", prev)
	}
	regs := d4kRegs(32640)
	regs["reg.porta"], regs["reg.portb"] = 0, 0
	if a := Commanded(&cfg.Light, regs); a != 0 {
		t.Errorf("enable pins off: %g A", a)
	}
}

// plant-model "One channel": the other LEDs stay dark.
func TestD4KOneChannel(t *testing.T) {
	cfg := d4k(t, 1)
	regs := d4kRegs(32640)
	regs["reg.porta"], regs["reg.portb"] = 2, 0 // LED 3 only
	op := operateCold(cfg, 1, 0, regs)
	if op.iCmd != 2 || op.iLed != 2 || op.limited {
		t.Fatalf("LED 3 at full duty: %+v, want 2 A", op)
	}
	if want := cfg.LED.flux(2); math.Abs(op.lumens-want) > 1e-9 {
		t.Errorf("%g lm, want one LED at 2 A = %g lm", op.lumens, want)
	}
}

// plant-model "Power balance": what the battery gives is LED power and heat
// in the driver, and the battery current is the LED current.
func TestD4KPowerBalance(t *testing.T) {
	cfg := d4k(t, 1)
	op := operateCold(cfg, 1, 0, d4kRegs(d4kLevels(t)[129]))
	if op.limited || op.iBat != op.iLed || op.iLed != op.iCmd {
		t.Fatalf("level 130 on a full cell: %+v", op)
	}
	n := op.iLed / 4
	heat := (op.vbat - cfg.LED.vf(n)) * op.iLed
	if heat <= 0 || math.Abs(op.pIn-op.pLed-heat) > 0.01*op.pIn || math.Abs(op.pIn-op.vbat*op.iBat) > 1e-9 {
		t.Errorf("battery %g W, LEDs %g W, driver heat %g W", op.pIn, op.pLed, heat)
	}
}

// plant-model "Empty cell": less current than commanded, at the LEDs'
// forward voltage; and the operating point is on the cell's load line.
func TestD4KEmptyCell(t *testing.T) {
	cfg := d4k(t, 0.02)
	op := operateCold(cfg, 0.02, 0, d4kRegs(32640))
	if !op.limited || op.iLed <= 0 || op.iLed >= op.iCmd {
		t.Fatalf("level 150 at 2 %% charge: %+v", op)
	}
	if v := cfg.Battery.OCV(0.02) - op.iBat*cfg.Battery.Ri(0.02); math.Abs(v-op.vbat) > 1e-6 {
		t.Errorf("cell at %g V, its load line says %g V", op.vbat, v)
	}
	if d := op.vbat - cfg.LED.vf(op.iLed/4); math.Abs(d) > 1e-3 {
		t.Errorf("%g V left over the driver, want 0", d)
	}
}

const linearLight = `schema = 1
target = "test/linear"
driver = "linear-pwm"
source = "test"

[[channels]]
name = "a"
duty_ch = "pwm.a"
full_scale = 255
max_a = 2.0
leds = 1
enable = { ch = "reg.portb", bit = 0, level = 1 }

[led]
model = "test-led"
series = 1

[thermal]
c_head_j_per_k = 30.0
c_driver_j_per_k = 5.0
k_head_driver_w_per_k = 1.0
k_driver_ambient_w_per_k = 0.2

[battery]
default = "test-cell"
form_factors = ["AA", "14500"]
`

// plant-library "Parameters of the wrong driver kind".
func TestDriverKindParameters(t *testing.T) {
	const file = "plant/lights/test-light.toml"
	boost := "[boost]\nefficiency = 0.85\ni_in_max_a = 6.0\nvin_min_v = 0.9\nvin_hiccup_v = 0.8\n"
	if _, found, err := testRepo(t, map[string]string{file: linearLight}).Light("test/linear"); err != nil || !found {
		t.Fatalf("linear light: %v, %v", found, err)
	}
	channel := linearLight[strings.Index(linearLight, "[[channels]]"):strings.Index(linearLight, "[led]")]
	for name, c := range map[string]struct{ text, param string }{
		"linear with boost":  {linearLight + boost, "boost"},
		"linear, two LEDs":   {strings.Replace(linearLight, "series = 1", "series = 2", 1), "led.series"},
		"linear, no channel": {strings.Replace(linearLight, channel, "", 1), "channels"},
		"no LEDs":            {strings.Replace(linearLight, "leds = 1", "leds = 0", 1), "channels[0].leds"},
		"boost, no boost":    {strings.Replace(testLight, boost, "", 1), "boost.efficiency"},
		"boost, channels":    {testLight + channel, "channels"},
	} {
		_, _, err := testRepo(t, map[string]string{file: c.text}).Light("x")
		d := apperr.AsError(err).Detail
		if code(err) != "invalid_model" || d["param"] != c.param || d["file"] != file {
			t.Errorf("%s: %v (%v), want invalid_model on %s of %s", name, err, d, c.param, file)
		}
	}
}
