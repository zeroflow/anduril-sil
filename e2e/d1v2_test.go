// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// The Emisar D1 with the linear driver (change p12-emisar-d1-linear): its unmodified AVR
// image in both emulators. Timer 1 with TOP in ICR1 is checked for the D4v2: TestAVRTimer1Top.

const d1v2 = "hank/emisar-d1v2/nofet"

// The unmodified image, model 0125, the same in both emulators.
func TestD1V2Image(t *testing.T) {
	emulatedImage(t, d1v2)
	log, _ := os.ReadFile(filepath.Join(filepath.Dir(fwtest.Firmware(t, d1v2, false)), "avr-build.log"))
	if !strings.Contains(string(log), "anduril 0125.") {
		t.Errorf("the build is not model 0125:\n%s", log)
	}
}

func TestD1V2Click(t *testing.T) {
	inBothOf(t, d1v2, func(t *testing.T, fw string) { emulatedClick(t, fw, "reg.ocr1a", "reg.portb") })
}

func TestD1V2Instance(t *testing.T) { emulatedInstance(t, d1v2, "reg.ocr1a") }

// "Same readings on the D1".
func TestD1V2Readings(t *testing.T) { sameReadings(t, d1v2, 0.05) }

// "Outputs of the D1": at every level the smooth ramp stays on, compare value and period
// are what the ramp tables say, and the op-amp is on.
func TestD1V2Outputs(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(filepath.Dir(fwtest.Firmware(t, d1v2, false)), "src/hw/hank/noctigon-kr4/nofet/anduril.h"))
	if err != nil {
		t.Fatal(err)
	}
	regs := map[string][]float64{}
	for ch, name := range map[string]string{"reg.ocr1a": "PWM1_LEVELS", "reg.icr1": "PWM_TOPS"} {
		m := regexp.MustCompile(`#define ` + name + ` +([0-9,]+)`).FindSubmatch(src)
		if m == nil {
			t.Fatalf("no table %s", name)
		}
		for _, f := range strings.Split(string(m[1]), ",") {
			v, _ := strconv.ParseFloat(f, 64)
			regs[ch] = append(regs[ch], v)
		}
	}
	inBothOf(t, d1v2, func(t *testing.T, fw string) {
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
				if !bit(s["reg.portb"], 0) {
					t.Errorf("level %v at %d us: the op-amp is off", l.V, l.T)
				}
				seen[int(l.V)] = true
			}
		}
		if len(seen) < 115 {
			t.Errorf("only %d levels seen", len(seen))
		}
	})
}

// "Default start of the D1", turbo, "Battery current of the D1", "Low voltage on the D1".
// Thermal regulation is checked by the suite (plant-thermal).
func TestD1V2Plant(t *testing.T) {
	isolateAsil(t)
	p := plantOf(Up(t, "a", "--manual", "--target", d1v2))
	if p["light"] != "emisar-d1v2-nofet" || p["battery"] != "sony-vtc6" {
		t.Errorf("up plant: %v", p)
	}
	Down(t, "a")
	light, _, err := plant.Library{Root: fwtest.RepoRoot(t)}.Light(d1v2)
	if err != nil {
		t.Fatal(err)
	}
	want := 1000 * light.Channels[0].MaxA

	turbo := [][]string{{"step", "8s"}, {"press", "10H"}, {"step", "3s"}, {"press", "2C"}, {"step", "2s"}, {"press", "2C"}}
	last := func(ev []scenario.Line, ch string) float64 {
		s := series(ev, ch)
		return s[len(s)-1].V
	}
	ev := plantRun(t, "b", []string{"--target", d1v2}, cmds(turbo, [][]string{{"step", "2s"}}))
	if led, bat := last(ev, plant.ChILed), last(ev, plant.ChIBat); math.Abs(led-want) > 0.01*want || math.Abs(led-bat) > 1 {
		t.Errorf("turbo gives %v mA from %v mA on a full cell, want %v from the same", led, bat, want)
	}

	ev = plantRun(t, "c", []string{"--target", d1v2, "--soc", "0.03"}, cmds(turbo, [][]string{{"step", "3m"}}))
	seen := map[float64]bool{}
	for _, l := range series(ev, "dbg.level") {
		if l.T > 14*1000*ms {
			seen[l.V] = true
		}
	}
	if len(seen) < 5 || last(ev, "dbg.level") > 30 {
		t.Errorf("empty cell: %d levels on the way down, ends at %v; want several, low", len(seen), last(ev, "dbg.level"))
	}
}

// backend-comparison "D1 on the lock commit".
func TestD1V2Compare(t *testing.T) { emulatorsCompare(t, d1v2, 12) }
