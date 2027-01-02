// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

const testLight = `schema = 1
target = "test/light"
tier = "estimated"
driver = "dac-ranges"
source = "test"

[dac]
data_ch = "reg.dac0_data"
shift = 6
bits = 10
vref_ch = "reg.vref_dac0ref"
vref_mask = 0x07
vref_v = { "0" = 1.024, "3" = 2.5 }
scale = 0.0196

[enable]
boost = { ch = "reg.porta_out", bit = 6, level = 1 }
in_nfet = { ch = "reg.portd_out", bit = 4, level = 0 }

[[ranges]]
when = { ch = "reg.portd_out", bit = 5, level = 1 }
rsense_ohm = 0.0245

[[ranges]]
rsense_ohm = 3.3

[boost]
efficiency = 0.85
i_in_max_a = 6.0
vin_min_v = 0.9
vin_hiccup_v = 0.8

[led]
model = "test-led"
series = 3

[thermal]
c_head_j_per_k = 30.0
c_driver_j_per_k = 5.0
k_head_driver_w_per_k = 1.0
k_driver_ambient_w_per_k = 0.2

[battery]
default = "test-cell"
form_factors = ["AA", "14500"]
`

const testLED = `schema = 1
maker = "Test"
type = "T"
voltage_v = 3
flux_at = "led"
rated_a = 1.5
source = "test"
i_a = [0.0, 0.5, 1.0, 2.0]
vf_v = [2.5, 2.8, 2.95, 3.15]
flux_lm = [0.0, 100.0, 180.0, 300.0]
lm_per_w = 300.0

[[sources]]
kind = "datasheet"
document = "DS"
url = "https://example.com/ds"
from_a = 0
to_a = 1.0

[[sources]]
kind = "test"
document = "T"
url = "https://example.com/t"
from_a = 1.0
to_a = 2.0
`

const testCell = `schema = 1
source = "test"
form_factor = "14500"
capacity_ah = 0.8
soc = [0.0, 0.1, 0.5, 1.0]
ocv_v = [3.0, 3.4, 3.7, 4.2]
ri_ohm = 0.1
rc_r_ohm = 0.03
rc_tau_s = 20.0
`

// testRepo writes a model library with the test light, LED and cell plus
// extra files (path relative to the root -> content).
func testRepo(t *testing.T, extra map[string]string) Library {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"plant/lights/test-light.toml":   testLight,
		"plant/leds/test-led.toml":       testLED,
		"plant/batteries/test-cell.toml": testCell,
	}
	for k, v := range extra {
		files[k] = v
	}
	for rel, content := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Library{Root: root}
}

