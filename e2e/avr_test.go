// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/compare"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/golden"
	"github.com/zeroflow/anduril-sil/internal/invariant"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
	"github.com/zeroflow/anduril-sil/internal/suite"
)

// The simavr backend (change p5-simavr-attiny1634): AVR test programs from
// backend/attiny1634/test, and the D4K's unmodified AVR image.

const d4k = "hank/emisar-d4k-3ch"

// exe runs a scenario against a firmware executable.
func exe(t *testing.T, fw string, sc *scenario.Scenario, opt scenario.Options) run {
	t.Helper()
	if err := sc.Validate(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var buf bytes.Buffer
	end, err := scenario.Run(ctx, fw, sc, &buf, opt)
	if err != nil {
		t.Fatalf("%s: %v (stderr %q)", fw, err, end.Stderr)
	}
	lines, err := scenario.ReadTrace(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return run{buf.Bytes(), lines, end}
}

// presses builds a scenario from a start time and alternating hold and pause
// times in ms, at 3.7 V and 25 C.
func presses(endMs, start int64, holdPause ...int64) *scenario.Scenario {
	sc := &scenario.Scenario{
		Initial: []scenario.Input{{Ch: "vbat", V: 3.7}, {Ch: "temp", V: 25}, {Ch: "button", V: 0}},
		EndMs:   endMs,
	}
	for i, d := range holdPause {
		sc.Events = append(sc.Events, scenario.Event{TMs: start, Ch: "button", V: float64(1 - i%2)})
		start += d
	}
	if len(holdPause)%2 == 1 {
		sc.Events = append(sc.Events, scenario.Event{TMs: start, Ch: "button", V: 0})
	}
	return sc
}

// clicks is n clicks of 60 ms with 120 ms between them.
func clicks(n int) []int64 {
	return slices.Repeat([]int64{60, 120}, n)
}

// advanced leaves the Simple UI: 10H, then a second of pause.
func advanced(then ...int64) []int64 {
	return append(append(clicks(9), 1200, 1000), then...)
}

func avrProgram(t *testing.T, name string, endMs int64) run {
	t.Helper()
	sc := &scenario.Scenario{Initial: []scenario.Input{{Ch: "button", V: 0}}, EndMs: endMs}
	return exe(t, fwtest.Firmware(t, classicFw(t, name), false), sc, scenario.Options{})
}

// inEmulators runs a test of avrProgram once per emulator of the attiny1634.
func inEmulators(t *testing.T, f func(t *testing.T)) {
	for _, n := range []string{"simavr", "yasimavr"} {
		t.Run(n, f)
	}
}

// changes of one bit or value
func times(r run, ch string) (ts []int64, vs []float64) {
	for _, l := range series(r.lines, ch) {
		ts, vs = append(ts, l.T), append(vs, l.V)
	}
	return ts, vs
}

// "Quarter speed", "Watchdog independent of the prescaler".
func TestAVRClock(t *testing.T) { inEmulators(t, avrClock) }

func avrClock(t *testing.T) {
	r := avrProgram(t, "clock", 300)
	ts, _ := times(r, "reg.portb")
	if len(ts) != 4 {
		t.Fatalf("PORTB changes at %v us, want 4", ts)
	}
	near(t, "8000 cycles at 8 MHz", ts[1]-ts[0], 1000, 2)
	near(t, "8000 cycles at 2 MHz", ts[3]-ts[2], 4000, 4)
	ticks, _ := times(r, "reg.porta")
	if len(ticks) < 12 {
		t.Fatalf("%d watchdog ticks in 300 ms", len(ticks))
	}
	for i := 1; i < len(ticks); i++ {
		// the handler starts up to 10 us later at quarter speed
		if d := ticks[i] - ticks[i-1]; d < 15980 || d > 16020 {
			t.Errorf("tick %d after %d us, want 16 ms", i, d)
		}
	}
}

// "Phase-correct PWM interrupt": 510 clocks at 8 MHz are 63.75 us.
func TestAVRPhaseCorrectPWM(t *testing.T) { inEmulators(t, avrPhaseCorrectPWM) }

func avrPhaseCorrectPWM(t *testing.T) {
	ts, _ := times(avrProgram(t, "pwm", 100), "reg.porta")
	n := len(ts) - 1
	if n < 1000 {
		t.Fatalf("%d overflows in 100 ms", n)
	}
	if clk := float64(ts[n]-ts[0]) / float64(n) * 8; math.Abs(clk-510) > 0.1 {
		t.Errorf("one overflow every %.2f timer clocks, want 510", clk)
	}
}

// A free-running conversion takes 13 ADC clocks: 1664 CPU clocks at 1/128.
func TestAVRADCRate(t *testing.T) { inEmulators(t, avrADCRate) }

func avrADCRate(t *testing.T) {
	ts, _ := times(avrProgram(t, "adc", 100), "reg.porta")
	n := len(ts) - 1
	if n < 400 {
		t.Fatalf("%d conversions in 100 ms", n)
	}
	if clk := float64(ts[n]-ts[1]) / float64(n-1) * 8; math.Abs(clk-1664) > 2 {
		t.Errorf("one conversion every %.1f CPU clocks, want 1664", clk)
	}
}

// "Short strobe", "Two-byte value".
func TestAVRWrites(t *testing.T) { inEmulators(t, avrWrites) }

func avrWrites(t *testing.T) {
	r := avrProgram(t, "writes", 10)
	ts, vs := times(r, "reg.porta")
	if len(vs) != 20 {
		t.Fatalf("%d changes of PORTA, want 10 strobes", len(vs))
	}
	for i := range vs {
		if vs[i] != float64(1-i%2) || (i%2 == 1 && ts[i]-ts[i-1] > 1) {
			t.Errorf("PORTA %v at %v us, want 1 then 0 within 1 us", vs, ts)
			break
		}
	}
	_, vs = times(r, "pwm.main2")
	for i, v := range vs {
		if want := float64(255 + i%2); v != want {
			t.Errorf("16-bit value %d is %v, want %v (all: %v)", i, v, want, vs)
			break
		}
	}
	if len(vs) != 20 {
		t.Errorf("%d changes of the 16-bit value, want 20", len(vs))
	}
}

// "Firmware reboots", and the ends of crashed and stuck code.
func TestAVRRunEnds(t *testing.T) { inEmulators(t, avrRunEnds) }

func avrRunEnds(t *testing.T) {
	for _, c := range []struct {
		prog, reason string
		status       int
		t            int64
		msg          string
	}{
		{"reset", "reset", 5, 16000, "watchdog reset"},
		{"crash", "crash", 6, 1000, "pc 0x3000"},
		{"deadsleep", "dead_sleep", 7, 1000, "at pc 0x"},
	} {
		r := avrProgram(t, c.prog, 100)
		if r.end.Reason != c.reason || r.end.Status != c.status {
			t.Errorf("%s: end %s, status %d; want %s, %d", c.prog, r.end.Reason, r.end.Status, c.reason, c.status)
		}
		near(t, c.prog+" end", r.end.T, c.t, 10)
		if !strings.Contains(r.end.Stderr, c.msg) {
			t.Errorf("%s: stderr %q does not contain %q", c.prog, r.end.Stderr, c.msg)
		}
	}
}

// hexImage reads the .hex file that Anduril's ./make wrote in a build directory.
func hexImage(t *testing.T, dir string) []byte {
	t.Helper()
	hexes, _ := filepath.Glob(filepath.Join(dir, "src", "hex", "*.hex"))
	if len(hexes) != 1 {
		t.Fatalf("hex files from ./make: %v", hexes)
	}
	text, err := os.ReadFile(hexes[0])
	if err != nil {
		t.Fatal(err)
	}
	var img []byte
	for _, l := range strings.Fields(string(text)) {
		b, err := hex.DecodeString(l[1:])
		if err != nil {
			t.Fatal(err)
		}
		if b[3] == 0 { // data record; the image has no gaps
			if at := int(b[1])<<8 | int(b[2]); at != len(img) {
				t.Fatalf("hex record at %#x after %#x bytes", at, len(img))
			}
			img = append(img, b[4:4+int(b[0])]...)
		}
	}
	return img
}

// "Same image as Anduril's build": the .hex that ./make wrote is what
// both emulators run, byte for byte. "Build record".
func TestD4KImage(t *testing.T) { emulatedImage(t, d4k) }

func emulatedImage(t *testing.T, light string) {
	fw := fwtest.Firmware(t, light, false)
	dir := filepath.Dir(fw)
	img := hexImage(t, dir)
	sim := fwtest.Firmware(t, light+"@simavr", false)
	if elf, err := os.ReadFile(filepath.Join(dir, "avr.elf")); err != nil || !bytes.Contains(elf, img[:0x1000]) {
		t.Errorf("avr.elf, which yasimavr loads, does not hold the image (%v)", err)
	}
	for _, file := range []string{filepath.Join(dir, "avr.bin"), sim} { // simavr has the image built in
		bin, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if len(img) < 8000 || !bytes.Contains(bin, img) {
			t.Errorf("the %d bytes from ./make are not in %s", len(img), file)
		}
	}
	rec, _ := os.ReadFile(filepath.Join(dir, "build-record.txt"))
	for _, want := range []string{"target " + light, "commit " + lockCommit(t), "backend yasimavr", "yasimavr 4b6c7c5",
		"yasimavr-patch 0018-avr-adc-timing.patch sha256:", "yasimavr-patch 0029-core-timer-state-after-callback.patch sha256:", "avr-gcc "} {
		if !strings.Contains("\n"+string(rec), "\n"+want) {
			t.Errorf("build record lacks %q:\n%s", want, rec)
		}
	}
	// "Same image in both emulators"
	image := func(rec []byte) string {
		_, v, _ := strings.Cut(string(rec), "\nimage ")
		v, _, _ = strings.Cut(v, "\n")
		return v
	}
	other, _ := os.ReadFile(filepath.Join(filepath.Dir(sim), "build-record.txt"))
	if a, b := image(rec), image(other); a == "" || a != b {
		t.Errorf("image %q in yasimavr, %q in simavr", a, b)
	}
}

// What the backend does not have is refused, not ignored.
func TestD4KRefused(t *testing.T) {
	if _, se, err := buildFW(t, d4k, "--ubsan"); err == nil || !strings.Contains(se, "exists for host builds only") {
		t.Errorf("--ubsan: %v, %q", err, se)
	}
	if _, se, err := buildFW(t, "sofirn/blf-lt1"); err == nil || !strings.Contains(se, "boards.def") {
		t.Errorf("light without a line in boards.def: %v, %q", err, se)
	}
	inBothFw(t, refusesOptions)
}

// inBothFw runs a test on the D4K's image in both emulators.
func inBothFw(t *testing.T, f func(t *testing.T, fw string)) { inBothOf(t, d4k, f) }

func inBothOf(t *testing.T, light string, f func(t *testing.T, fw string)) {
	for _, n := range []struct{ name, fw string }{{"simavr", light + "@simavr"}, {"yasimavr", light}} {
		t.Run(n.name, func(t *testing.T) { f(t, fwtest.Firmware(t, n.fw, false)) })
	}
}

// refusesOptions: an emulated firmware names the option it cannot honour.
func refusesOptions(t *testing.T, fw string) {
	t.Helper()
	for _, a := range []string{"--test-no-adc", "--nonsense"} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		var buf bytes.Buffer
		end, err := scenario.Run(ctx, fw, presses(100, 0), &buf, scenario.Options{Args: []string{a}})
		cancel()
		if err == nil || !strings.Contains(end.Stderr+err.Error(), a) {
			t.Errorf("%s: end %+v, %v; want a refusal that names it", a, end, err)
		}
	}
}

// "Run a scenario", "State names", "Grant size", and two equal runs.
func TestD4KClick(t *testing.T) {
	inBothFw(t, func(t *testing.T, fw string) { emulatedClick(t, fw, "pwm.main2", "reg.portb") })
}

// pwm is the output of the lowest levels, enable the register with its enable
// bit 0 ("" without one).
func emulatedClick(t *testing.T, fw, pwm, enable string) {
	sc := presses(12000, 6000, 100, 1900, 100)
	r := exe(t, fw, sc, scenario.Options{})
	if r.end.Reason != "bye" || r.end.Status != 0 {
		t.Fatalf("end %+v", r.end)
	}
	var states []string
	for _, l := range r.lines {
		if l.Ch == "dbg.state" && l.T > 5000*ms {
			states = append(states, l.S)
		}
	}
	if !slices.Contains(states, "steady_state") || states[len(states)-1] != "off_state" {
		t.Errorf("states after the clicks: %v", states)
	}
	lit, off := r.state(7900*ms), r.state(12000*ms)
	if lit["dbg.level"] == 0 || lit[pwm] == 0 || (enable != "" && !bit(lit[enable], 0)) {
		t.Errorf("lit: level %v, %s %v, enable %v", lit["dbg.level"], pwm, lit[pwm], lit[enable])
	}
	if off["dbg.level"] != 0 || off[pwm] != 0 || (enable != "" && bit(off[enable], 0)) {
		t.Errorf("off: level %v, %s %v, enable %v", off["dbg.level"], pwm, off[pwm], off[enable])
	}
	if b := exe(t, fw, sc, scenario.Options{GrantUs: 1 * ms}); !bytes.Equal(r.raw, b.raw) {
		t.Error("1 ms grants give another trace")
	}
	if b := exe(t, fw, sc, scenario.Options{}); !bytes.Equal(r.raw, b.raw) {
		t.Error("a second run gives another trace")
	}
}

// "Instance".
func TestD4KInstance(t *testing.T) { emulatedInstance(t, d4k, "pwm.main2") }

func emulatedInstance(t *testing.T, light, pwm string) {
	for _, be := range []string{"simavr", "yasimavr"} {
		t.Run(be, func(t *testing.T) { instanceIn(t, light, pwm, be) })
	}
}

func instanceIn(t *testing.T, light, pwm, backend string) {
	isolateAsil(t)
	Up(t, "a", "--manual", "--target", light, "--backend", backend, "--plant", "none")
	Asil(t, 0, "step", "6s", "-i", "a")
	Asil(t, 0, "press", "1C", "-i", "a")
	Asil(t, 0, "step", "1s", "-i", "a")
	st := Asil(t, 0, "status", "-i", "a")
	out, _ := st["outputs"].(obj)
	if out["dbg.level"] == 0.0 || out[pwm] == 0.0 {
		t.Errorf("after 1C: outputs %v", out)
	}
	w := StartWatch(t, "a")
	Down(t, "a")
	if lines, code := w.Rest(t); code != 0 || !strings.Contains(fmt.Sprint(lines), "reason:bye") {
		t.Errorf("watch until down: exit %d, %v, want an end with reason bye", code, lines)
	}
}

// "Configuration survives": 10H leaves the Simple UI. 5C from off starts
// momentary mode in the Advanced UI only, here after a restart.
func TestD4KEEPROM(t *testing.T) {
	inBothFw(t, func(t *testing.T, fw string) { emulatedEEPROM(t, fw, 256) })
}

func emulatedEEPROM(t *testing.T, fw string, size int) {
	ee := filepath.Join(t.TempDir(), "ee")
	momentary := func(r run) bool {
		return slices.ContainsFunc(r.lines, func(l scenario.Line) bool { return l.S == "momentary_state" })
	}
	click5 := presses(5000, 1500, clicks(5)...)
	if momentary(exe(t, fw, click5, scenario.Options{})) {
		t.Fatal("5C starts momentary mode with a fresh EEPROM: the test tells nothing")
	}
	exe(t, fw, presses(8000, 1500, advanced()...), scenario.Options{EEPROM: ee})
	if b, _ := os.ReadFile(ee); len(b) != size || bytes.Count(b, []byte{0xff}) == size {
		t.Fatalf("EEPROM file: %d bytes, or erased", len(b))
	}
	if !momentary(exe(t, fw, click5, scenario.Options{EEPROM: ee})) {
		t.Error("5C does not start momentary mode: the Advanced UI did not survive the restart")
	}
}

// "Battery readings", "Temperature readings", also with the firmware asleep
// between its measurements.
func TestD4KReadings(t *testing.T) { inBothFw(t, d4KReadings) }

func d4KReadings(t *testing.T, fw string) {
	for _, v := range []float64{2.8, 2.9, 3.3, 3.7, 4.2} {
		sc := presses(4000, 0)
		sc.Initial[0].V = v
		if got := exe(t, fw, sc, scenario.Options{}).state(4000 * ms)["dbg.voltage"] / 50; math.Abs(got-v) > 0.05 {
			t.Errorf("%.2f V reads %.2f V", v, got)
		}
	}
	// lit at a low level, 25 C and then 60 C
	sc := presses(40000, 1500, 60)
	sc.Events = append(sc.Events, scenario.Event{TMs: 20000, Ch: "temp", V: 60})
	r := exe(t, fw, sc, scenario.Options{})
	a, b := r.state(20000 * ms)["dbg.temperature"], r.state(40000 * ms)["dbg.temperature"]
	if math.Abs(b-a-35) > 2 {
		t.Errorf("25 C reads %v, 60 C reads %v; want 35 more", a, b)
	}
}

// Seeded noise, as in the host runtime.
func TestD4KNoise(t *testing.T) { inBothFw(t, d4KNoise) }

func d4KNoise(t *testing.T, fw string) {
	with := func(sigma, seed float64) []byte {
		sc := presses(10000, 3000, clicks(4)...)
		sc.Env = &scenario.EnvBlock{ADCNoiseLSB: sigma, Seed: seed}
		return exe(t, fw, sc, scenario.Options{Args: sc.Env.Args()}).raw
	}
	a := with(4, 1)
	if !bytes.Equal(a, with(4, 1)) {
		t.Error("the same seed gives different traces")
	}
	if bytes.Equal(a, with(4, 2)) || bytes.Equal(a, with(0, 1)) {
		t.Error("another seed, or no noise, gives the same trace")
	}
}

// pwm.* is the level the interrupt dithers to; the PWM register averages it.
func TestD4KDither(t *testing.T) {
	fw := fwtest.Firmware(t, d4k, false)
	// Advanced UI, then hold from off and let go at a level; 2C 2C is turbo
	seen := map[int]bool{}
	for _, holdMs := range []int64{420, 1250, 1900} {
		sc := presses(11000, 1500, advanced(holdMs)...)
		seen[checkDither(t, exe(t, fw, sc, scenario.Options{Args: []string{"--raw-pwm"}}))] = true
	}
	sc := presses(11000, 1500, advanced(60, 120, 60, 1000, 60, 120, 60)...)
	seen[checkDither(t, exe(t, fw, sc, scenario.Options{Args: []string{"--raw-pwm"}}))] = true
	t.Logf("levels: %v", seen)
	if !seen[150] || len(seen) != 4 {
		t.Errorf("levels %v, want 4 with 150", seen)
	}
}

// checkDither compares the averages over the last 2 s and returns the level.
func checkDither(t *testing.T, r run) int {
	t.Helper()
	const from, to = 9000 * ms, 11000 * ms
	s := r.state(from)
	level := int(s["dbg.level"])
	for ch, reg := range map[string]string{"pwm.main2": "reg.ocr0a", "pwm.led3": "reg.ocr1a", "pwm.led4": "reg.ocr1b"} {
		want := mean(r, ch, from, to) / 128
		got := mean(r, reg, from, to)
		if math.Abs(got-want) > 0.01*want { // level 1 is 0 in the table: exactly 0
			t.Errorf("level %d: %s averages %.3f, %s says %.3f", level, reg, got, ch, want)
		}
	}
	return level
}

// mean is the time average of a channel over [from, to].
func mean(r run, ch string, from, to int64) float64 {
	v, last, sum := r.state(from)[ch], from, 0.0
	for _, l := range series(r.lines, ch) {
		if l.T > from && l.T <= to {
			sum += v * float64(l.T-last)
			v, last = l.V, l.T
		}
	}
	return (sum + v*float64(to-last)) / float64(to-from)
}

// "Overflow in the stepped ramp": 16-bit int on the AVR, 32-bit on the host.
func TestInt16Canary(t *testing.T) {
	patch := filepath.Join(fwtest.RepoRoot(t), "suite", "patches", "int16-canary.patch")
	// Advanced UI, 1C on, 6C while on makes the ramp stepped, 1C off, hold
	sc := presses(19000, 1500, slices.Concat(advanced(60, 1000), clicks(5), []int64{60, 1000, 60, 1000, 8000})...)
	levels := func(tgt string, r run) []float64 {
		// the steps: levels that last, not the ones faded through
		var v []float64
		lv := series(r.lines, "dbg.level")
		for i, l := range lv[:len(lv)-1] {
			if l.T > 9500*ms && lv[i+1].T-l.T > 100*ms && !slices.Contains(v, l.V) {
				v = append(v, l.V)
			}
		}
		slices.Sort(v)
		t.Logf("%s: levels %v", tgt, v)
		return v
	}
	for _, tgt := range []string{target, d4k} {
		patched, se, err := buildFW(t, tgt, "--patch", patch)
		if err != nil {
			t.Fatalf("%v: %s", err, se)
		}
		plain := exe(t, fwtest.Firmware(t, tgt, false), sc, scenario.Options{})
		canary := exe(t, patched, sc, scenario.Options{})
		a, b := levels(tgt, plain), levels(tgt+" canary", canary)
		if tgt == d4k {
			if slices.Equal(a, b) {
				t.Errorf("%s: the overflow changes no level", tgt)
			}
		} else if !bytes.Equal(plain.raw, canary.raw) {
			t.Errorf("%s: the canary changes the host trace", tgt)
		}
	}
}

// The same on both backends of one light: the stepped ramp of its suite, whose
// hold from off begins at from.
func TestX4Int16Canary(t *testing.T) { int16Canary(t, x4, 14820*ms, "host", "avr") }

// "Overflow on the D3AA".
func TestD3AAInt16Canary(t *testing.T) { int16Canary(t, target, 16820*ms, "host", "avr") }

// "Overflow on the D4K in both emulators".
func TestD4KInt16Canary(t *testing.T) { int16Canary(t, d4k, 14820*ms, "simavr", "yasimavr") }

func int16Canary(t *testing.T, light string, from int64, backends ...string) {
	root := fwtest.RepoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "suite", light, "scenarios", "ramp-stepped.json"))
	if err != nil {
		t.Fatal(err)
	}
	sc, err := scenario.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	patch := filepath.Join(root, "suite", "patches", "int16-canary.patch")
	for _, be := range backends {
		plain, _, err := buildFW(t, light, "--backend", be)
		if err != nil {
			t.Fatal(err)
		}
		patched, se, err := buildFW(t, light, "--backend", be, "--patch", patch)
		if err != nil {
			t.Fatalf("%v: %s", err, se)
		}
		p, c := exe(t, plain, sc, scenario.Options{}), exe(t, patched, sc, scenario.Options{})
		levels := func(r run) (v []float64) { // that last, not the ones faded through
			lv := series(r.lines, "dbg.level")
			for i, l := range lv[:len(lv)-1] {
				if l.T > from && lv[i+1].T-l.T > 100*ms {
					v = append(v, l.V)
				}
			}
			return v
		}
		a, b := levels(p), levels(c)
		t.Logf("%s: levels %v, with the canary %v", be, a, b)
		if be == "host" && !bytes.Equal(p.raw, c.raw) {
			t.Error("the canary changes the host trace")
		}
		if be != "host" && slices.Equal(a, b) {
			t.Error("the overflow changes no level on " + be)
		}
	}
}

