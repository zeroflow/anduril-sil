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

// plant-model "Repeatable check of the D1": turbo and ramp ceiling of a real light on
// 2026-12-31 and 2027-01-01. Limits: the X4's. Turbo run 4 was compared only after the model and its
// prediction were committed; the other three are part of the fit. Turbo run 1 is not here: it
// started right after water cooling, with a cell nobody knows (docs/hardware-checks/d1v2.md).
func TestD1V2Measured(t *testing.T) {
	fwtest.Firmware(t, d1v2, false) // built once, before the parallel runs
	for _, run := range []struct {
		name, csv, scenario string
		start, dark         float64 // s, the level is reached in the recording; lx without the light
		level               float64
		last                float64
		// Known misses, s after the start. Reasons (docs/hardware-checks/d1v2.md): the light
		// falls to less than half in 20 to 40 s, so some seconds early or late are many percent; and
		// the levels at which the firmware settles follow from half degrees of the sensor. The head in
		// runs 2 and 4 was up to 3 C warmer than in run 3, which weighs most in the fit; why is not known.
		light, head []float64
		rms         [2]float64 // light in points, head in C, over the run
		// Times at which the real light misses criterion 2 of the prediction for run 4
		missed []float64
	}{
		{
			name: "ceiling run 1", csv: "d1v2-2026-12-31-ceiling-run1.csv", scenario: "d1v2-ceiling-run1.json",
			start: 19.7, dark: 4.2, level: 130, last: 540,
			light: []float64{270, 480}, head: []float64{75},
			rms: [2]float64{2.5, 1.5},
		},
		{
			name: "turbo run 2", csv: "d1v2-2026-12-31-turbo-run2.csv", scenario: "d1v2-turbo-run2.json",
			start: 94.4, dark: 5.2, level: 150, last: 540,
			light: []float64{20, 30, 45, 60, 75, 90, 360, 540},
			head:  []float64{15, 20, 30, 45, 60, 75, 90, 105, 120, 150, 180, 210, 240},
			rms:   [2]float64{3.5, 2.5},
		},
		{
			name: "turbo run 3", csv: "d1v2-2026-12-31-turbo-run3.csv", scenario: "d1v2-turbo-run3.json",
			start: 50.0, dark: 0.49, level: 150, last: 540,
			light: []float64{15, 20, 45, 240, 300, 360}, head: []float64{45, 60, 480, 540},
			rms: [2]float64{3.5, 2.5},
		},
		{
			name: "turbo run 4", csv: "d1v2-2027-01-01-turbo-run4.csv", scenario: "d1v2-turbo-run4-measured.json",
			start: 93.0, dark: 5.2, level: 150, last: 540,
			light:  []float64{15, 20, 45, 60, 75, 210, 240, 270, 300, 480, 540},
			head:   []float64{15, 20, 30, 45, 60, 75, 90, 105, 120, 150, 210, 240, 270, 300, 360, 420},
			rms:    [2]float64{4.5, 2.5}, // criterion 4
			missed: []float64{60},        // 48.0 %, allowed are 47 %; accepted by the owner
		},
	} {
		t.Run(run.name, func(t *testing.T) {
			t.Parallel()
			lux, head := recording(t, filepath.Join(fwtest.RepoRoot(t), "docs/hardware-checks/data", run.csv), run.start, run.dark)
			bench := levelBench(t, d1v2, run.scenario, run.level, 0)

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
				check("light, %,", s, 100*(math.Exp(math.Log(bench(plant.ChLumens, s)/lux(s))-scale)-1), lightTolPercent, run.light)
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
			if run.level == 150 {
				d1v2Criteria(t, "real light", lux, head, run.missed)
			}
		})
	}
}

// The prediction for turbo run 4, written down before that run: the bench meets its criteria.
func TestD1V2Prediction(t *testing.T) {
	bench := levelBench(t, d1v2, "d1v2-turbo-run4.json", 150, 0)
	d1v2Criteria(t, "bench", func(s float64) float64 { return bench(plant.ChLumens, s) },
		func(s float64) float64 { return bench(plant.ChTHead, s) }, nil)
}

// d1v2Criteria checks criteria 1 to 3 of the prediction for turbo run 4, every second. At the times in
// missed the light is known to be outside criterion 2, and has to be.
func d1v2Criteria(t *testing.T, who string, light, head func(s float64) float64, missed []float64) {
	t.Helper()
	pct := func(s float64) float64 { return 100 * light(s) / light(1) }
	drop := 1.0
	for drop < 120 && pct(drop) >= 90 {
		drop++
	}
	if drop < 10 || drop > 26 {
		t.Errorf("%s, criterion 1: light below 90 %% after %g s, want 10 to 26 s", who, drop)
	}
	for _, c := range [][3]float64{{30, 64, 85}, {60, 32, 47}, {120, 31, 43}, {300, 21, 33}, {480, 19, 29}} {
		p := pct(c[0])
		out := p < c[1] || p > c[2]
		switch known := slices.Contains(missed, c[0]); {
		case known && !out:
			t.Errorf("%s, criterion 2: light %.1f %% at %g s is allowed again: remove it from the known misses", who, p, c[0])
		case known:
			t.Logf("%s, criterion 2: light %.1f %% at %g s, known miss of %g to %g %%", who, p, c[0], c[1], c[2])
		case out:
			t.Errorf("%s, criterion 2: light %.1f %% at %g s, want %g to %g %%", who, p, c[0], c[1], c[2])
		}
	}
	peak := 0.0
	for s := 1.0; s <= 540; s++ {
		peak = max(peak, head(s))
	}
	if h := head(60); h < 39 || h > 46 || peak < 45.5 || peak > 51.5 {
		t.Errorf("%s, criterion 3: head %.1f C at 60 s and %.1f C at most, want 39 to 46 and 45.5 to 51.5 C", who, h, peak)
	}
	t.Logf("%s: below 90 %% at %g s, light %.0f %% at 30 s, %.0f %% at 60 s, %.0f %% at 300 s, head %.1f C at 60 s, %.1f C at most",
		who, drop, pct(30), pct(60), pct(300), head(60), peak)
}