func code(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func full() Choice { return Choice{SOC: 1, Ambient: 25} }

func TestResolve(t *testing.T) {
	lib := testRepo(t, nil)
	cfg, found, err := lib.Resolve("test/light", full())
	if err != nil || !found {
		t.Fatalf("Resolve = %v, %v", found, err)
	}
	if cfg.Light.ID != "test-light" || cfg.LED.ID != "test-led" || cfg.Battery.ID != "test-cell" {
		t.Errorf("ids = %s %s %s", cfg.Light.ID, cfg.LED.ID, cfg.Battery.ID)
	}
	if cfg.Light.DAC.VrefMask != 7 || cfg.Light.DAC.VrefV["3"] != 2.5 || len(cfg.Light.Ranges) != 2 || cfg.Light.Ranges[1].When != nil {
		t.Errorf("light decoded as %+v", cfg.Light)
	}
	if got := cfg.Battery.OCV(0.3); got < 3.54 || got > 3.56 {
		t.Errorf("OCV(0.3) = %g, want 3.55", got)
	}
}

func TestNoLightModel(t *testing.T) {
	lib := testRepo(t, nil)
	_, found, err := lib.Resolve("fake", full())
	if err != nil || found {
		t.Fatalf("Resolve(fake) = %v, %v; want not found", found, err)
	}
	if code(NoLightModel("fake")) != "no_light_model" {
		t.Error("NoLightModel code")
	}
	// no plant directory at all
	if _, found, err := (Library{Root: t.TempDir()}).Resolve("test/light", full()); err != nil || found {
		t.Errorf("empty repo: %v, %v", found, err)
	}
}

func TestUnknownModel(t *testing.T) {
	lib := testRepo(t, map[string]string{"plant/batteries/nimh-aa.toml": strings.Replace(testCell, "14500", "AA", 1)})
	for _, id := range []string{"nimh", "../lights/test-light", "Nimh-AA"} {
		_, _, err := lib.Resolve("test/light", Choice{Battery: id, SOC: 1, Ambient: 25})
		if code(err) != "unknown_model" {
			t.Fatalf("battery %q: %v, want unknown_model", id, err)
		}
		cands, _ := apperr.AsError(err).Detail["candidates"].([]string)
		if !slices.Contains(cands, "nimh-aa") || !slices.Contains(cands, "test-cell") {
			t.Errorf("candidates = %v", cands)
		}
	}
	lib = testRepo(t, map[string]string{"plant/lights/test-light.toml": strings.Replace(testLight, `"test-led"`, `"nope"`, 1)})
	if _, _, err := lib.Resolve("test/light", full()); code(err) != "unknown_model" {
		t.Errorf("missing LED: %v, want unknown_model", err)
	}
}

func TestBatteryIncompatible(t *testing.T) {
	lib := testRepo(t, map[string]string{"plant/batteries/big.toml": strings.Replace(testCell, "14500", "21700", 1)})
	_, _, err := lib.Resolve("test/light", Choice{Battery: "big", SOC: 1, Ambient: 25})
	if code(err) != "battery_incompatible" {
		t.Fatalf("err = %v, want battery_incompatible", err)
	}
	d := apperr.AsError(err).Detail
	if d["form_factor"] != "21700" || !slices.Equal(d["accepted"].([]string), []string{"AA", "14500"}) {
		t.Errorf("detail = %v", d)
	}
}

func TestChoiceRanges(t *testing.T) {
	lib := testRepo(t, nil)
	for _, ch := range []Choice{{SOC: 1.5, Ambient: 25}, {SOC: -0.1, Ambient: 25}, {SOC: 1, Ambient: 61}, {SOC: 1, Ambient: -41}} {
		if _, _, err := lib.Resolve("test/light", ch); code(err) != "value_out_of_range" {
			t.Errorf("%+v: %v, want value_out_of_range", ch, err)
		}
	}
}

func TestInvalidModels(t *testing.T) {
	cases := []struct {
		name, file, from, to, param string
	}{
		{"soc not increasing", "plant/batteries/test-cell.toml", "soc = [0.0, 0.1, 0.5, 1.0]", "soc = [0.0, 0.5, 0.1, 1.0]", "soc"},
		{"soc not 0..1", "plant/batteries/test-cell.toml", "soc = [0.0, 0.1, 0.5, 1.0]", "soc = [0.1, 0.2, 0.5, 1.0]", "soc"},
		{"ocv length", "plant/batteries/test-cell.toml", "ocv_v = [3.0, 3.4, 3.7, 4.2]", "ocv_v = [3.0, 3.4, 4.2]", "ocv_v"},
		{"negative ri", "plant/batteries/test-cell.toml", "ri_ohm = 0.1", "ri_ohm = -0.1", "ri_ohm"},
		{"no ri", "plant/batteries/test-cell.toml", "ri_ohm = 0.1", "", "ri_ohm"},
		{"both ri", "plant/batteries/test-cell.toml", "ri_ohm = 0.1", "ri_ohm = 0.1\nri_ohm_soc = [0.2, 0.1, 0.1, 0.1]", "ri_ohm"},
		{"zero capacity", "plant/batteries/test-cell.toml", "capacity_ah = 0.8", "capacity_ah = 0.0", "capacity_ah"},
		{"negative capacity", "plant/batteries/test-cell.toml", "capacity_ah = 0.8", "capacity_ah = -1.0", "capacity_ah"},
		{"unknown key", "plant/batteries/test-cell.toml", "rc_tau_s = 20.0", "rc_tau_s = 20.0\ncolour = 1", "colour"},
		{"wrong type", "plant/batteries/test-cell.toml", "capacity_ah = 0.8", `capacity_ah = "big"`, "capacity_ah"},
		{"no source", "plant/batteries/test-cell.toml", `source = "test"`, "", "source"},
		{"schema", "plant/batteries/test-cell.toml", "schema = 1", "schema = 2", "schema"},
		{"not toml", "plant/batteries/test-cell.toml", "schema = 1", "schema = = 1", ""},
		{"efficiency 0", "plant/lights/test-light.toml", "efficiency = 0.85", "efficiency = 0.0", "boost.efficiency"},
		{"efficiency > 1", "plant/lights/test-light.toml", "efficiency = 0.85", "efficiency = 1.2", "boost.efficiency"},
		{"hiccup above vin_min", "plant/lights/test-light.toml", "vin_hiccup_v = 0.8", "vin_hiccup_v = 1.0", "boost.vin_hiccup_v"},
		{"negative heat capacity", "plant/lights/test-light.toml", "c_head_j_per_k = 30.0", "c_head_j_per_k = -30.0", "thermal.c_head_j_per_k"},
		{"stiff thermal", "plant/lights/test-light.toml", "c_driver_j_per_k = 5.0", "c_driver_j_per_k = 0.01", "thermal"},
		{"driver kind", "plant/lights/test-light.toml", `driver = "dac-ranges"`, `driver = "pwm"`, "driver"},
		{"no tier", "plant/lights/test-light.toml", `tier = "estimated"`, "", "tier"},
		{"tier word", "plant/lights/test-light.toml", `tier = "estimated"`, `tier = "gold"`, "tier"},
		{"measured without a report", "plant/lights/test-light.toml", `tier = "estimated"`, `tier = "measured"`, "tier_source"},
		{"report of an estimate", "plant/lights/test-light.toml", `tier = "estimated"`, "tier = \"estimated\"\ntier_source = \"docs/hardware-checks/d1v2.md\"", "tier_source"},
		{"rsense", "plant/lights/test-light.toml", "rsense_ohm = 3.3", "rsense_ohm = -3.3", "ranges[1].rsense_ohm"},
		{"pin level", "plant/lights/test-light.toml", "bit = 6, level = 1", "bit = 6, level = 2", "enable.boost.level"},
		{"vref key", "plant/lights/test-light.toml", `"3" = 2.5`, `V25 = 2.5`, "dac.vref_v"},
		{"led axis", "plant/leds/test-led.toml", "i_a = [0.0, 0.5, 1.0, 2.0]", "i_a = [0.0, 1.0, 0.5, 2.0]", "i_a"},
		{"led vf decreasing", "plant/leds/test-led.toml", "vf_v = [2.5, 2.8, 2.95, 3.15]", "vf_v = [2.5, 2.8, 2.7, 3.15]", "vf_v"},
		{"negative flux drop", "plant/leds/test-led.toml", "lm_per_w = ", "flux_drop_per_k = -0.001\nlm_per_w = ", "flux_drop_per_k"},
		{"body without conductance", "plant/lights/test-light.toml", "[thermal]", "[thermal]\nc_body_j_per_k = 30.0", "thermal.k_head_body_w_per_k"},
		{"body without capacity", "plant/lights/test-light.toml", "[thermal]", "[thermal]\nk_head_body_w_per_k = 0.5", "thermal.c_body_j_per_k"},
		{"negative body", "plant/lights/test-light.toml", "[thermal]", "[thermal]\nk_head_body_w_per_k = 0.5\nc_body_j_per_k = -1.0", "thermal.c_body_j_per_k"},
		{"stiff body", "plant/lights/test-light.toml", "[thermal]", "[thermal]\nk_head_body_w_per_k = 0.5\nc_body_j_per_k = 0.01", "thermal"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := map[string]string{"plant/lights/test-light.toml": testLight, "plant/leds/test-led.toml": testLED,
				"plant/batteries/test-cell.toml": testCell}
			if !strings.Contains(base[tc.file], tc.from) {
				t.Fatalf("fixture lacks %q", tc.from)
			}
			lib := testRepo(t, map[string]string{tc.file: strings.Replace(base[tc.file], tc.from, tc.to, 1)})
			_, _, err := lib.Resolve("test/light", full())
			if code(err) != "invalid_model" {
				t.Fatalf("err = %v, want invalid_model", err)
			}
			d := apperr.AsError(err).Detail
			if d["file"] != tc.file || (tc.param != "" && d["param"] != tc.param) {
				t.Errorf("detail = %v, want file %s param %s", d, tc.file, tc.param)
			}
		})
	}
}