// backend-comparison "Behaviour differs" and "Interrupt time missing on the
// host": the comparison finds both.
func TestX4Compare(t *testing.T) {
	// the readout runs until the press at 16 s, before the listed difference
	compareFinds(t, x4, "attiny1616.c", "unsigned xt_adc_isr_cycles = 109;", 16000*ms)
}

func TestD3AACompare(t *testing.T) {
	compareFinds(t, target, "avr32dd20.c", "unsigned xt_adc_isr_cycles = 89;", 16000*ms)
}

// compareFinds checks that the comparison of a light passes, and that it
// fails with the 16-bit canary, and with the ADC interrupt time (the line
// cycles of the MCU's source in arch/host/mcu) set to 0, in battcheck-3c
// before the time press.
func compareFinds(t *testing.T, light, source, cycles string, press int64) {
	root := fwtest.RepoRoot(t)
	s, err := suite.Load(root, light, "host", []string{"host", "avr"})
	if err != nil {
		t.Fatal(err)
	}
	fw := map[string]string{}
	for _, be := range []string{"host", "avr"} {
		if fw[be], _, err = buildFW(t, light, "--backend", be); err != nil {
			t.Fatal(err)
		}
	}
	// the first difference of a channel that is not listed, nil without one
	diff := func(fw map[string]string, scen, ch string) *compare.Difference {
		r, err := compare.Run(context.Background(), s, t.TempDir(), compare.Options{Backends: [2]string{"host", "avr"}, Firmware: fw, Library: plant.Library{Root: root}, Only: scen})
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range r.Scenarios[0].Differences {
			if d.Channel == ch && d.Known == "" {
				return &d
			}
		}
		return nil
	}
	// the lock commit passes, and every listed difference still occurs
	r, err := compare.Run(context.Background(), s, t.TempDir(), compare.Options{Backends: [2]string{"host", "avr"}, Firmware: fw, Library: plant.Library{Root: root}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Failures()) > 0 || len(r.Stale) > 0 || len(r.Scenarios) != len(s.Manifest.Scenarios) {
		t.Errorf("the lock commit fails the comparison:\n%s", compare.Summary(r))
	}
	patch := func(file string) map[string]string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return bothPatched(t, light, string(b))
	}

	canary := patch(filepath.Join(root, "suite", "patches", "int16-canary.patch"))
	if d := diff(canary, "ramp-stepped", "dbg.level"); d == nil || d.Kind != "value" {
		t.Errorf("ramp-stepped with the canary: %+v, want another level", d)
	} else {
		t.Log(d.Msg)
	}

	src := filepath.Join(filepath.Dir(fw["host"]), "src", "arch", "host", "mcu", source)
	text, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range strings.Split(string(text), "\n") {
		if l == cycles {
			free := bothPatched(t, light, fmt.Sprintf("--- a/arch/host/mcu/%s\n+++ b/arch/host/mcu/%s\n@@ -%d,1 +%d,1 @@\n-%s\n+unsigned xt_adc_isr_cycles = 0;\n",
				source, source, i+1, i+1, l))
			if d := diff(free, "battcheck-3c", "dbg.level"); d == nil || d.A == nil || d.A.T >= press {
				t.Errorf("battcheck-3c without the interrupt time: %+v, want a difference in the readout", d)
			} else {
				t.Log(d.Msg)
			}
			return
		}
	}
	t.Errorf("%s has no line %q", src, cycles)
}

