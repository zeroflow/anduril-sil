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
tier = "estimated"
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
		"nine channels":      {strings.Replace(linearLight, channel, strings.Repeat(channel, 9), 1), "channels"},
		"no LEDs":            {strings.Replace(linearLight, "leds = 1", "leds = 0", 1), "channels[0].leds"},
		"period is the duty": {strings.Replace(linearLight, "leds = 1", "leds = 1\ntop_ch = \"pwm.a\"", 1), "channels[0].top_ch"},
		"two switched": {strings.Replace(linearLight, channel, strings.Replace(channel, "leds = 1", "leds = 1\nswitched = true", 1)+
			strings.Replace(channel, "leds = 1", "leds = 1\nswitched = true", 1), 1), "channels[1].switched"},
		"rise, not switched":       {strings.Replace(linearLight, "leds = 1", "leds = 1\nrise_share = 0.1", 1), "channels[0].rise_share"},
		"resistance, not switched": {strings.Replace(linearLight, "leds = 1", "leds = 1\nr_ohm = 0.1", 1), "channels[0].r_ohm"},
		"share without resistance": {strings.Replace(linearLight, "leds = 1", "leds = 1\nr_body_share = 0.5", 1), "channels[0].r_body_share"},
		"boost, no boost":          {strings.Replace(testLight, boost, "", 1), "boost.efficiency"},
		"boost, channels":          {testLight + channel, "channels"},
	} {
		_, _, err := testRepo(t, map[string]string{file: c.text}).Light("x")
		d := apperr.AsError(err).Detail
		if code(err) != "invalid_model" || d["param"] != c.param || d["file"] != file {
			t.Errorf("%s: %v (%v), want invalid_model on %s of %s", name, err, d, c.param, file)
		}
	}
}

// ints is one ramp table of a light's anduril.h.
func ints(t *testing.T, file, name string) (out []int) {
	t.Helper()
	return intsOf(t, forkFile(t, file), name)
}