func TestTwoLightsOneTarget(t *testing.T) {
	lib := testRepo(t, map[string]string{"plant/lights/other.toml": testLight})
	if _, _, err := lib.Resolve("test/light", full()); code(err) != "invalid_model" {
		t.Errorf("err = %v, want invalid_model", err)
	}
}

// A new cell is one file (plant-library "A cell model is added without code").
func TestNewCellFile(t *testing.T) {
	lib := testRepo(t, map[string]string{"plant/batteries/my-cell.toml": testCell})
	cfg, _, err := lib.Resolve("test/light", Choice{Battery: "my-cell", SOC: 0.5, Ambient: 25})
	if err != nil || cfg.Battery.ID != "my-cell" {
		t.Fatalf("Resolve = %+v, %v", cfg, err)
	}
}

// plant-library "All shipped models load".
func TestShippedModels(t *testing.T) {
	lib := Library{Root: fwtest.RepoRoot(t)}
	ids := lib.BatteryIDs()
	for _, want := range []string{"li-ion-14500", "nimh-aa", "alkaline-aa", "samsung-50s", "sony-vtc6"} {
		if !slices.Contains(ids, want) {
			t.Errorf("battery %s missing from %v", want, ids)
		}
	}
	for _, id := range ids {
		if _, err := lib.Battery(id); err != nil {
			t.Errorf("battery %s: %v", id, err)
		}
	}
	for _, id := range lib.ids(DirLEDs) {
		if _, err := lib.LED(id); err != nil {
			t.Errorf("LED %s: %v", id, err)
		}
	}
	if _, _, err := lib.Light("none"); err != nil { // loads and validates every light
		t.Errorf("lights: %v", err)
	}
	// every light's LED and default battery resolve
	for _, id := range lib.ids(DirLights) {
		var l Light
		if _, err := lib.decode(DirLights, "light", id, &l); err != nil {
			t.Fatal(err)
		}
		if _, _, err := lib.Resolve(l.Target, Choice{SOC: 1, Ambient: 25}); err != nil {
			t.Errorf("light %s: %v", id, err)
		}
	}
}

