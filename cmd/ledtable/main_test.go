// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// Every LED model that comes from a datasheet or a test for all lights follows from its raw points, to the letter.
func TestTablesFollowFromTheirPoints(t *testing.T) {
	root := fwtest.RepoRoot(t)
	leds, err := plant.Library{Root: root}.LEDs()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, m := range leds {
		if len(m.OnlyFor) > 0 {
			continue // fitted to a light
		}
		n++
		text, err := os.ReadFile(filepath.Join(root, plant.DirLEDs, "raw", m.ID+".toml"))
		if err != nil {
			t.Errorf("%s: no raw points: %v", m.ID, err)
			continue
		}
		want, err := compute(m.ID, text)
		if err != nil {
			t.Errorf("%s: %v", m.ID, err)
			continue
		}
		if got, err := os.ReadFile(filepath.Join(root, plant.DirLEDs, m.ID+".toml")); err != nil || string(got) != string(want) {
			t.Errorf("%s: the table is not that of its raw points; run go run ./cmd/ledtable (%v)", m.ID, err)
		}
	}
	files, _ := filepath.Glob(filepath.Join(root, plant.DirLEDs, "raw", "*.toml"))
	if n == 0 || len(files) != n {
		t.Errorf("%d LED models for all lights and %d raw files", n, len(files))
	}
}

const rawLED = `schema = 1
name = "N"
type = "T"
voltage_v = 3
rated_a = 1
source = "s"
lm_per_w = 300
flux_drop_per_k = 0.002
[datasheet]
document = "D"
url = "u"
tj_c = 85
rth_k_per_w = 0
i_a = [0.5, 1.0]
vf_v = [-0.2, 0.0]
vf_offset_v = 2.9
flux = [0.6, 1.0]
flux_lm = 300
temp_c = [25, 85]
vf_shift_v = [0.1, 0.0]
flux_share = [1.1, 1.0]
[test]
document = "T"
url = "u"
i_a = [0.5, 1.5, 2.0]
vf_v = [2.8, 3.2, 3.3]
flux_lm = [100, 300, 380]
`

// Without thermal resistance the junction is at 25 C; the test is joined at 1 A, where it has 3.0 V and 200 lm.
func TestTable(t *testing.T) {
	out, err := compute("x", []byte(rawLED))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"i_a = [0.0, 0.001, 0.5, 1.0, 1.5, 2.0]",
		"vf_v = [2.35, 2.45, 2.8, 3.0, 3.2, 3.3]",
		"flux_lm = [0.0, 0.4, 198.0, 330.0, 495.0, 627.0]",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("no %s in\n%s", want, out)
		}
	}
	for _, bad := range [][2]string{{"schema = 1", "schema = 2"}, {"i_a = [0.5, 1.0]", "i_a = [0.5]"}, {"i_a = [0.5, 1.5, 2.0]", "i_a = [0.5]"}, {`name = "N"`, `nam = "N"`}} {
		if _, err := compute("x", []byte(strings.Replace(rawLED, bad[0], bad[1], 1))); err == nil {
			t.Errorf("%s is accepted", bad[1])
		}
	}
}

// A warm junction takes less voltage and gives less light: 2 K/W times the power that is not light.
func TestHeat(t *testing.T) {
	d := datasht{TjC: 25, RthKPerW: 2, IA: []float64{1}, VfV: []float64{3}, Flux: []float64{1}, FluxLm: 300,
		TempC: []float64{25, 125}, VfShiftV: []float64{0, -0.2}, FluxShare: []float64{1, 0.8}}
	vf, flux := d.head25(300)
	dt := 2 * (vf[0] - flux[0]/300)
	if math.Abs(vf[0]-(3-0.002*dt)) > 1e-9 || math.Abs(flux[0]-300*(1-0.002*dt)) > 1e-9 || dt < 3.9 || dt > 4.1 {
		t.Errorf("%g V and %g lm, %g K above the head", vf[0], flux[0], dt)
	}
}
