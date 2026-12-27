// SPDX-License-Identifier: GPL-3.0-or-later

package suite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/apperr"
)

const scenarioJSON = `{
  "initial": [{"ch": "button", "v": 0}],
  "events": [
    {"t_ms": 300, "ch": "button", "v": 1},
    {"t_ms": 400, "ch": "button", "v": 0}
  ],
  "end_ms": 1000
}
`

// writeTree writes files (path relative to root -> content).
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, c := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// baseTree is a valid suite for target "fake" with scenarios a and b.
func baseTree() map[string]string {
	return map[string]string{
		"suite/fake/suite.toml": `target = "fake"
[[scenario]]
name = "a"
golden = true
[[scenario]]
name = "b"
chatter = true
sleep_voltage = true
[escape]
states = { lockout_state = "4C" }
`,
		"suite/fake/scenarios/a.json": scenarioJSON,
		"suite/fake/scenarios/b.json": scenarioJSON,
		"suite/patches/p.patch":       "",
	}
}

func errCode(err error) string {
	if e, ok := err.(*apperr.Error); ok {
		return e.Code
	}
	return ""
}

func TestLoadValid(t *testing.T) {
	root := t.TempDir()
	files := baseTree()
	files["suite/known-issues.toml"] = `[[issue]]
target = "fake"
scenario = "a"
invariant = "never_stuck"
reason = "r"
reference = "ref"
[[issue]]
target = "other/light"
scenario = "x"
invariant = "level_zero"
reason = "r"
reference = "ref"
`
	files["suite/replays/r1.toml"] = `target = "fake"
scenario = "a"
invariant = "level_zero"
patch = "p.patch"
direction = "reverse"
bug = "patched"
reference = "upstream abc"
`
	files["suite/replays/other.toml"] = `target = "other/light"
scenario = "zzz"
invariant = "level_zero"
patch = "p.patch"
direction = "forward"
bug = "lock"
reference = "x"
`
	writeTree(t, root, files)
	s, err := Load(root, "fake", "host", []string{"host"})
	if err != nil {
		t.Fatal(err)
	}
	m := s.Manifest
	if len(m.Scenarios) != 2 || !m.Scenarios[0].Golden || !m.Scenarios[1].Chatter || !m.Scenarios[1].SleepVoltage || m.Scenarios[0].SleepVoltage || m.Escape.Default != "1C" || m.Escape.States["lockout_state"] != "4C" {
		t.Errorf("manifest %+v", m)
	}
	if len(s.Known) != 1 || s.Known[0].Scenario != "a" {
		t.Errorf("known %+v (want only the fake target's issue)", s.Known)
	}
	if len(s.Replays) != 1 || s.Replays[0].Name != "r1" || s.Replays[0].Direction != "reverse" || len(s.Invalid) != 0 {
		t.Errorf("replays %+v invalid %+v (other targets' replays are not checked against this manifest)", s.Replays, s.Invalid)
	}
}

func TestLoadNoSuite(t *testing.T) {
	_, err := Load(t.TempDir(), "hank/nothing", "host", []string{"host"})
	if errCode(err) != "no_suite" || apperr.ExitCode(err) != 1 || !strings.Contains(err.Error(), "suite/hank/nothing/suite.toml") {
		t.Errorf("err %v code %q", err, errCode(err))
	}
}

func TestLoadBadManifest(t *testing.T) {
	cases := map[string]struct{ manifest, field string }{
		"unknown key":      {"target = \"fake\"\nfoo = 1\n", ""},
		"wrong target":     {"target = \"other\"\n", "target"},
		"bad name":         {"target = \"fake\"\n[[scenario]]\nname = \"A B\"\n", "scenario[0].name"},
		"duplicate":        {"target = \"fake\"\n[[scenario]]\nname = \"a\"\n[[scenario]]\nname = \"a\"\n", "scenario[1].name"},
		"missing file":     {"target = \"fake\"\n[[scenario]]\nname = \"c\"\n", "scenario[0].name"},
		"bad escape":       {"target = \"fake\"\n[escape]\nstates = { x = \"hold\" }\n", "escape.states.x"},
		"bad default":      {"target = \"fake\"\n[escape]\ndefault = \"0C\"\n", "escape.default"},
		"unknown scen key": {"target = \"fake\"\n[[scenario]]\nname = \"a\"\nplant = true\n", ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			files := baseTree()
			files["suite/fake/suite.toml"] = c.manifest
			writeTree(t, root, files)
			_, err := Load(root, "fake", "host", []string{"host"})
			if errCode(err) != "invalid_argument" {
				t.Fatalf("err %v", err)
			}
			if d := err.(*apperr.Error).Detail; d["field"] != c.field {
				t.Errorf("field %v, want %q (%v)", d["field"], c.field, err)
			}
		})
	}
}

