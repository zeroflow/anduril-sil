// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// The Emisar D4v2 with the FET+1 driver (change p10-emisar-d4v2): what it uses of
// the attiny1634 and the D4K does not, checked against the datasheet
// (Atmel-8303H) in both emulators, and its unmodified AVR image.

const d4v2 = "hank/emisar-d4v2"

// "Reference channel" (19.11, tables 19-3 and 19-4): 1.1 V * 1024 / VCC, rounded
// down, one step per kelvin for the sensor. By the board line VCC is
// (battery - 0.17 V) * 1024 / 1027: 2.722, 3.121, 3.520 and 4.018 V.
func TestAVRSupplyVoltage(t *testing.T) {
	inBoth(t, func(t *testing.T, _ func(string, int64, scenario.Options) run) {
		fw := fwtest.Firmware(t, classicFw(t, "vcc"), false)
		for _, c := range []struct {
			vbat, temp float64
			want       []int
		}{
			{2.9, 25, []int{413, 413, 298, 298, 413}}, {3.3, 60, []int{360, 360, 333, 333, 360}},
			{3.7, -10, []int{320, 320, 263, 263, 320}}, {4.2, 25, []int{280, 280, 298, 298, 280}},
		} {
			sc := presses(20, 0)
			sc.Initial[0].V, sc.Initial[1].V = c.vbat, c.temp
			if vs := classicResults(exe(t, fw, sc, scenario.Options{Args: []string{"--raw-pwm"}})); !slices.Equal(vs, c.want) {
				t.Errorf("vcc.c at %v V and %v C: codes %v, want %v", c.vbat, c.temp, vs, c.want)
			}
		}
	})
}

// "Counter over one period", "Period changed while counting", "Overflow interrupt"
// (12.8.4, table 12-5 mode 10): dyntop.c.
func TestAVRTimer1Top(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		r := prog("dyntop", 40, scenario.Options{})
		vs := classicResults(r)
		want := []int{500, 1500, 1500, 500, 500, 500, 500, 2500, 2500, 1500, 500, 500, 3500, 3500}
		t.Logf("TCNT1 %v", vs)
		if len(vs) != len(want) {
			t.Fatalf("dyntop.c: %d readings %v, want %d", len(vs), vs, len(want))
		}
		for i, w := range want {
			// a reading and a write of ICR1 take up to 12 clocks together; they add up
			// from the last write of TCNT1 on (before readings 1 and 5)
			late := 12 * (i + 1)
			if i >= 4 {
				late = 12 * (i - 3)
			}
			if d := vs[i] - w; d < -late || d > late {
				t.Errorf("dyntop.c: reading %d is %d, want about %d", i+1, vs[i], w)
			}
		}
		ts, _ := times(r, "reg.porta")
		if len(ts) < 26 {
			t.Fatalf("dyntop.c: %d overflow interrupts of timer 1", len(ts))
		}
		for i := 1; i < 26; i++ {
			clocks := int64(2 * 255)
			if i >= 20 {
				clocks = 2 * 4095
			} else if i >= 10 {
				clocks = 2 * 1000
			}
			if us := ts[i] - ts[i-1]; us < clocks/8-1 || us > clocks/8+2 {
				t.Errorf("dyntop.c: overflow %d comes %d us after the one before, want %d clocks", i+1, us, clocks)
			}
		}
	})
}

// The unmodified image, model 0113, the same in both emulators.
func TestD4V2Image(t *testing.T) {
	emulatedImage(t, d4v2)
	log, _ := os.ReadFile(filepath.Join(filepath.Dir(fwtest.Firmware(t, d4v2, false)), "avr-build.log"))
	if !strings.Contains(string(log), "anduril 0113.") {
		t.Errorf("the build is not model 0113:\n%s", log)
	}
}

func TestD4V2Click(t *testing.T) {
	inBothOf(t, d4v2, func(t *testing.T, fw string) { emulatedClick(t, fw, "reg.ocr1a", "") })
}

func TestD4V2Instance(t *testing.T) { emulatedInstance(t, d4v2, "reg.ocr1a") }

func TestD4V2EEPROM(t *testing.T) {
	inBothOf(t, d4v2, func(t *testing.T, fw string) { emulatedEEPROM(t, fw, 256) })
}

func TestD4V2Noise(t *testing.T) { inBothOf(t, d4v2, d4KNoise) }

// "Same readings on the D4v2": within 0.02 V of the input.
func TestD4V2Readings(t *testing.T) { sameReadings(t, d4v2, 0.02) }