// bug-replays "The sleep mode is the cause": the patch of x1-sleep-voltage
// without its change of the sleep mode.
func TestX4SleepModeIsCause(t *testing.T) {
	root := fwtest.RepoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "suite", "patches", "attiny1616-sleep-adc-slow.patch"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	from := strings.LastIndex(text[:max(0, strings.Index(text, "SLEEP_MODE_PWR_DOWN"))], "@@ -")
	to := strings.Index(text, "--- a/fsm/")
	if from < 0 || to < from || strings.Count(text, "SLEEP_MODE") != 2 {
		t.Fatal("no hunk of its own changes the sleep mode")
	}
	fw := bothPatched(t, x4, text[:from]+text[to:])
	b, err = os.ReadFile(filepath.Join(root, "suite", x4, "scenarios", "sleep-voltage.json"))
	if err != nil {
		t.Fatal(err)
	}
	sc, err := scenario.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	light, _, err := plant.Library{Root: root}.Light(x4)
	if err != nil {
		t.Fatal(err)
	}
	for be, bin := range fw {
		r := exe(t, bin, sc, scenario.Options{})
		if v := invariant.CheckSleepVoltage(r.lines, &light, invariant.Meta{Scenario: "sleep-voltage", EndUs: r.end.T, SettleUs: 200}); v.Status != invariant.Pass {
			t.Errorf("%s: %+v, want the check to hold", be, v)
		}
	}
}

