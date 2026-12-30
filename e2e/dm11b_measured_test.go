// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// plant-model "Repeatable check of the 0273": turbo and ramp ceiling of a real light on
// 2026-12-30, both part of the fit. Limits: the X4's. Turbo run 2, which the fit has not
// seen, joins after its comparison with the frozen prediction.
func TestDM11BMeasured(t *testing.T) {
	fwtest.Firmware(t, dm11b, false) // built once, before the parallel runs
	for _, run := range []struct {
		name, csv, scenario string
		start               float64 // s, the level is reached in the recording
		level               float64
		from                int64 // us, in the scenario: skips the false start
		last                float64
		// Known misses of the head, s after the start; the light has none. Reasons
		// (docs/hardware-checks/dm11b.md): the real head gets warmer after a start in
		// turbo, and cools sooner late at the ceiling. Its heat seems to grow faster than
		// the current; the source of that is not known.
		head []float64
		rms  [2]float64 // light in points, head in C, over the run
	}{
		{
			name: "turbo run 1", csv: "dm11b-2026-12-30-turbo-run1.csv", scenario: "dm11b-turbo-run1.json",
			start: 25.4, level: 150, last: 540,
			head: []float64{60, 75, 90, 105, 120, 150, 180, 210, 240},
			rms:  [2]float64{2.5, 2.2},
		},
		{
			name: "ceiling run 1", csv: "dm11b-2026-12-30-ceiling-run1.csv", scenario: "dm11b-ceiling-run1.json",
			start: 37.8, level: 130, from: 25_000 * ms, last: 420,
			head: []float64{420},
			rms:  [2]float64{2.5, 1.5},
		},
	} {
		t.Run(run.name, func(t *testing.T) {
			t.Parallel()
			lux, head := recording(t, filepath.Join(fwtest.RepoRoot(t), "docs/hardware-checks/data", run.csv), run.start, 0)
			bench := levelBench(t, dm11b, run.scenario, run.level, run.from)

			scale := 0.0
			for _, s := range []float64{1, 2, 3} {
				scale += math.Log(bench(plant.ChLumens, s)/lux(s)) / 3
			}
			check := func(what string, s, off, limit float64, misses []float64) {
				t.Logf("%3.0f s: %s %+5.1f", s, what, off)
				switch miss := slices.Contains(misses, s); {
				case miss && math.Abs(off) <= limit:
					t.Errorf("%s at %g s is within the limit again: remove it from the known misses", what, s)
				case !miss && !(math.Abs(off) <= limit):
					t.Errorf("%s at %g s: bench is %+.1f off, want within %g", what, s, off, limit)
				}
			}
			for _, s := range []float64{5, 10, 15, 20, 30, 45, 60, 75, 90, 105, 120, 150, 180, 210, 240, 270, 300, 360, 420, 480, 540} {
				if s > run.last {
					break
				}
				check("light, %,", s, 100*(math.Exp(math.Log(bench(plant.ChLumens, s)/lux(s))-scale)-1), lightTolPercent, nil)
				check("head, C,", s, bench(plant.ChTHead, s)-head(s), headTolC, run.head)
			}
			var l2, h2, n float64
			for s := 1.0; s <= run.last; s++ {
				l := 100 * (bench(plant.ChLumens, s)/bench(plant.ChLumens, 1) - lux(s)/lux(1))
				h := bench(plant.ChTHead, s) - head(s)
				l2, h2, n = l2+l*l, h2+h*h, n+1
			}
			l, h := math.Sqrt(l2/n), math.Sqrt(h2/n)
			t.Logf("rms from 1 to %g s: light %.1f points, head %.1f C", run.last, l, h)
			if !(l <= run.rms[0] && h <= run.rms[1]) {
				t.Errorf("light %.1f points and head %.1f C rms, want at most %g and %g", l, h, run.rms[0], run.rms[1])
			}
		})
	}
}