const testAux = `
[aux]
r = { ch = "reg.porta_dir", out = "reg.porta_out", bit = 3 }
g = { ch = "reg.porta_dir", out = "reg.porta_out", bit = 2 }
b = { ch = "reg.porta_dir", out = "reg.porta_out", bit = 0 }

[clamp]
pin = { ch = "reg.portd_out", bit = 4, level = 1 }
`

// task 4.1: the optional [aux] and [clamp] sections load, are checked, and
// are nil when absent.
func TestAuxClamp(t *testing.T) {
	lib := testRepo(t, nil)
	if l, _, err := lib.Light("test/light"); err != nil || l.Aux != nil || l.Clamp != nil {
		t.Fatalf("absent: %+v, %v", l, err)
	}
	lib = testRepo(t, map[string]string{"plant/lights/test-light.toml": testLight + testAux})
	l, _, err := lib.Light("test/light")
	if err != nil || l.Aux == nil || l.Aux.R.Bit != 3 || l.Aux.B.Out != "reg.porta_out" || l.Clamp == nil || l.Clamp.Pin != (Pin{"reg.portd_out", 4, 1}) {
		t.Fatalf("present: %+v %+v, %v", l.Aux, l.Clamp, err)
	}
	for name, c := range map[string]struct{ from, to, param string }{
		"aux not a port": {`r = { ch = "reg.porta_dir"`, `r = { ch = "reg.dac0_data"`, "aux.r.ch"},
		"aux out dir":    {`g = { ch = "reg.porta_dir", out = "reg.porta_out"`, `g = { ch = "reg.porta_dir", out = "reg.porta_dir"`, "aux.g.out"},
		"aux two ports":  {`b = { ch = "reg.porta_dir", out = "reg.porta_out"`, `b = { ch = "reg.porta_dir", out = "reg.portc_out"`, "aux.b.out"},
		"aux bit 8":      {"bit = 0 }", "bit = 8 }", "aux.b.bit"},
		"aux unknown":    {"bit = 3 }", "bit = 3, pwm = 1 }", "aux.pwm"},
		"clamp level":    {"bit = 4, level = 1", "bit = 4, level = 3", "clamp.pin.level"},
		"clamp no ch":    {`pin = { ch = "reg.portd_out", `, `pin = { `, "clamp.pin.ch"},
	} {
		lib := testRepo(t, map[string]string{"plant/lights/test-light.toml": testLight + strings.Replace(testAux, c.from, c.to, 1)})
		_, _, err := lib.Light("test/light")
		if code(err) != "invalid_model" || apperr.AsError(err).Detail["param"] != c.param {
			t.Errorf("%s: err = %v, want invalid_model on %s", name, err, c.param)
		}
	}
	// the shipped D3AA model (plant-library "D3AA aux", "D3AA clamp")
	d, _, err := Library{Root: fwtest.RepoRoot(t)}.Light("hank/emisar-d3aa")
	if err != nil || d.Aux == nil || d.Aux.R.Bit != 3 || d.Aux.G.Bit != 2 || d.Aux.B.Bit != 0 || d.Aux.R.Ch != "reg.porta_dir" ||
		d.Clamp == nil || d.Clamp.Pin != (Pin{"reg.portd_out", 4, 1}) {
		t.Errorf("D3AA: aux %+v clamp %+v, %v", d.Aux, d.Clamp, err)
	}
}