// The closed loop of the D4K's plant and firmware. plant-model "Low voltage"
// and "Turbo regulates"; plant-library "Default start".
func TestD4KPlant(t *testing.T) {
	isolateAsil(t)
	p := plantOf(Up(t, "a", "--manual", "--target", d4k))
	if p["light"] != "emisar-d4k-3ch" || p["battery"] != "samsung-50s" {
		t.Errorf("up plant: %v", p)
	}
	Down(t, "a")

	advancedUI := [][]string{{"step", "8s"}, {"press", "10H"}, {"step", "3s"}, {"press", "2C"}, {"step", "2s"}}
	ev := plantRun(t, "b", []string{"--target", d4k}, cmds(advancedUI, [][]string{{"press", "2C"}, {"step", "2m"}}))
	level := series(ev, "dbg.level")
	if top, last := maxOf(level), level[len(level)-1]; top.V != 150 || last.V >= 150 || last.V == 0 {
		t.Errorf("turbo: level peaks at %v and is %v after 2 min, want 150 and lower but on", top.V, last.V)
	}
	if i := maxOf(series(ev, plant.ChIBat)).V; math.Abs(i-8000) > 80 {
		t.Errorf("turbo draws %v mA, want 8 A", i)
	}

	ev = plantRun(t, "c", []string{"--target", d4k, "--soc", "0.03"}, cmds(advancedUI, [][]string{{"step", "3m"}}))
	level = series(ev, "dbg.level")
	seen := map[float64]bool{}
	for _, l := range level {
		if l.T > 14*1000*ms {
			seen[l.V] = true
		}
	}
	if last := level[len(level)-1].V; maxOf(level).V != 130 || last != 0 || len(seen) < 5 {
		t.Errorf("empty cell: peak level %v, %d levels on the way down, ends at %v; want 130, several, 0", maxOf(level).V, len(seen), last)
	}
}