func intsOf(t *testing.T, src, name string) (out []int) {
	t.Helper()
	for _, f := range levels(t, src, name) {
		n, err := strconv.Atoi(f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	if len(out) != 150 {
		t.Fatalf("%s has %d entries, want 150", name, len(out))
	}
	return out
}

// plant-model "D4v2 ramp" and "Duty relative to a period register".
func TestD4V2Ramp(t *testing.T) {
	cfg, found, err := Library{Root: fwtest.RepoRoot(t)}.Resolve("hank/emisar-d4v2", Choice{SOC: 1, Ambient: 25})
	if err != nil || !found {
		t.Fatalf("D4v2 plant: %v, %v", found, err)
	}
	const file = "hw/hank/emisar-d4v2/anduril.h"
	sevens, fets, tops := ints(t, file, "PWM1_LEVELS"), ints(t, file, "PWM2_LEVELS"), ints(t, file, "PWM_TOPS")
	at := func(level int) float64 {
		return Commanded(&cfg.Light, map[string]float64{"reg.ocr1a": float64(sevens[level-1]), "reg.ocr1b": float64(fets[level-1]),
			"reg.icr1": float64(tops[level-1]), "reg.ddrb": 1 << 3, "reg.ddra": 1 << 6})
	}
	for l := 2; l <= 149; l++ {
		if at(l) < at(l-1) {
			t.Errorf("level %d: %g A, less than level %d's %g A", l, at(l), l-1, at(l-1))
		}
	}
	if a, want := at(75), cfg.Light.Channels[0].MaxA; math.Abs(a-want) > 1e-9 {
		t.Errorf("level 75: %g A, want the 7135's %g A", a, want)
	}
	if a, want := at(150), cfg.Light.Channels[1].MaxA; math.Abs(a-want) > 1e-9 {
		t.Errorf("level 150: %g A, want the FET's %g A alone", a, want)
	}
	if a, want := at(1), 0.35/4095; math.Abs(a-want) > 1e-9 {
		t.Errorf("level 1: %g A, want 1/4095 of the 7135's current", a)
	}
	// before the period is known, full_scale counts; more than the period is full duty
	seven := cfg.Light.Channels[0]
	regs := map[string]float64{"reg.ocr1a": 51, "reg.ddrb": 1 << 3}
	if a := seven.commanded(regs); math.Abs(a-0.07) > 1e-9 {
		t.Errorf("51 without a period: %g A, want a fifth of 0.35 A", a)
	}
	if regs["reg.icr1"] = 40; seven.commanded(regs) != 0.35 {
		t.Errorf("51 of 40: %g A, want full duty", seven.commanded(regs))
	}
}

// plant-model "Part duty of the FET": light, current and power are the time shares
// of the FET being on and off, so the light is nearly proportional to the duty.
func TestD4V2Switched(t *testing.T) {
	cfg, found, err := Library{Root: fwtest.RepoRoot(t)}.Resolve("hank/emisar-d4v2", Choice{SOC: 1, Ambient: 25})
	if err != nil || !found {
		t.Fatalf("D4v2 plant: %v, %v", found, err)
	}
	at := func(fet float64) operating {
		return operate(cfg, &state{soc: 1, tHead: 25}, map[string]float64{"reg.ocr1a": 255, "reg.ocr1b": fet, "reg.icr1": 255, "reg.ddrb": 1 << 3, "reg.ddra": 1 << 6})
	}
	fet := &cfg.Light.Channels[1]
	fet.RiseShare = 0
	off, on, part := at(0), at(255), at(51)
	for name, v := range map[string][3]float64{
		"iLed": {off.iLed, on.iLed, part.iLed}, "iBat": {off.iBat, on.iBat, part.iBat}, "vbat": {off.vbat, on.vbat, part.vbat},
		"pIn": {off.pIn, on.pIn, part.pIn}, "pLed": {off.pLed, on.pLed, part.pLed}, "lumens": {off.lumens, on.lumens, part.lumens},
	} {
		if want := 0.8*v[0] + 0.2*v[1]; math.Abs(v[2]-want) > 1e-9 {
			t.Errorf("%s at a fifth of the duty: %g, want %g", name, v[2], want)
		}
	}
	// the same mean current without the switching gives clearly more light
	fet.Switched = false
	if steady := at(51); steady.lumens < 1.2*part.lumens {
		t.Errorf("steady current gives %g lm, switched %g lm: want at least 20 %% more", steady.lumens, part.lumens)
	}
	// plant-model "Rise of the current": a long pulse loses the time constant, full duty nothing
	fet.Switched, fet.RiseShare = true, 0.02
	if got, want := at(51).iLed, off.iLed+0.18*(on.iLed-off.iLed); math.Abs(got-want) > 1e-3 {
		t.Errorf("a fifth of the duty with a rise of 0.02: %g A, want %g A", got, want)
	}
	if got := at(255).iLed; got != on.iLed {
		t.Errorf("full duty with a rise: %g A, want %g A", got, on.iLed)
	}
}

// plant-model "Current from the cell's voltage": the voltages around the loop add up.
func TestD4V2Resistance(t *testing.T) {
	cfg, _, err := Library{Root: fwtest.RepoRoot(t)}.Resolve("hank/emisar-d4v2", Choice{SOC: 1, Ambient: 25})
	if err != nil {
		t.Fatal(err)
	}
	fet := &cfg.Light.Channels[1]
	fet.ROhm, fet.MaxA = 0.04, 30
	last := math.Inf(1)
	for _, soc := range []float64{1, 0.8, 0.5, 0.2} {
		op := operate(cfg, &state{soc: soc, tHead: 25}, map[string]float64{"reg.ocr1b": 255, "reg.icr1": 255, "reg.ddra": 1 << 6})
		if got, want := op.vbat-0.04*op.iLed, cfg.LED.vf(op.iLed/4); math.Abs(got-want) > 1e-6 {
			t.Errorf("at %g: %g V left for the LEDs, they need %g V at %g A", soc, got, want, op.iLed)
		}
		if op.iLed >= last || op.iLed <= 0 {
			t.Errorf("at %g: %g A, want less than %g A with a lower cell", soc, op.iLed, last)
		}
		last = op.iLed
	}
	// plant-model "Heat of the resistance": what the body gets, the driver does not
	fet.RBodyShare = 0.75
	regs := map[string]float64{"reg.ocr1b": 255, "reg.icr1": 255, "reg.ddra": 1 << 6}
	op := operate(cfg, &state{soc: 1, tHead: 25}, regs)
	if want := 0.75 * 0.04 * op.iLed * op.iLed; math.Abs(op.pBody-want) > 1e-9 || op.pBody >= op.pIn-op.pLed {
		t.Errorf("body gets %g W of %g W, want %g W", op.pBody, op.pIn-op.pLed, want)
	}
	rise := func(share float64) (driver, body float64) {
		fet.RBodyShare = share
		s := state{soc: 1, tHead: 25, tDriver: 25, tBody: 25, ambient: 25}
		s.advance(cfg, operate(cfg, &s, regs), 0.01)
		return s.tDriver - 25, s.tBody - 25
	}
	d0, b0 := rise(0)
	d1, b1 := rise(1)
	th := cfg.Light.Thermal
	if b0 != 0 || math.Abs((d0-d1)*th.CDriverJPerK-b1**th.CBodyJPerK) > 1e-6 || b1 <= 0 {
		t.Errorf("heat moved from the driver (%g K) does not equal the body's (%g K)", d0-d1, b1)
	}
	if fet.MaxA = 1; fet.onCurrent(cfg, 1, 0) != 1 {
		t.Error("max_a does not limit the current")
	}
}

// plant-model "Sensor error of one light": only what the firmware reads moves.
func TestSensorOffset(t *testing.T) {
	lib := Library{Root: fwtest.RepoRoot(t)}
	cfg, _, err := lib.Resolve("hank/emisar-d4v2", Choice{SOC: 1, Ambient: 25, SensorOffset: -4.4})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	inputs, debug := New(cfg).Boot()
	for _, v := range append(inputs, debug...) {
		got[v.Ch] = v.V
	}
	if got[ChTemp] != 20.6 || got[ChTDriver] != 25 {
		t.Errorf("temp %g, driver %g: want 20.6 and 25", got[ChTemp], got[ChTDriver])
	}
	if _, _, err := lib.Resolve("hank/emisar-d4v2", Choice{SOC: 1, Ambient: 25, SensorOffset: 11}); code(err) != "value_out_of_range" {
		t.Errorf("offset 11: %v, want value_out_of_range", err)
	}
}