// "Outputs of the D4v2": at every level the smooth ramp stays on, the registers hold
// what the ramp tables say; and "Dithered outputs stay hidden".
func TestD4V2Outputs(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(filepath.Dir(fwtest.Firmware(t, d4v2, false)), "src", "hw", d4v2, "anduril.h"))
	if err != nil {
		t.Fatal(err)
	}
	table := func(name string) (vs []float64) {
		m := regexp.MustCompile(`#define ` + name + ` +([0-9,]+)`).FindSubmatch(src)
		if m == nil {
			t.Fatalf("no table %s", name)
		}
		for _, f := range strings.Split(string(m[1]), ",") {
			v, _ := strconv.ParseFloat(f, 64)
			vs = append(vs, v)
		}
		return vs
	}
	regs := map[string][]float64{"reg.ocr1a": table("PWM1_LEVELS"), "reg.ocr1b": table("PWM2_LEVELS"), "reg.icr1": table("PWM_TOPS")}
	inBothOf(t, d4v2, func(t *testing.T, fw string) {
		r := exe(t, fw, presses(10000, 1500, advanced(3000)...), scenario.Options{})
		level := series(r.lines, "dbg.level")
		seen := map[int]bool{}
		for i, l := range level[:len(level)-1] {
			if next := level[i+1].T; l.V > 0 && next-l.T > 10*ms {
				s := r.state(next - 5*ms) // the next level's registers are written before its dbg.level
				for ch, vs := range regs {
					if want := vs[int(l.V)-1]; s[ch] != want {
						t.Errorf("level %v at %d us: %s is %v, want %v", l.V, l.T, ch, s[ch], want)
					}
				}
				seen[int(l.V)] = true
			}
		}
		if len(seen) < 125 {
			t.Errorf("only %d levels seen", len(seen))
		}
	})
	inBothOf(t, d4k, func(t *testing.T, fw string) {
		r := exe(t, fw, presses(4000, 2000, 60), scenario.Options{})
		for _, l := range r.lines {
			if strings.HasPrefix(l.Ch, "reg.ocr") {
				t.Fatalf("the D4K reports %s without --raw-pwm", l.Ch)
			}
		}
	})
}

// backend-comparison "D4v2 on the lock commit".
func TestD4V2Compare(t *testing.T) { emulatorsCompare(t, d4v2, 12) }

// 16 bits, in both emulators.
func TestD4V2Int16Canary(t *testing.T) { int16Canary(t, d4v2, 14820*ms, "simavr", "yasimavr") }

// "Default start on the D4v2", "Regulated range of the D4v2", turbo, "Low voltage on
// the D4v2". Thermal regulation is checked by the suite (plant-thermal).
func TestD4V2Plant(t *testing.T) {
	isolateAsil(t)
	p := plantOf(Up(t, "a", "--manual", "--target", d4v2))
	if p["light"] != "emisar-d4v2" || p["battery"] != "sony-vtc6" {
		t.Errorf("up plant: %v", p)
	}
	Down(t, "a")

	advancedUI := [][]string{{"step", "8s"}, {"press", "10H"}, {"step", "3s"}, {"press", "2C"}, {"step", "2s"}}
	ev := plantRun(t, "b", []string{"--target", d4v2}, cmds(advancedUI, [][]string{{"press", "2C"}, {"step", "2s"}, {"press", "1C"}, {"step", "2s"}, {"press", "1H", "--hold", "2s"}, {"step", "3s"}}))
	// the LED current while a level lasts: the plant takes a step every 10 ms
	currents := func(level float64) (is []float64) {
		now, since := 0.0, int64(0)
		for _, l := range ev {
			switch {
			case l.Ch == "dbg.level":
				now, since = l.V, l.T
			case l.Ch == plant.ChILed && now == level && l.T-since < 11*ms:
				is = append(is, l.V)
			}
		}
		return is
	}
	if is := currents(75); len(is) == 0 || math.Abs(is[len(is)-1]-350) > 3.5 {
		t.Errorf("the 7135 at full duty gives %v mA, want 350", is)
	}
	if is := currents(150); len(is) == 0 || is[len(is)-1] > 14000 || is[len(is)-1] < 12500 {
		t.Errorf("turbo gives %v mA, want about 13400 on a full cell, from the FET alone", is)
	}

	ev = plantRun(t, "c", []string{"--target", d4v2, "--soc", "0.03"}, cmds(advancedUI, [][]string{{"step", "3m"}}))
	level := series(ev, "dbg.level")
	seen := map[float64]bool{}
	for _, l := range level {
		if l.T > 14*1000*ms {
			seen[l.V] = true
		}
	}
	if last := level[len(level)-1].V; last != 0 || len(seen) < 5 {
		t.Errorf("empty cell: %d levels on the way down, ends at %v; want several, 0", len(seen), last)
	}
}