func TestLoadBadKnownIssue(t *testing.T) {
	root := t.TempDir()
	files := baseTree()
	files["suite/known-issues.toml"] = "[[issue]]\ntarget = \"fake\"\nscenario = \"a\"\ninvariant = \"nope\"\nreason = \"r\"\nreference = \"x\"\n"
	writeTree(t, root, files)
	if _, err := Load(root, "fake", "host", []string{"host"}); errCode(err) != "invalid_argument" || !strings.Contains(err.Error(), "issue[0]") {
		t.Errorf("err %v", err)
	}
}

func TestLoadInvalidReplays(t *testing.T) {
	good := map[string]string{"target": `"fake"`, "scenario": `"a"`, "invariant": `"level_zero"`, "patch": `"p.patch"`,
		"direction": `"forward"`, "bug": `"lock"`, "reference": `"x"`}
	cases := map[string]struct {
		set   map[string]string
		field string
	}{
		"unknown invariant": {map[string]string{"invariant": `"bogus"`}, "invariant"},
		"missing scenario":  {map[string]string{"scenario": `"nope"`}, "scenario"},
		"missing patch":     {map[string]string{"patch": `"gone.patch"`}, "patch"},
		"patch path":        {map[string]string{"patch": `"../x.patch"`}, "patch"},
		"direction":         {map[string]string{"direction": `"sideways"`}, "direction"},
		"bug":               {map[string]string{"bug": `"both"`}, "bug"},
		"no reference":      {map[string]string{"reference": `""`}, "reference"},
		"unknown field":     {map[string]string{"extra": `1`}, "extra"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			files := baseTree()
			var b strings.Builder
			for _, k := range []string{"target", "scenario", "invariant", "patch", "direction", "bug", "reference", "extra"} {
				v, ok := c.set[k]
				if !ok {
					v, ok = good[k]
				}
				if ok {
					b.WriteString(k + " = " + v + "\n")
				}
			}
			files["suite/replays/bad.toml"] = b.String()
			writeTree(t, root, files)
			s, err := Load(root, "fake", "host", []string{"host"})
			if err != nil {
				t.Fatal(err)
			}
			if len(s.Replays) != 0 || len(s.Invalid) != 1 {
				t.Fatalf("replays %+v invalid %+v", s.Replays, s.Invalid)
			}
			inv := s.Invalid[0]
			if inv.Name != "bad" || inv.File != filepath.Join("suite", "replays", "bad.toml") || inv.Field != c.field {
				t.Errorf("invalid %+v, want field %q", inv, c.field)
			}
		})
	}
}

// sil-invariants "No plant", golden-traces tolerance field.
func TestLoadThermalAndTolerance(t *testing.T) {
	plantScenario := strings.Replace(scenarioJSON, `"end_ms"`, `"plant": {}, "end_ms"`, 1)
	load := func(scen, thermal, top string) (*Suite, error) {
		root := t.TempDir()
		tree := baseTree()
		tree["suite/fake/scenarios/a.json"] = scen
		tree["suite/fake/suite.toml"] = top + strings.Replace(tree["suite/fake/suite.toml"], `name = "a"`, "name = \"a\"\n"+thermal, 1)
		tree["suite/replays/r.toml"] = "target = \"fake\"\nscenario = \"b\"\ninvariant = \"thermal_regulation\"\npatch = \"p.patch\"\ndirection = \"forward\"\nbug = \"patched\"\nreference = \"x\"\n"
		writeTree(t, root, tree)
		return Load(root, "fake", "host", []string{"host"})
	}
	s, err := load(plantScenario, "thermal = { max_c = 50, by_ms = 500 }", "golden_tolerance_ms = 5\n")
	if err != nil {
		t.Fatal(err)
	}
	if e := s.Manifest.Scenarios[0]; e.Thermal == nil || e.Thermal.MaxC != 50 || s.Manifest.meta(e, 1).Regulated == nil || s.Manifest.GoldenToleranceMs != 5 {
		t.Errorf("manifest %+v", s.Manifest)
	}
	if len(s.Invalid) != 1 || s.Invalid[0].Field != "scenario" {
		t.Errorf("replay of an unmarked scenario: %+v", s.Invalid)
	}
	for name, c := range map[string]struct{ scen, thermal, top, want string }{
		"no plant":  {scenarioJSON, "thermal = { max_c = 50, by_ms = 500 }", "", "scenario a has no plant"},
		"late":      {plantScenario, "thermal = { max_c = 50, by_ms = 1000 }", "", "by_ms"},
		"no max":    {plantScenario, "thermal = { by_ms = 500 }", "", "max_c"},
		"tolerance": {scenarioJSON, "", "golden_tolerance_ms = -1\n", "golden_tolerance_ms"},
	} {
		if _, err := load(c.scen, c.thermal, c.top); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error with %q", name, err, c.want)
		}
	}
}

