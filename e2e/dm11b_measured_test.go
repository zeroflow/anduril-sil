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
// 2026-12-30. Limits: the X4's. Run 1 and the ceiling are part of the fit. Turbo run 2 was
// compared only after the model and its prediction were committed; it repeats run 1.
func TestDM11BMeasured(t *testing.T) {
	fwtest.Firmware(t, dm11b, false) // built once, before the parallel runs
	for _, run := range []struct {
		name, csv, scenario string
		start               float64 // s, the level is reached in the recording
		level               float64
		from                int64 // us, in the scenario: skips the false start
		last                float64
		// Known misses of the head, s after the start; the light has none. Reasons
		// (docs/hardware-checks/dm11b.md): in run 1 the real head got up to 3 C warmer from
		// 1 to 4 min, of which about half is scatter, as run 2 shows; the rest is
		// not known. Late in run 2 and at the ceiling the real head cools sooner, the heat
		// paths being simplified.
		head []float64
		rms  [2]float64 // light in points, head in C, over the run
		// the criteria written down before the run was seen
		frozen bool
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
		{
			name: "turbo run 2", csv: "dm11b-2026-12-30-turbo-run2.csv", scenario: "dm11b-turbo-run2.json",
			start: 136.3, level: 150, last: 570,
			head:   []float64{360, 420, 480, 540},
			rms:    [2]float64{3.5, 2.5}, // criterion 5
			frozen: true,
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
			if run.frozen {
				dm11bCriteria(t, "real light", lux, head)
				dm11bCriteria(t, "bench", func(s float64) float64 { return bench(plant.ChLumens, s) },
					func(s float64) float64 { return bench(plant.ChTHead, s) })
			}
		})
	}
}

// dm11bCriteria checks criteria 1 to 4 of the prediction for turbo run 2, every second.
func dm11bCriteria(t *testing.T, who string, light, head func(s float64) float64) {
	t.Helper()
	pct := func(s float64) float64 { return 100 * light(s) / light(1) }
	drop := 1.0
	for drop < 60 && pct(drop) >= 90 {
		drop++
	}
	if drop < 13 || drop > 25 {
		t.Errorf("%s, criterion 1: light below 90 %% after %g s, want 13 to 25 s", who, drop)
	}
	low, rise := math.Inf(1), 0.0
	for s := 30.0; s <= 570; s++ {
		p := pct(s)
		low = min(low, p)
		rise = max(rise, p-low)
	}
	if rise > 4 {
		t.Errorf("%s, criterion 2: light rises by %.1f points, want at most 4", who, rise)
	}
	for _, c := range [][3]float64{{60, 64, 80}, {120, 50, 63}, {300, 34, 46}, {540, 24, 35}} {
		if p := pct(c[0]); p < c[1] || p > c[2] {
			t.Errorf("%s, criterion 3: light %.1f %% at %g s, want %g to %g %%", who, p, c[0], c[1], c[2])
		}
	}
	peak, at := 0.0, 0.0
	for s := 1.0; s <= 570; s++ {
		if h := head(s); h > peak {
			peak, at = h, s
		}
	}
	if peak < 56 || peak > 62 || at < 150 || at > 400 || peak-head(560) < 1 {
		t.Errorf("%s, criterion 4: head peaks at %.1f C after %g s and is at %.1f C at 560 s; want 56 to 62 C, 150 to 400 s, 1 C less", who, peak, at, head(560))
	}
	t.Logf("%s: below 90 %% at %g s, rises by %.1f points, head %.1f C at %g s, %.1f C at 560 s", who, drop, rise, peak, at, head(560))
}
