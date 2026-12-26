// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"bytes"
	"context"
	"encoding/csv"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// The recording of a real X4 Stellar's turbo (2026-12-26), and the tolerances
// of the comparison (design D5 of x4-thermal-led-fit).
const (
	measuredCSV   = "docs/hardware-checks/data/x4-2026-12-26.csv"
	measuredTurbo = 40.8 // s, turbo starts in the recording
	measuredDark  = 0.49 // lx, light off
	// The light is compared from here on, with a free scale: before it the
	// maintainer was still in the room and moved a white door.
	lightFrom = 26

	lightTolPercent = 7.0
	headTolC        = 1.5
)

// plant-model "Repeatable check" (X4 Stellar).
func TestX4TurboMeasured(t *testing.T) {
	root := fwtest.RepoRoot(t)
	light, head := recording(t, filepath.Join(root, measuredCSV))

	sc, err := scenario.Load(filepath.Join(root, "docs/hardware-checks/x4-turbo.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := plant.Library{Root: root}.Resolve(x4, sc.Plant.Choice())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := clock.WithTimeout(context.Background(), wall, 2*time.Minute)
	defer cancel()
	var buf bytes.Buffer
	if _, err := scenario.Run(ctx, fwtest.Firmware(t, x4, false), sc, &buf, scenario.Options{Plant: cfg}); err != nil {
		t.Fatal(err)
	}
	ev, err := scenario.ReadTrace(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	turbo := int64(-1)
	for _, l := range ev {
		if l.Ch == "dbg.level" && l.V == 150 {
			turbo = l.T
			break
		}
	}
	if turbo < 0 {
		t.Fatal("the bench never reached level 150")
	}
	bench := func(ch string, s float64) float64 { return at(ev, ch, turbo+int64(s*1e6), math.NaN()) }

	// one factor between lux and lm: the mean ratio over all points
	points := []float64{30, 45, 60, 75, 90, 105, 120, 150, 180, 210, 240, 270, 300}
	scale := 0.0
	for _, s := range points {
		if s < lightFrom {
			t.Fatalf("%g s lies in the disturbed part", s)
		}
		scale += math.Log(bench(plant.ChLumens, s)/light(s)) / float64(len(points))
	}
	for _, s := range points {
		d := 100 * (math.Exp(math.Log(bench(plant.ChLumens, s)/light(s))-scale) - 1)
		t.Logf("%3.0f s: light %+5.1f %%", s, d)
		if !(math.Abs(d) <= lightTolPercent) {
			t.Errorf("light at %g s: bench is %+.1f %% off, want within %g %%", s, d, lightTolPercent)
		}
	}
	for _, s := range append([]float64{5, 10, 17}, points...) {
		b, m := bench(plant.ChTHead, s), head(s)
		t.Logf("%3.0f s: head %.1f C, measured %.1f C", s, b, m)
		if !(math.Abs(b-m) <= headTolC) {
			t.Errorf("head at %g s: bench %.1f C, measured %.1f C, want within %g C", s, b, m, headTolC)
		}
	}
}

// recording reads the light (lx above dark) and the head temperature (C) of a
// luxlog CSV as functions of the seconds since turbo started: the last value
// at that time.
func recording(t *testing.T, path string) (light, head func(s float64) float64) {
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
				if ts > measuredTurbo+s {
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
	return column(1, measuredDark), column(2, 0)
}