// goldenOf runs one golden scenario on a patched AVR image.
func goldenOf(t *testing.T, tgt string, backends []string, patch, scen string) *golden.Result {
	t.Helper()
	root := fwtest.RepoRoot(t)
	file := filepath.Join(t.TempDir(), "p.patch")
	if err := os.WriteFile(file, []byte(patch), 0o644); err != nil {
		t.Fatal(err)
	}
	fw, se, err := buildFW(t, tgt, "--backend", "avr", "--patch", file)
	if err != nil {
		t.Fatalf("%v: %s", err, se)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(fw)) })
	be := "avr"
	if tgt == d4k || tgt == d4s || tgt == d4v2 || tgt == dm11b || tgt == d1v2 {
		be = "yasimavr" // the default of these
	}
	s, err := suite.Load(root, tgt, be, backends)
	if err != nil {
		t.Fatal(err)
	}
	s.Replays = nil
	lib := plant.Library{Root: root}
	light, _, err := lib.Light(tgt)
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.Run(context.Background(), t.TempDir(), suite.Options{Light: &light, Library: lib, Only: scen,
		Firmware: func(context.Context, *suite.PatchRef) (string, error) { return fw, nil }})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Checks {
		if c.Golden != nil {
			return c.Golden
		}
	}
	t.Fatalf("no golden check for %s", scen)
	return nil
}

