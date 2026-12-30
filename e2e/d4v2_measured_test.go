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

// plant-model "Repeatable check of the D4v2" and "Frozen prediction": turbo of a real
// D4v2 on 2026-12-29. Run 2 is part of the fit. Run 3 was compared only after the model
// and its prediction were committed; it repeats run 2's conditions. Limits: the X4's.
func TestD4V2TurboMeasured(t *testing.T) {
	fwtest.Firmware(t, d4v2, false) // built once, before the parallel runs
	points := []float64{5, 10, 15, 20, 30, 45, 60, 75, 90, 105, 120, 150, 180, 210, 240, 270, 300, 360, 420}
	for _, run := range []struct {
		name, csv, scenario string
		turbo               float64 // s, turbo starts in the recording
		// Known misses, s into turbo. Causes (docs/hardware-checks/d4v2.md):
		// light at 15 and 20 s, the bench steps down 2 to 3 s early; from 30 to 60 s
		// its undershoot has another depth; later it stands one or two levels lower or
		// higher, a level being 6 to 9 % of light there. Head: too warm at the first
		// peak and from about 7 min on, the heat paths being simplified.
		light, head []float64
		frozen      bool // the criteria written down before the run was seen
	}{
		{
			name: "run 2", csv: "d4v2-2026-12-29-turbo-run2.csv", scenario: "d4v2-turbo-run2-fit.json", turbo: 26.0,
			light: []float64{15, 20, 30, 45, 105, 120, 150, 180, 210, 240, 420},
			head:  []float64{5, 10, 15, 45, 420},
		},
		{
			name: "run 3", csv: "d4v2-2026-12-29-turbo-run3.csv", scenario: "d4v2-turbo-run3.json", turbo: 42.6,
			light:  []float64{30, 45, 60, 240, 270, 300, 420},
			head:   []float64{15, 20, 30, 420},
			frozen: true,
		},
	} {
		t.Run(run.name, func(t *testing.T) {
			t.Parallel()
			lux, head := recording(t, filepath.Join(fwtest.RepoRoot(t), "docs/hardware-checks/data", run.csv), run.turbo, 0)
			bench := turboBench(t, d4v2, run.scenario)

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
			for _, s := range points {
				check("light, %,", s, 100*(math.Exp(math.Log(bench(plant.ChLumens, s)/lux(s))-scale)-1), lightTolPercent, run.light)
				check("head, C,", s, bench(plant.ChTHead, s)-head(s), headTolC, run.head)
			}
			if run.frozen {
				frozenCriteria(t, "real light", lux, head)
				frozenCriteria(t, "bench", func(s float64) float64 { return bench(plant.ChLumens, s) },
					func(s float64) float64 { return bench(plant.ChTHead, s) })
				var l2, h2, n float64
				for s := 1.0; s <= 440; s++ {
					l := 100 * (bench(plant.ChLumens, s)/bench(plant.ChLumens, 1) - lux(s)/lux(1))
					h := bench(plant.ChTHead, s) - head(s)
					l2, h2, n = l2+l*l, h2+h*h, n+1
				}
				l, h := math.Sqrt(l2/n), math.Sqrt(h2/n)
				t.Logf("rms from 1 to 440 s: light %.1f points, head %.1f C", l, h)
				if !(l <= 5 && h <= 2.5) {
					t.Errorf("criterion 5: light %.1f points and head %.1f C rms, want at most 5 and 2.5", l, h)
				}
			}
		})
	}
}

// frozenCriteria checks criteria 1 to 4 of the prediction for run 3.
func frozenCriteria(t *testing.T, who string, light, head func(s float64) float64) {
	t.Helper()
	pct := func(s float64) float64 { return 100 * light(s) / light(1) }
	drop := 2.0
	for drop < 60 && pct(drop) >= 90 {
		drop += 0.25
	}
	if drop < 8.5 || drop > 14 {
		t.Errorf("%s, criterion 1: light at 90 %% after %g s, want 8.5 to 14 s", who, drop)
	}
	low, high := math.Inf(1), 0.0
	for s := 25.0; s <= 50; s++ {
		low, high = min(low, pct(s)), max(high, pct(s))
	}
	if high >= 20 || pct(120) <= low {
		t.Errorf("%s, criterion 2: light %.1f to %.1f %% from 25 to 50 s, %.1f %% at 2 min; want an undershoot below 20 %%", who, low, high, pct(120))
	}
	peak, at, cool := 0.0, 0.0, math.Inf(1)
	for s := 10.0; s <= 40; s++ {
		if head(s) > peak {
			peak, at = head(s), s
		}
	}
	for s := at; s <= 110; s++ {
		cool = min(cool, head(s))
	}
	if peak-cool < 3 {
		t.Errorf("%s, criterion 3: the head cools by %.1f C after its peak, want at least 3 C", who, peak-cool)
	}
	for s := 120.0; s <= 300; s++ {
		if p := pct(s); p < 11 || p > 21 {
			t.Errorf("%s, criterion 4: light %.1f %% at %g s, want 11 to 21 %%", who, p, s)
			break
		}
	}
	t.Logf("%s: 90 %% at %g s, %.1f to %.1f %% from 25 to 50 s, head %.1f C at %g s, then down to %.1f C", who, drop, low, high, peak, at, cool)
}
