// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// The instance surface of the plant (change p2-plant-d3aa, task 5.1).

// plantOf returns the "plant" object of an up result or a status.
func plantOf(v obj) obj { p, _ := v["plant"].(obj); return p }

func inputsOf(v obj) obj { p, _ := v["inputs"].(obj); return p }

func detailOf(v obj) obj {
	e, _ := v["error"].(obj)
	d, _ := e["detail"].(obj)
	return d
}

// noInstances asserts that nothing runs (a refused up started nothing).
func noInstances(t *testing.T) {
	t.Helper()
	if v := Asil(t, 0, "list"); fmt.Sprint(v["instances"]) != "[]" {
		t.Errorf("list: %v", v)
	}
}

// repoWith points asil at a view of this repo whose plant/batteries holds
// the extra files: every other entry is a symlink into the repo, so the
// firmware build cache is shared.
func repoWith(t *testing.T, batteries map[string]string) {
	t.Helper()
	root := fwtest.RepoRoot(t)
	dir := t.TempDir()
	link := func(from, to string) {
		if err := os.Symlink(from, to); err != nil {
			t.Fatal(err)
		}
	}
	ents, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if e.Name() != "plant" {
			link(filepath.Join(root, e.Name()), filepath.Join(dir, e.Name()))
		}
	}
	for _, sub := range []string{"lights", "leds"} {
		_ = os.MkdirAll(filepath.Join(dir, "plant"), 0o755)
		link(filepath.Join(root, "plant", sub), filepath.Join(dir, "plant", sub))
	}
	bat := filepath.Join(dir, "plant", "batteries")
	if err := os.MkdirAll(bat, 0o755); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(root, "plant", "batteries", "*"))
	for _, f := range files {
		link(f, filepath.Join(bat, filepath.Base(f)))
	}
	for name, body := range batteries {
		if err := os.WriteFile(filepath.Join(bat, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("ASIL_REPO", dir)
}

const testCell = `schema = 1
source = "e2e test cell"
form_factor = "14500"
capacity_ah = 0.8
soc = [0.0, 0.5, 1.0]
ocv_v = [3.0, 3.6, 4.1]
ri_ohm = 0.05
rc_r_ohm = 0.01
rc_tau_s = 20.0
`

// asil-instance "Default on the D3AA", plant-library "D3AA has a light
// model", asil-instance "Default without a light model".
func TestPlantDefault(t *testing.T) {
	isolateAsil(t)
	up := Up(t, "a", "--manual")
	p := plantOf(up)
	if p["light"] != "emisar-d3aa" || p["battery"] != "li-ion-14500" || p["soc"] != 1.0 || p["ambient"] != 25.0 {
		t.Errorf("up plant: %v", up["plant"])
	}
	st := Asil(t, 0, "status", "a")
	if sp := plantOf(st); sp["light"] != "emisar-d3aa" || sp["battery"] != "li-ion-14500" {
		t.Errorf("status plant: %v", st["plant"])
	}
	Down(t, "a")

	up = Up(t, "f", "--manual", "--target", "fake")
	if v, ok := up["plant"]; ok && v != nil {
		t.Errorf("fake up plant: %v", v)
	}
	if st := Asil(t, 0, "status", "f"); st["plant"] != nil {
		t.Errorf("fake status plant: %v", st["plant"])
	}
	if _, ok := Asil(t, 0, "status", "f")["plant"]; !ok {
		t.Error("fake status has no plant key; want null")
	}
}

// asil-instance "Low battery at boot".
func TestPlantNoneBootInputs(t *testing.T) {
	isolateAsil(t)
	up := Up(t, "a", "--manual", "--plant", "none", "--vbat", "3.0")
	if up["plant"] != nil {
		t.Errorf("up plant: %v", up["plant"])
	}
	w := StartWatch(t, "a")
	if in := inputsOf(w.Snap); in["vbat"] != 3.0 || in["temp"] != 25.0 {
		t.Errorf("snapshot inputs %v", in)
	}
	if in := inputsOf(Asil(t, 0, "status", "a")); in["vbat"] != 3.0 {
		t.Errorf("status inputs %v", in)
	}
	if _, ok := inputsOf(w.Snap)["ambient"]; ok {
		t.Error("ambient input without a plant")
	}
}

// asil-instance "Fixed inputs with the plant", "State of charge out of
// range"; plant-library "Target without a light model", "21700 cell in the
// D3AA", "Misspelled battery".
func TestPlantUpRefused(t *testing.T) {
	isolateAsil(t)
	for _, tc := range []struct {
		args []string
		code string
	}{
		{[]string{"--vbat", "3.0"}, "invalid_argument"},
		{[]string{"--temp", "30"}, "invalid_argument"},
		{[]string{"--plant", "none", "--battery", "nimh-aa"}, "invalid_argument"},
		{[]string{"--soc", "1.5"}, "value_out_of_range"},
		{[]string{"--ambient", "70"}, "value_out_of_range"},
		{[]string{"--target", "fake", "--plant", "on"}, "no_light_model"},
		{[]string{"--target", "fake", "--battery", "nimh-aa"}, "invalid_argument"},
		{[]string{"--battery", "samsung-50s"}, "battery_incompatible"},
		{[]string{"--battery", "nimh"}, "unknown_model"},
	} {
		v := Asil(t, 1, append([]string{"up", "a", "--manual"}, tc.args...)...)
		if errCode(v) != tc.code {
			t.Errorf("up %v: %v, want %s", tc.args, v, tc.code)
			continue
		}
		d := detailOf(v)
		switch tc.code {
		case "battery_incompatible":
			if d["form_factor"] != "21700" || fmt.Sprint(d["accepted"]) != "[AA 14500]" {
				t.Errorf("up %v: detail %v", tc.args, d)
			}
		case "unknown_model":
			if !strings.Contains(fmt.Sprint(d["candidates"]), "nimh-aa") {
				t.Errorf("up %v: detail %v", tc.args, d)
			}
		}
	}
	noInstances(t)
}

// plant-library "New cell file", "Broken battery curve".
func TestPlantLibraryFiles(t *testing.T) {
	isolateAsil(t)
	broken := strings.Replace(testCell, "soc = [0.0, 0.5, 1.0]", "soc = [0.0, 0.5, 0.4]", 1)
	repoWith(t, map[string]string{"test-cell.toml": testCell, "broken.toml": broken})

	up := Up(t, "a", "--manual", "--battery", "test-cell", "--soc", "0.5")
	if p := plantOf(up); p["battery"] != "test-cell" {
		t.Errorf("up plant: %v", up["plant"])
	}
	if in := inputsOf(Asil(t, 0, "status", "a")); in["vbat"] != 3.6 {
		t.Errorf("test-cell at soc 0.5: inputs %v, want vbat 3.6", in)
	}
	Down(t, "a")

	v := Asil(t, 1, "up", "b", "--manual", "--battery", "broken")
	d := detailOf(v)
	if errCode(v) != "invalid_model" || d["file"] != "plant/batteries/broken.toml" || d["param"] != "soc" {
		t.Errorf("broken battery: %v", v)
	}
	noInstances(t)
}

// asil-instance "Plant at boot".
func TestPlantAtBoot(t *testing.T) {
	isolateAsil(t)
	Up(t, "a", "--manual", "--battery", "li-ion-14500", "--soc", "0.5", "--ambient", "30")
	bat, err := (&plant.Library{Root: fwtest.RepoRoot(t)}).Battery("li-ion-14500")
	if err != nil {
		t.Fatal(err)
	}
	want := plant.Round(plant.ChVBat, bat.OCV(0.5))
	w := StartWatch(t, "a")
	if in := inputsOf(w.Snap); in["vbat"] != want || in["temp"] != 30.0 || in["ambient"] != 30.0 {
		t.Errorf("boot inputs %v, want vbat %g temp 30 ambient 30", in, want)
	}
}

// asil-sim-control "Plant owns the battery voltage", "Ambient without a
// plant", "Set battery and temperature", in both time modes; "Warmer
// ambient" is in the closed-loop tests.
func TestPlantSetModes(t *testing.T) {
	isolateAsil(t)
	for _, mode := range [][]string{{"--manual"}, {"--speed", "1"}} {
		name := "p" + strings.TrimLeft(mode[0], "-")[:1]
		Up(t, name, mode...)
		before := inputsOf(Asil(t, 0, "status", name))
		for _, set := range []string{"vbat=3.0", "temp=40", "button=1 vbat=3.0"} {
			v := Asil(t, 1, append([]string{"set", "-i", name}, strings.Fields(set)...)...)
			if errCode(v) != "wrong_mode" {
				t.Errorf("%v: set %s: %v", mode, set, v)
			}
		}
		Asil(t, 0, "set", "-i", name, "ambient=30")
		st := Asil(t, 0, "status", name)
		if in := inputsOf(st); in["ambient"] != 30.0 || in["vbat"] != before["vbat"] || in["button"] != 0.0 {
			t.Errorf("%v: inputs after set ambient %v (before %v)", mode, in, before)
		}
		if plantOf(st)["ambient"] != 30.0 {
			t.Errorf("%v: status plant %v", mode, st["plant"])
		}
		Down(t, name)

		name = "n" + strings.TrimLeft(mode[0], "-")[:1]
		Up(t, name, append(mode, "--plant", "none")...)
		if v := Asil(t, 1, "set", "-i", name, "ambient=30"); errCode(v) != "wrong_mode" {
			t.Errorf("%v: set ambient without plant: %v", mode, v)
		}
		Asil(t, 0, "set", "-i", name, "vbat=3.2", "temp=45")
		if in := inputsOf(Asil(t, 0, "status", name)); in["vbat"] != 3.2 || in["temp"] != 45.0 {
			t.Errorf("%v: inputs after set %v", mode, in)
		}
		Down(t, name)
	}
}

// asil-instance "Plant in status" (10 s: plant.soc moves in steps of 0.0001).
func TestPlantInStatus(t *testing.T) {
	isolateAsil(t)
	Up(t, "a", "--manual", "--battery", "nimh-aa")
	Asil(t, 0, "step", "8s")
	Asil(t, 0, "press", "1C")
	Asil(t, 0, "step", "10s")
	p := plantOf(Asil(t, 0, "status"))
	if p["battery"] != "nimh-aa" || !(p["i_led"].(float64) > 0) || !(p["soc"].(float64) < 1) {
		t.Errorf("status plant: %v", p)
	}
}

// watchRun runs cmds (asil argument lists) on a manual instance and returns
// the in/out events of a watch with args from boot to down; the boot inputs
// are in the snapshot, not in the events.
func watchRun(t *testing.T, name string, upArgs, watchArgs []string, cmds ...[]string) ([]scenario.Line, obj) {
	t.Helper()
	Up(t, name, append([]string{"--manual"}, upArgs...)...)
	w := StartWatch(t, append([]string{name}, watchArgs...)...)
	for _, c := range cmds {
		Asil(t, 0, append(c, "-i", name)...)
	}
	Down(t, name)
	lines, code := w.Rest(t)
	if code != 0 {
		t.Fatalf("watch exit %d", code)
	}
	return traceLines(lines), w.Snap
}

// plant-model "Lumens in the stream", "Inputs change only at tick
// boundaries", "Load lowers the battery voltage".
func TestPlantStream(t *testing.T) {
	isolateAsil(t)
	ev, snap := watchRun(t, "a", nil, nil,
		[]string{"step", "8s"},
		[]string{"press", "2C", "--press", "55ms"}, // turbo; edges off the 10 ms grid
		[]string{"step", "2s"})
	nonzero := map[string]bool{}
	restV, _ := inputsOf(snap)["vbat"].(float64)
	var loadV float64
	for _, l := range ev {
		if l.K == "out" && strings.HasPrefix(l.Ch, "plant.") && l.V != 0 {
			nonzero[l.Ch] = true
		}
		if l.K == "in" && (l.Ch == "vbat" || l.Ch == "temp") && l.T%plant.TickUs != 0 {
			t.Errorf("%s in at %d µs, not on the 10 ms grid", l.Ch, l.T)
		}
		if l.K == "in" && l.Ch == "vbat" && l.T > 8000*ms && loadV == 0 {
			loadV = l.V
		}
	}
	if !nonzero["plant.i_led"] || !nonzero["plant.lumens"] {
		t.Errorf("no nonzero plant.i_led / plant.lumens out events: %v", nonzero)
	}
	if restV == 0 || loadV == 0 || !(loadV < restV) {
		t.Errorf("vbat %g at rest, %g under load; want lower under load", restV, loadV)
	}
	odd := slices.ContainsFunc(ev, func(l scenario.Line) bool { return l.Ch == "button" && l.T%plant.TickUs != 0 })
	if !odd {
		t.Error("no button edge off the grid: the test does not cover grants inside a tick")
	}

	// a watch filtered to plant.* sees only those
	ev, _ = watchRun(t, "b", nil, []string{"--ch", "plant.*"},
		[]string{"step", "8s"}, []string{"press", "1C"}, []string{"step", "1s"})
	for _, l := range ev {
		if !strings.HasPrefix(l.Ch, "plant.") {
			t.Errorf("--ch 'plant.*' passed %+v", l)
		}
	}
	if !slices.ContainsFunc(ev, func(l scenario.Line) bool { return l.Ch == "plant.lumens" && l.V > 0 }) {
		t.Error("--ch 'plant.*': no lumens")
	}
}

// plant-model "Idle light sends few input changes".
func TestPlantIdle(t *testing.T) {
	isolateAsil(t)
	Up(t, "a", "--manual")
	Asil(t, 0, "step", "8s") // past boot, in power-down standby
	w := StartWatch(t, "a", "--kind", "in")
	Asil(t, 0, "step", "10s")
	Down(t, "a")
	lines, _ := w.Rest(t)
	for _, l := range traceLines(lines) {
		if l.Ch == "temp" {
			t.Errorf("temp in event while idle: %+v", l)
		}
	}
}

// plant-model "Two manual runs".
func TestPlantTwoManualRuns(t *testing.T) {
	isolateAsil(t)
	cmds := [][]string{
		{"step", "8s"}, {"press", "2C"}, {"step", "5s"}, {"set", "ambient=35"},
		{"press", "1H", "--hold", "700"}, {"step", "3s"}, {"press", "1C"}, {"step", "2s"},
	}
	a, _ := watchRun(t, "a", []string{"--battery", "nimh-aa", "--soc", "0.7"}, nil, cmds...)
	b, _ := watchRun(t, "b", []string{"--battery", "nimh-aa", "--soc", "0.7"}, nil, cmds...)
	if !slices.Equal(a, b) {
		t.Errorf("two runs differ: %d and %d events", len(a), len(b))
		for i := range min(len(a), len(b)) {
			if a[i] != b[i] {
				t.Fatalf("event %d: %+v and %+v", i, a[i], b[i])
			}
		}
	}
	if !slices.ContainsFunc(a, func(l scenario.Line) bool { return l.Ch == "plant.soc" && l.V < 0.7 }) {
		t.Error("the run did not drain the cell")
	}
}

// plant-model "Scenario with plant", "Plant block and fixed inputs"
// ("Existing scenario unchanged" is TestAsilRunIdentical).
func TestPlantScenarioRun(t *testing.T) {
	isolateAsil(t)
	dir := t.TempDir()
	var traces [][]byte
	for i := range 2 {
		trace := filepath.Join(dir, fmt.Sprintf("t%d.ndjson", i))
		v := Asil(t, 0, "run", "testdata/d3aa-plant-click.json", "--trace", trace)
		if p := plantOf(v); p["battery"] != "li-ion-14500" {
			t.Errorf("run: %v", v)
		}
		b, err := os.ReadFile(trace)
		if err != nil {
			t.Fatal(err)
		}
		traces = append(traces, b)
	}
	if !bytes.Equal(traces[0], traces[1]) {
		t.Error("two runs of the plant scenario differ")
	}
	lines, err := scenario.ReadTrace(traces[0])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(lines, func(l scenario.Line) bool { return l.K == "out" && l.Ch == "plant.lumens" && l.V > 0 }) {
		t.Error("no plant.lumens out events in the trace")
	}

	bad := filepath.Join(dir, "bad.json")
	body, _ := os.ReadFile("testdata/d3aa-plant-click.json")
	body = bytes.Replace(body, []byte(`{"ch": "button", "v": 0}`), []byte(`{"ch": "button", "v": 0}, {"ch": "vbat", "v": 3.7}`), 1)
	if err := os.WriteFile(bad, body, 0o644); err != nil {
		t.Fatal(err)
	}
	if v := Asil(t, 1, "run", bad, "--trace", filepath.Join(dir, "bad.ndjson")); errCode(v) != "invalid_scenario" {
		t.Errorf("plant block with vbat: %v", v)
	}
}