// golden-traces: a changed ramp value is found, a build that only runs a
// little later is not. The D4K may start 0.3 ms later in every
// scenario, since its clicks lie between the firmware's ticks. So may the X4 in
// lockout-4c and ramp-stepped, whose clicks were moved there. In its
// battcheck-3c, aux-config-7c and turbo-2c the press at 8.36 s comes about
// 0.1 ms after a tick, so there it is 50 cycles; a change that delays the start by more moves the next changes by a
// whole tick (15 ms) and needs new goldens.
func TestD4KGoldens(t *testing.T) {
	avrGoldens(t, d4k, []string{"yasimavr", "simavr"}, ",505,", ",504,", "pwm.main2",
		map[int][]string{2400: {"on-off", "lockout-4c", "ramp-hold", "ramp-stepped", "battcheck-3c", "aux-config-7c", "turbo-2c"}})
}

// The D4S's clicks were moved to at least 4 ms from a tick.
func TestD4SGoldens(t *testing.T) {
	avrGoldens(t, d4s, []string{"yasimavr", "simavr"}, ",62,65,68,", ",62,66,68,", "reg.ocr0a",
		map[int][]string{2400: {"on-off", "lockout-4c", "ramp-hold", "ramp-stepped", "battcheck-3c", "aux-config-7c", "turbo-2c"}})
}

