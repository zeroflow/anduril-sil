// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// The boost driver 0273 (change p11-noctigon-dm11-boost): its unmodified AVR image in
// both emulators. 16-bit arithmetic is a property of chip and compiler: TestD4KInt16Canary.

const dm11b = "hank/noctigon-dm11/boost"

// The unmodified image, model 0273, the same in both emulators; host-firmware-build
// "Variant without its own MCU file".
func TestDM11BImage(t *testing.T) {
	emulatedImage(t, dm11b)
	log, _ := os.ReadFile(filepath.Join(filepath.Dir(fwtest.Firmware(t, dm11b, false)), "avr-build.log"))
	if !strings.Contains(string(log), "anduril 0273.") {
		t.Errorf("the build is not model 0273:\n%s", log)
	}
}

func TestDM11BClick(t *testing.T) {
	inBothOf(t, dm11b, func(t *testing.T, fw string) { emulatedClick(t, fw, "pwm.main", "") })
}

func TestDM11BInstance(t *testing.T) { emulatedInstance(t, dm11b, "pwm.main") }

// "Battery and temperature on the 0273".
func TestDM11BReadings(t *testing.T) { sameReadings(t, dm11b, 0.05) }

// "Mean over a held level": the average of the dithered register is the reported level.
func TestDM11BDither(t *testing.T) {
	inBothOf(t, dm11b, func(t *testing.T, fw string) {
		const from, to = 9000 * ms, 11000 * ms
		seen := map[int]bool{}
		for _, hold := range [][]int64{{1250}, {1900}, {60, 120, 60, 1000, 60, 120, 60}} { // the last one: turbo
			r := exe(t, fw, presses(11000, 1500, advanced(hold...)...), scenario.Options{Args: []string{"--raw-pwm"}})
			level := int(r.state(from)["dbg.level"])
			want, got := mean(r, "pwm.main", from, to), 128*mean(r, "reg.ocr1a", from, to)
			t.Logf("level %d: pwm.main %.1f, OCR1A * 128 averages %.1f", level, want, got)
			if want == 0 || math.Abs(got-want) > max(1, 0.001*want) {
				t.Errorf("level %d: OCR1A * 128 averages %.1f, pwm.main says %.1f", level, got, want)
			}
			seen[level] = true
		}
		if !seen[30] || !seen[70] || !seen[150] {
			t.Errorf("levels %v, want 30, 70 and 150", seen)
		}
	})
}

// "Default start of the 0273", turbo, "Input current rises as the cell sags", "Low
// voltage on the 0273". Thermal regulation is checked by the suite (plant-thermal).
func TestDM11BPlant(t *testing.T) {
	isolateAsil(t)
	p := plantOf(Up(t, "a", "--manual", "--target", dm11b))
	if p["light"] != "noctigon-dm11-boost" || p["battery"] != "sony-vtc6" {
		t.Errorf("up plant: %v", p)
	}
	Down(t, "a")

	turbo := [][]string{{"step", "8s"}, {"press", "10H"}, {"step", "3s"}, {"press", "2C"}, {"step", "2s"}, {"press", "2C"}}
	last := func(ev []scenario.Line, ch string) float64 {
		s := series(ev, ch)
		return s[len(s)-1].V
	}
	full := plantRun(t, "b", []string{"--target", dm11b}, cmds(turbo, [][]string{{"step", "2s"}}))
	half := plantRun(t, "c", []string{"--target", dm11b, "--soc", "0.4"}, cmds(turbo, [][]string{{"step", "2s"}}))
	if a, b := last(full, plant.ChILed), last(half, plant.ChILed); math.Abs(a-2000) > 20 || a != b {
		t.Errorf("turbo gives %v mA on a full cell and %v mA at 40 %%, want 2000 on both", a, b)
	}
	if a, b := last(full, plant.ChIBat), last(half, plant.ChIBat); b < 1.03*a {
		t.Errorf("turbo takes %v mA from a full cell and %v mA at 40 %%, want more", a, b)
	}

	ev := plantRun(t, "d", []string{"--target", dm11b, "--soc", "0.03"}, cmds(turbo, [][]string{{"step", "3m"}}))
	level := series(ev, "dbg.level")
	seen := map[float64]bool{}
	for _, l := range level {
		if l.T > 14*1000*ms {
			seen[l.V] = true
		}
	}
	if len(seen) < 5 || last(ev, "dbg.level") > 30 {
		t.Errorf("empty cell: %d levels on the way down, ends at %v; want several, low", len(seen), last(ev, "dbg.level"))
	}
}

// backend-comparison "0273 on the lock commit".
func TestDM11BCompare(t *testing.T) { emulatorsCompare(t, dm11b, 12) }