// sil-suite "Backend settings in the manifest", golden-traces "Goldens per
// backend".
func TestLoadBackendSettings(t *testing.T) {
	load := func(top, backend string, backends ...string) (*Suite, error) {
		root := t.TempDir()
		tree := baseTree()
		tree["suite/fake/suite.toml"] = top + tree["suite/fake/suite.toml"] + "\n[avr]\ngolden_tolerance_ms = 5\nsettle_us = 200\n"
		writeTree(t, root, tree)
		return Load(root, "fake", backend, backends)
	}
	s, err := load("settle_us = 10\n", "host", "host", "avr")
	if err != nil || s.Manifest.GoldenToleranceMs != 0 || s.Manifest.SettleUs != 10 || s.Goldens != "golden" || s.Backend != "host" {
		t.Errorf("host run: %+v, %v; want the manifest's own settings", s, err)
	}
	s, err = load("settle_us = 10\n", "avr", "host", "avr")
	if err != nil || s.Manifest.GoldenToleranceMs != 5 || s.Manifest.SettleUs != 200 || s.Goldens != "golden-avr" || s.Backend != "avr" {
		t.Errorf("AVR run: %+v, %v; want the settings of [avr]", s, err)
	}
	s, err = load("settle_us = 10\nlevel_settle_us = 300\n", "avr", "host", "avr")
	if err != nil || s.Manifest.SettleUs != 200 || s.Manifest.LevelSettleUs != 300 {
		t.Errorf("level_settle_us: %+v, %v; want 300 on every backend", s, err)
	}
	if _, err := load("level_settle_us = 1001\n", "host", "host", "avr"); errCode(err) != "invalid_argument" {
		t.Errorf("level_settle_us = 1001: %v", err)
	}
	for _, only := range []string{"host", "avr"} {
		if _, err := load("", only, only); errCode(err) != "invalid_argument" || !strings.Contains(err.Error(), "avr:") {
			t.Errorf("[avr] for a target with only the backend %s: %v", only, err)
		}
	}
	if _, err := load("", "simavr", "simavr", "yasimavr"); errCode(err) != "invalid_argument" || !strings.Contains(err.Error(), "avr:") {
		t.Errorf("[avr] for a target with two emulators: %v", err)
	}
}

// sil-suite "Suite in yasimavr": goldens belong to the default emulator.
func TestLoadWithoutGoldens(t *testing.T) {
	root := t.TempDir()
	tree := baseTree()
	tree["suite/fake/suite.toml"] = "golden_tolerance_ms = 5\n" + tree["suite/fake/suite.toml"] + "\n[yasimavr]\nsettle_us = 200\ngoldens = false\n"
	writeTree(t, root, tree)
	for be, want := range map[string]string{"simavr": "golden", "yasimavr": ""} {
		if s, err := Load(root, "fake", be, []string{"simavr", "yasimavr"}); err != nil || s.Goldens != want {
			t.Errorf("%s: %+v, %v; want goldens %q", be, s, err, want)
		}
	}
}