// The D4v2's clicks, too.
func TestD4V2Goldens(t *testing.T) {
	avrGoldens(t, d4v2, []string{"yasimavr", "simavr"}, ",78,80,82,85,", ",78,80,83,85,", "reg.ocr1a",
		map[int][]string{2400: {"on-off", "lockout-4c", "ramp-hold", "ramp-stepped", "battcheck-3c", "aux-config-7c", "turbo-2c"}})
}

// The 0273's clicks are the D4v2's.
func TestDM11BGoldens(t *testing.T) {
	avrGoldens(t, dm11b, []string{"yasimavr", "simavr"}, ",505,539,", ",504,539,", "pwm.main",
		map[int][]string{2400: {"on-off", "lockout-4c", "ramp-hold", "ramp-stepped", "battcheck-3c", "aux-config-7c", "turbo-2c"}})
}

// The D1's clicks are the 0273's.
func TestD1V2Goldens(t *testing.T) {
	avrGoldens(t, d1v2, []string{"yasimavr", "simavr"}, ",107,110,113,", ",107,111,113,", "reg.ocr1a",
		map[int][]string{2400: {"on-off", "lockout-4c", "ramp-hold", "ramp-stepped", "battcheck-3c", "aux-config-7c", "turbo-2c"}})
}

func TestX4AVRGoldens(t *testing.T) {
	avrGoldens(t, x4, []string{"host", "avr"}, " 237, 255, ", " 237, 254, ", "reg.dac0_data",
		map[int][]string{3000: {"on-off", "ramp-hold", "lockout-4c", "ramp-stepped"}, 50: {"battcheck-3c", "aux-config-7c", "turbo-2c"}})
}

