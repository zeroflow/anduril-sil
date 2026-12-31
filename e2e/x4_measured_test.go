// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"bytes"
	"context"
	"encoding/csv"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// The tolerances of the comparison with a real X4 Stellar's turbo (design D5 of
// x4-thermal-led-fit).
const (
	lightTolPercent = 7.0
	headTolC        = 1.5
)

// plant-model "Repeatable check" (X4 Stellar), three recordings of 2026-12-26.
func TestX4TurboMeasured(t *testing.T) {
	for _, run := range []struct {
		name, csv, scenario string
		turbo               float64 // s, turbo starts in the recording
		dark                float64 // lx, light off
		// Seconds into turbo that set the factor between lux and lm. The first
		// run has no valid light before 5 s (a door moved), so its factor is
		// the mean over all points. The second has its start level.
		scaleAt []float64
		light   []float64 // compared, s into turbo
		// Known misses: the bench is beyond the limit here. It takes some
		// step-downs later than the light did in this run; the two recordings
		// differ by up to 10 % themselves there.
		misses []float64
		// The second run's surface reading is up to 2.7 C lower than the first
		// one's at the same current, which only the reading can explain. Its
		// rise above the room is compared with a free factor.
		room float64 // C, 0: compare the head absolutely
	}{
		{
			name: "run 1", csv: "x4-2026-12-26.csv", scenario: "x4-turbo.json", turbo: 40.8, dark: 0.49,
			light: []float64{7, 10, 30, 45, 60, 75, 90, 105, 120, 150, 180, 210, 240, 270, 300},
		},
		{
			name: "run 2", csv: "x4-2026-12-26-run2.csv", scenario: "x4-turbo-run2.json", turbo: 56.4, dark: 0.5,
			scaleAt: []float64{1, 2, 3},
			light:   []float64{5, 10, 30, 45, 60, 75, 90, 105, 120, 150, 180, 210, 240, 270, 285},
			misses:  []float64{75, 180, 210, 240},
			room:    24.5,
		},
		{ // recorded after the model was final; the room was not reported
			name: "run 3", csv: "x4-2026-12-26-run3.csv", scenario: "x4-turbo-run3.json", turbo: 59.845, dark: 0,
			scaleAt: []float64{1, 2, 3},
			light:   []float64{5, 10, 30, 45, 60, 75, 90, 105, 120, 150, 180, 210, 240, 270, 300},
		},
	} {
		t.Run(run.name, func(t *testing.T) {
			light, head := recording(t, filepath.Join(fwtest.RepoRoot(t), "docs/hardware-checks/data", run.csv), run.turbo, run.dark)
			bench := turboBench(t, x4, run.scenario)

			scaleAt := run.scaleAt
			if scaleAt == nil {
				scaleAt = run.light
			}
			scale := 0.0
			for _, s := range scaleAt {
				scale += math.Log(bench(plant.ChLumens, s)/light(s)) / float64(len(scaleAt))
			}
			for _, s := range run.light {
				d := 100 * (math.Exp(math.Log(bench(plant.ChLumens, s)/light(s))-scale) - 1)
				t.Logf("%3.0f s: light %+5.1f %%", s, d)
				if slices.Contains(run.misses, s) {
					if math.Abs(d) <= lightTolPercent {
						t.Errorf("light at %g s is within the limit again: remove it from the known misses", s)
					}
					continue
				}
				if !(math.Abs(d) <= lightTolPercent) {
					t.Errorf("light at %g s: bench is %+.1f %% off, want within %g %%", s, d, lightTolPercent)
				}
			}

			points := append([]float64{17}, run.light...)
			factor := 1.0
			if run.room != 0 {
				var bm, mm float64
				for _, s := range points {
					b, m := bench(plant.ChTHead, s)-run.room, head(s)-run.room
					bm, mm = bm+b*m, mm+m*m
				}
				factor = bm / mm
				t.Logf("head: factor %.3f on the measured rise", factor)
			}
			for _, s := range points {
				b, raw := bench(plant.ChTHead, s), head(s)
				m := run.room + factor*(raw-run.room)
				t.Logf("%3.0f s: head %.1f C, measured %.1f C (read %.1f C)", s, b, m, raw)
				if !(math.Abs(b-m) <= headTolC) {
					t.Errorf("head at %g s: bench %.1f C, measured %.1f C, want within %g C", s, b, m, headTolC)
				}
			}
		})
	}
}

// turboBench runs a scenario of docs/hardware-checks and returns its channels as
// functions of the seconds since the bench reached turbo.
func turboBench(t *testing.T, target, name string) func(ch string, s float64) float64 {
	t.Helper()
	return levelBench(t, target, name, 150, 0)
}

// levelBench is turboBench for the first time after from (us) that level is reached.
func levelBench(t *testing.T, target, name string, level float64, from int64) func(ch string, s float64) float64 {
	t.Helper()
	root := fwtest.RepoRoot(t)
	sc, err := scenario.Load(filepath.Join(root, "docs/hardware-checks", name))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := plant.Library{Root: root}.Resolve(target, sc.Plant.Choice())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := clock.WithTimeout(context.Background(), wall, 2*time.Minute)
	defer cancel()
	var buf bytes.Buffer
	if _, err := scenario.Run(ctx, fwtest.Firmware(t, target, false), sc, &buf, scenario.Options{Plant: cfg}); err != nil {
		t.Fatal(err)
	}
	ev, err := scenario.ReadTrace(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range ev {
		if l.Ch == "dbg.level" && l.V == level && l.T >= from {
			return func(ch string, s float64) float64 { return at(ev, ch, l.T+int64(s*1e6), math.NaN()) }
		}
	}
	t.Fatalf("the bench never reached level %g", level)
	return nil
}

// recording reads the light (lx above dark) and the head temperature (C) of a
// luxlog CSV as functions of the seconds since turbo started: the last value
// at that time.
func recording(t *testing.T, path string, turbo, dark float64) (light, head func(s float64) float64) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	column := func(i int, offset float64) func(float64) float64 {
		return func(s float64) float64 {
			v := math.NaN()
			for _, r := range rows[1:] {
				ts, err := strconv.ParseFloat(r[0], 64)
				if err != nil {
					t.Fatal(err)
				}
				if ts > turbo+s {
					break
				}
				if r[i] == "" { // a marker has no light, the first row no temperature
					continue
				}
				if v, err = strconv.ParseFloat(r[i], 64); err != nil {
					t.Fatal(err)
				}
			}
			return v - offset
		}
	}
	return column(1, dark), column(2, 0)
}