// backend-comparison: the [compare] table and its listed differences.
func TestLoadCompareSettings(t *testing.T) {
	load := func(table string, backends ...string) (*Suite, error) {
		root := t.TempDir()
		tree := baseTree()
		tree["suite/fake/suite.toml"] += "\n[compare]\n" + table
		writeTree(t, root, tree)
		return Load(root, "fake", "host", backends)
	}
	const ok = "tolerance_ms = 20\nawake_percent = 5\n"
	const entry = ok + "[[compare.difference]]\nscenario = \"a\"\nchannel = \"dbg.level\"\nreason = \"because\"\n"
	s, err := load(entry, "host", "avr")
	if err != nil || s.Manifest.Compare.ToleranceMs != 20 || s.Manifest.Compare.AwakePercent != 5 ||
		s.Manifest.Compare.CarryMs != 0 || s.Manifest.Compare.ShortUs != 200 || len(s.Manifest.Compare.Differences) != 1 {
		t.Fatalf("%+v, %v", s, err)
	}
	if _, err := load(ok, "host"); errCode(err) != "invalid_argument" || !strings.Contains(err.Error(), "compare:") {
		t.Errorf("[compare] for a target with one backend: %v", err)
	}
	// "Entry without a source"
	if _, err := load(entry, "simavr", "yasimavr"); errCode(err) != "invalid_argument" || !strings.Contains(err.Error(), "compare.difference[0].source:") || !strings.Contains(err.Error(), "dbg.level in a") {
		t.Errorf("a difference between two emulators without a source: %v", err)
	}
	if _, err := load(entry+"source = \"datasheet 8.3\"\n", "simavr", "yasimavr"); err != nil {
		t.Error(err)
	}
	for want, table := range map[string]string{
		"compare.tolerance_ms":           "awake_percent = 5\n",
		"compare.awake_percent":          "tolerance_ms = 20\nawake_percent = -1\n",
		"compare.carry_ms":               ok + "carry_ms = -1\n",
		"compare.short_us":               ok + "short_us = 5000\n",
		"compare.difference[0].from_ms":  entry + "from_ms = -1\n",
		"compare.difference[0].scenario": strings.Replace(entry, `"a"`, `"nope"`, 1),
		"compare.difference[0].channel":  strings.Replace(entry, "dbg.level", "", 1),
		"compare.difference[0].reason":   strings.Replace(entry, "because", "", 1),
	} {
		if _, err := load(table, "host", "avr"); errCode(err) != "invalid_argument" || !strings.Contains(err.Error(), want+":") {
			t.Errorf("%s: %v", want, err)
		}
	}
}

// backend-comparison: thermal limits of a plant scenario.
func TestLoadThermalLimits(t *testing.T) {
	const entry = "[[compare.thermal]]\nscenario = \"hot\"\nfrom_ms = 50\nfirst_step_ms = 2500\nmax_levels = 3\nreason = \"because\"\n"
	load := func(table string) (*Suite, error) {
		root := t.TempDir()
		tree := baseTree()
		tree["suite/fake/suite.toml"] += "[[scenario]]\nname = \"hot\"\n[compare]\ntolerance_ms = 20\nawake_percent = 5\n" + table
		tree["suite/fake/scenarios/hot.json"] = `{"plant": {"battery": "samsung-30q"}, "end_ms": 100}`
		writeTree(t, root, tree)
		return Load(root, "fake", "host", []string{"host", "avr"})
	}
	s, err := load(entry)
	if err != nil || len(s.Manifest.Compare.Thermal) != 1 || s.Manifest.Compare.Thermal[0] != (ThermalLimits{"hot", 50, 2500, 3, "because"}) {
		t.Fatalf("%+v, %v", s, err)
	}
	for want, table := range map[string]string{
		"compare.thermal[0].scenario: scenario a has no plant": strings.Replace(entry, "hot", "a", 1),
		"compare.thermal[0].scenario: \"nope\"":                strings.Replace(entry, "hot", "nope", 1),
		"compare.thermal[1].scenario: a second entry":          entry + entry,
		"compare.thermal[0].from_ms:":                          strings.Replace(entry, "= 50", "= 100", 1),
		"compare.thermal[0].first_step_ms:":                    strings.Replace(entry, "2500", "0", 1),
		"compare.thermal[0].max_levels:":                       strings.Replace(entry, "= 3", "= 11", 1),
		"compare.thermal[0].reason:":                           strings.Replace(entry, "because", "", 1),
	} {
		if _, err := load(table); errCode(err) != "invalid_argument" || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}