// The D3AA starts at 4 MHz: 1200 cycles are 0.3 ms.
func TestD3AAAVRGoldens(t *testing.T) {
	avrGoldens(t, target, []string{"host", "avr"}, "  37,  40,  43,", "  37,  41,  43,", "reg.dac0_data",
		map[int][]string{600: {"lockout-4c", "ramp-stepped"}, 1200: {"lockout-4c", "ramp-stepped"}, 50: {"on-off", "ramp-hold", "battcheck-3c", "aux-config-7c", "turbo-2c"}})
}

// old and new are the ramp table's text for level 50.
func avrGoldens(t *testing.T, tgt string, backends []string, old, new, ch string, later map[int][]string) {
	src := filepath.Join(filepath.Dir(fwtest.Firmware(t, tgt, false)), "src")
	change := func(file, line string, with func(l string) string) string {
		text, err := os.ReadFile(filepath.Join(src, file))
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(text), "\n") {
			if strings.Contains(l, line) {
				w := with(l)
				return fmt.Sprintf("--- a/%s\n+++ b/%s\n@@ -%d,1 +%d,%d @@\n-%s\n+%s\n", file, file, i+1, i+1,
					1+strings.Count(w, "\n"), l, strings.ReplaceAll(w, "\n", "\n+"))
			}
		}
		t.Fatalf("%s has no line with %q", file, line)
		return ""
	}
	table := "hw/" + tgt + "/anduril.h"
	if tgt == d1v2 {
		table = "hw/hank/noctigon-kr4/nofet/anduril.h" // the D1 includes it
	}
	ramp := change(table, old, func(l string) string { return strings.Replace(l, old, new, 1) })
	if g := goldenOf(t, tgt, backends, ramp, "ramp-hold"); g.Status != "mismatch" || !slices.Contains(g.Mismatch.Channels, ch) {
		t.Errorf("level 50 changed: %+v %+v, want a mismatch that names %s", g, g.Mismatch, ch)
	}

	// more cycles before the firmware starts: everything comes that much later
	for cycles, scenarios := range later {
		slow := change("fsm/main.c", "int main() {", func(l string) string {
			return fmt.Sprintf("%s\n    __builtin_avr_delay_cycles(%d);", l, cycles)
		})
		for _, scen := range scenarios {
			if g := goldenOf(t, tgt, backends, slow, scen); g.Status != "match" {
				t.Errorf("%s, started %d cycles later: %+v %+v, want a match", scen, cycles, g, g.Mismatch)
			}
		}
	}
}
