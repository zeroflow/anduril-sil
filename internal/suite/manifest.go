// SPDX-License-Identifier: GPL-3.0-or-later

// Package suite runs a target's SiL suite (design D8-D10): every scenario of
// the manifest with the escape sequence appended, the invariants on every
// trace, the goldens, the known issues and the bug replays; then it writes
// verdict.json, junit.xml, summary.md and the traces.
package suite

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/invariant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// Dir is the suite directory, relative to the repo root.
const Dir = "suite"

// Manifest is suite/<target>/suite.toml.
type Manifest struct {
	Target    string          `toml:"target"`
	Scenarios []ScenarioEntry `toml:"scenario"`
	Escape    Escape          `toml:"escape"`
	// GoldenToleranceMs: goldens compare per channel with this time
	// tolerance; 0 compares byte for byte.
	GoldenToleranceMs float64 `toml:"golden_tolerance_ms"`
	// SettleUs: level_zero and the aux colour checks ignore states that last
	// at most this long (code takes time between writes that belong together).
	SettleUs int64 `toml:"settle_us"`
	// LevelSettleUs: the same for level_zero alone, on every backend; 0: SettleUs
	LevelSettleUs int64 `toml:"level_settle_us"`
	// AVR and Yasimavr replace the two for runs on that backend, on a target
	// where it is not the default one.
	AVR      *BackendSettings `toml:"avr"`
	Yasimavr *BackendSettings `toml:"yasimavr"`
	// Compare holds the limits of `asil compare`, on a target with two
	// backends.
	Compare *CompareSettings `toml:"compare"`
}

// CompareSettings is the manifest's [compare] table: how far the two
// backends may be apart. The numbers hold for every scenario.
type CompareSettings struct {
	ToleranceMs  float64            `toml:"tolerance_ms"`
	AwakePercent float64            `toml:"awake_percent"` // of the time awake since the last button change
	CarryMs      float64            `toml:"carry_ms"`      // so long after a button change, the tolerance from before it holds too
	ShortUs      int64              `toml:"short_us"`      // states shorter than this are left out; default 200
	Differences  []ListedDifference `toml:"difference"`
	Thermal      []ThermalLimits    `toml:"thermal"`
}

// ThermalLimits replace the time limit of dbg.level in one plant scenario
// while the thermal regulation sets the level: from the first step-down after
// FromMs to the next button change. The firmware checks the temperature once
// per second, so a check that comes out differently moves every later step.
type ThermalLimits struct {
	Scenario    string  `toml:"scenario" json:"scenario"`
	FromMs      int64   `toml:"from_ms" json:"from_ms"`             // sim time; the light has reached its level by then
	FirstStepMs float64 `toml:"first_step_ms" json:"first_step_ms"` // the first step-down may be so far apart
	MaxLevels   float64 `toml:"max_levels" json:"max_levels"`       // the levels may be so far apart at any time
	Reason      string  `toml:"reason" json:"reason"`
}

// ListedDifference is a difference that does not fail the comparison, if
// the channel is within the tolerance up to FromMs.
type ListedDifference struct {
	Scenario string `toml:"scenario" json:"scenario"`
	Channel  string `toml:"channel" json:"channel"`
	FromMs   int64  `toml:"from_ms" json:"from_ms"` // sim time
	Reason   string `toml:"reason" json:"reason"`
	// Source is what settles a difference between two emulators: datasheet,
	// instruction manual or disassembly. Required there.
	Source string `toml:"source" json:"source,omitempty"`
}

// BackendSettings is the manifest's [avr] or [yasimavr] table.
type BackendSettings struct {
	GoldenToleranceMs float64 `toml:"golden_tolerance_ms"`
	SettleUs          int64   `toml:"settle_us"`
	// Goldens: false leaves the goldens out on this backend (default true).
	Goldens *bool `toml:"goldens"`
}

// The directories of the goldens; the second is for runs on the AVR image of
// a target that has a host build as well.
const (
	goldenDir    = "golden"
	goldenDirAVR = "golden-avr"
)

// ScenarioEntry is one scenario: scenarios/<name>.json.
type ScenarioEntry struct {
	Name    string `toml:"name"`
	Golden  bool   `toml:"golden"`
	Chatter bool   `toml:"chatter"`
	// SleepVoltage: each vbat step crosses an aux colour threshold in sleep
	SleepVoltage bool `toml:"sleep_voltage"`
	// Thermal: the plant gets hotter than max_c, and thermal regulation
	// brings it back to at most max_c by by_ms
	Thermal *invariant.Regulated `toml:"thermal"`
}

// meta is what the invariants need to know about a run of the scenario.
func (m *Manifest) meta(e ScenarioEntry, endUs int64) invariant.Meta {
	return invariant.Meta{SettleUs: m.SettleUs, LevelSettleUs: m.LevelSettleUs, Scenario: e.Name, EndUs: endUs, Chatter: e.Chatter, SleepVoltage: e.SleepVoltage, Regulated: e.Thermal}
}

// Escape maps a UI state to the click action that leaves it (click
// notation NC: N clicks). States not listed wait Wait ms, then Default.
type Escape struct {
	Default string            `toml:"default"`
	States  map[string]string `toml:"states"`
}

// KnownIssue is an expected violation (suite/known-issues.toml).
type KnownIssue struct {
	Target    string `toml:"target" json:"target"`
	Scenario  string `toml:"scenario" json:"scenario"`
	Invariant string `toml:"invariant" json:"invariant"`
	Reason    string `toml:"reason" json:"reason"`
	Reference string `toml:"reference" json:"reference"`
}

type knownFile struct {
	Issues []KnownIssue `toml:"issue"`
}

// Replay is suite/replays/<name>.toml: a real bug replayed against the
// lock commit and a patched build.
type Replay struct {
	Name      string `toml:"-" json:"name"`
	Target    string `toml:"target" json:"target"`
	Scenario  string `toml:"scenario" json:"scenario"`
	Invariant string `toml:"invariant" json:"invariant"`
	Patch     string `toml:"patch" json:"patch"`         // file name in suite/patches
	Direction string `toml:"direction" json:"direction"` // forward or reverse
	Bug       string `toml:"bug" json:"bug"`             // lock or patched: the variant with the bug
	Reference string `toml:"reference" json:"reference"`
}

// Suite is everything loaded for one target.
type Suite struct {
	Root     string // repo root
	Backend  string // the manifest holds its settings
	Goldens  string // golden or golden-avr; empty: goldens are not compared
	Manifest Manifest
	Known    []KnownIssue
	Replays  []Replay
	Invalid  []InvalidReplay // replay files that failed validation
}

// InvalidReplay is a replay file that did not validate.
type InvalidReplay struct {
	Name  string `json:"name"`
	File  string `json:"file"`
	Field string `json:"field"`
	Msg   string `json:"msg"`
}

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
var clickRE = regexp.MustCompile(`^([1-9]|1[0-9]|20)C$`)

var invariants = map[string]bool{invariant.LevelZero: true, invariant.SleepOff: true, invariant.PowerOff: true,
	invariant.NeverStuck: true, invariant.AuxChatter: true, invariant.SleepVolt: true, invariant.Thermal: true}

func strict(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := toml.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// Load reads the suite of target from the repo at root, for a run on backend.
// backends are all the backends the target has.
func Load(root, target, backend string, backends []string) (*Suite, error) {
	dir := filepath.Join(root, Dir, target)
	mpath := filepath.Join(dir, "suite.toml")
	if _, err := os.Stat(mpath); errors.Is(err, os.ErrNotExist) {
		return nil, apperr.Failed("no_suite", "target "+target+" has no suite manifest ("+filepath.Join(Dir, target, "suite.toml")+")",
			map[string]any{"target": target})
	}
	s := &Suite{Root: root, Backend: backend, Goldens: goldenDir}
	bad := func(field, msg string) error {
		return apperr.Failed("invalid_argument", fmt.Sprintf("%s: %s: %s", filepath.Join(Dir, target, "suite.toml"), field, msg),
			map[string]any{"file": filepath.Join(Dir, target, "suite.toml"), "field": field})
	}
	if err := strict(mpath, &s.Manifest); err != nil {
		return nil, bad("", err.Error())
	}
	m := &s.Manifest
	if m.Target != target {
		return nil, bad("target", fmt.Sprintf("names %q, not %q", m.Target, target))
	}
	check := func(table string, ms float64, us int64) error {
		if !(ms >= 0 && ms <= 1000) {
			return bad(table+"golden_tolerance_ms", fmt.Sprintf("must be 0 to 1000, got %g", ms))
		}
		if us < 0 || us > 1000 {
			return bad(table+"settle_us", fmt.Sprintf("must be 0 to 1000, got %d", us))
		}
		return nil
	}
	if err := check("", m.GoldenToleranceMs, m.SettleUs); err != nil {
		return nil, err
	}
	if m.LevelSettleUs < 0 || m.LevelSettleUs > 1000 {
		return nil, bad("level_settle_us", fmt.Sprintf("must be 0 to 1000, got %d", m.LevelSettleUs))
	}
	if backend == "avr" && len(backends) > 1 {
		s.Goldens = goldenDirAVR
	}
	for _, t := range []struct {
		name string
		set  *BackendSettings
	}{{"avr", m.AVR}, {"yasimavr", m.Yasimavr}} {
		if t.set == nil {
			continue
		}
		if len(backends) < 2 {
			return nil, bad(t.name, "the target has one backend ("+strings.Join(backends, "")+"); its settings belong to the manifest itself")
		}
		if !slices.Contains(backends[1:], t.name) {
			return nil, bad(t.name, "the target has the backends "+strings.Join(backends, ", ")+"; a table is for one after the first")
		}
		if err := check(t.name+".", t.set.GoldenToleranceMs, t.set.SettleUs); err != nil {
			return nil, err
		}
		if t.name == backend {
			m.GoldenToleranceMs, m.SettleUs = t.set.GoldenToleranceMs, t.set.SettleUs
			if t.set.Goldens != nil && !*t.set.Goldens {
				s.Goldens = ""
			}
		}
	}
	seen := map[string]bool{}
	thermal := map[string]bool{}
	for i, sc := range m.Scenarios {
		f := fmt.Sprintf("scenario[%d].name", i)
		if !nameRE.MatchString(sc.Name) || seen[sc.Name] {
			return nil, bad(f, fmt.Sprintf("%q is not a new scenario name", sc.Name))
		}
		seen[sc.Name] = true
		if _, err := os.Stat(filepath.Join(dir, "scenarios", sc.Name+".json")); err != nil {
			return nil, bad(f, "no file scenarios/"+sc.Name+".json")
		}
		if sc.Thermal != nil {
			f := fmt.Sprintf("scenario[%d].thermal", i)
			thermal[sc.Name] = true
			file, err := scenario.Load(filepath.Join(dir, "scenarios", sc.Name+".json"))
			switch {
			case err != nil:
				return nil, bad(f, fmt.Sprintf("%s: %v", sc.Name, err))
			case file.Plant == nil:
				return nil, bad(f, fmt.Sprintf("scenario %s has no plant, so nothing heats up", sc.Name))
			case sc.Thermal.ByMs <= 0 || sc.Thermal.ByMs >= file.EndMs:
				return nil, bad(f, fmt.Sprintf("by_ms must lie inside scenario %s (0 to %d), got %d", sc.Name, file.EndMs, sc.Thermal.ByMs))
			case !(sc.Thermal.MaxC > 0):
				return nil, bad(f, fmt.Sprintf("max_c must be greater than 0, got %g", sc.Thermal.MaxC))
			}
		}
	}
	if c := m.Compare; c != nil {
		if len(backends) < 2 {
			return nil, bad("compare", "the target has one backend ("+strings.Join(backends, "")+"), so there is nothing to compare")
		}
		if !(c.ToleranceMs > 0 && c.ToleranceMs <= 1000) {
			return nil, bad("compare.tolerance_ms", fmt.Sprintf("must be more than 0 and at most 1000, got %g", c.ToleranceMs))
		}
		if !(c.AwakePercent >= 0 && c.AwakePercent <= 100) {
			return nil, bad("compare.awake_percent", fmt.Sprintf("must be 0 to 100, got %g", c.AwakePercent))
		}
		if !(c.CarryMs >= 0 && c.CarryMs <= 10000) {
			return nil, bad("compare.carry_ms", fmt.Sprintf("must be 0 to 10000, got %g", c.CarryMs))
		}
		if c.ShortUs == 0 {
			c.ShortUs = 200
		}
		if c.ShortUs < 0 || c.ShortUs > 1000 {
			return nil, bad("compare.short_us", fmt.Sprintf("must be 1 to 1000, got %d", c.ShortUs))
		}
		for i, d := range c.Differences {
			f := fmt.Sprintf("compare.difference[%d]", i)
			switch {
			case !seen[d.Scenario]:
				return nil, bad(f+".scenario", fmt.Sprintf("%q is not a scenario of the manifest", d.Scenario))
			case d.Channel == "":
				return nil, bad(f+".channel", "missing")
			case d.Reason == "":
				return nil, bad(f+".reason", "missing")
			case d.FromMs < 0:
				return nil, bad(f+".from_ms", "must not be negative")
			case d.Source == "" && backends[0] != "host":
				return nil, bad(f+".source", "missing; a difference between two emulators ("+d.Channel+" in "+d.Scenario+") needs a source outside both")
			}
		}
		limited := map[string]bool{}
		for i, l := range c.Thermal {
			f := fmt.Sprintf("compare.thermal[%d]", i)
			switch {
			case !seen[l.Scenario]:
				return nil, bad(f+".scenario", fmt.Sprintf("%q is not a scenario of the manifest", l.Scenario))
			case limited[l.Scenario]:
				return nil, bad(f+".scenario", fmt.Sprintf("a second entry for %q", l.Scenario))
			case l.Reason == "":
				return nil, bad(f+".reason", "missing")
			case !(l.FirstStepMs > 0 && l.FirstStepMs <= 10000):
				return nil, bad(f+".first_step_ms", fmt.Sprintf("must be more than 0 and at most 10000, got %g", l.FirstStepMs))
			case !(l.MaxLevels >= 1 && l.MaxLevels <= 10):
				return nil, bad(f+".max_levels", fmt.Sprintf("must be 1 to 10, got %g", l.MaxLevels))
			}
			limited[l.Scenario] = true
			file, err := scenario.Load(filepath.Join(dir, "scenarios", l.Scenario+".json"))
			switch {
			case err != nil:
				return nil, bad(f, fmt.Sprintf("%s: %v", l.Scenario, err))
			case file.Plant == nil:
				return nil, bad(f+".scenario", fmt.Sprintf("scenario %s has no plant, so nothing heats up", l.Scenario))
			case l.FromMs <= 0 || l.FromMs >= file.EndMs:
				return nil, bad(f+".from_ms", fmt.Sprintf("must lie inside scenario %s (0 to %d), got %d", l.Scenario, file.EndMs, l.FromMs))
			}
		}
	}
	if m.Escape.Default == "" {
		m.Escape.Default = "1C"
	}
	for st, a := range m.Escape.States {
		if !clickRE.MatchString(a) {
			return nil, bad("escape.states."+st, fmt.Sprintf("%q is not click notation NC", a))
		}
	}
	if !clickRE.MatchString(m.Escape.Default) {
		return nil, bad("escape.default", fmt.Sprintf("%q is not click notation NC", m.Escape.Default))
	}

	var kf knownFile
	kpath := filepath.Join(root, Dir, "known-issues.toml")
	if _, err := os.Stat(kpath); err == nil {
		if err := strict(kpath, &kf); err != nil {
			return nil, apperr.Failed("invalid_argument", "suite/known-issues.toml: "+err.Error(), map[string]any{"file": "suite/known-issues.toml"})
		}
	}
	for i, k := range kf.Issues {
		if k.Target == "" || k.Scenario == "" || !invariants[k.Invariant] || k.Reason == "" || k.Reference == "" {
			return nil, apperr.Failed("invalid_argument",
				fmt.Sprintf("suite/known-issues.toml: issue[%d] needs target, scenario, a known invariant, reason and reference", i),
				map[string]any{"file": "suite/known-issues.toml", "index": i})
		}
		if k.Target == target {
			s.Known = append(s.Known, k)
		}
	}

	files, _ := filepath.Glob(filepath.Join(root, Dir, "replays", "*.toml"))
	sort.Strings(files)
	for _, f := range files {
		r, inv := loadReplay(root, f, target, seen)
		if inv == nil && r.Target == target && r.Invariant == invariant.Thermal && !thermal[r.Scenario] {
			rel, _ := filepath.Rel(root, f)
			inv = &InvalidReplay{Name: r.Name, File: rel, Field: "scenario", Msg: fmt.Sprintf("%q has no thermal entry in the manifest", r.Scenario)}
		}
		if inv != nil {
			if r.Target == "" || r.Target == target {
				s.Invalid = append(s.Invalid, *inv)
			}
			continue
		}
		if r.Target == target {
			s.Replays = append(s.Replays, r)
		}
	}
	return s, nil
}

func loadReplay(root, path, target string, scenarios map[string]bool) (Replay, *InvalidReplay) {
	var r Replay
	r.Name = strings.TrimSuffix(filepath.Base(path), ".toml")
	rel, _ := filepath.Rel(root, path)
	inv := func(field, msg string) (Replay, *InvalidReplay) {
		return r, &InvalidReplay{Name: r.Name, File: rel, Field: field, Msg: msg}
	}
	if err := strict(path, &r); err != nil {
		var sm *toml.StrictMissingError
		if errors.As(err, &sm) && len(sm.Errors) > 0 {
			return inv(strings.Join(sm.Errors[0].Key(), "."), "unknown field")
		}
		return inv("", err.Error())
	}
	switch {
	case r.Target == "":
		return inv("target", "missing")
	case r.Scenario == "":
		return inv("scenario", "missing")
	case !invariants[r.Invariant]:
		return inv("invariant", fmt.Sprintf("%q is not an invariant", r.Invariant))
	case r.Patch == "" || filepath.Base(r.Patch) != r.Patch:
		return inv("patch", "must name a file in suite/patches")
	case r.Direction != "forward" && r.Direction != "reverse":
		return inv("direction", `must be "forward" or "reverse"`)
	case r.Bug != "lock" && r.Bug != "patched":
		return inv("bug", `must be "lock" or "patched"`)
	case r.Reference == "":
		return inv("reference", "missing")
	}
	if _, err := os.Stat(filepath.Join(root, Dir, "patches", r.Patch)); err != nil {
		return inv("patch", "no file suite/patches/"+r.Patch)
	}
	if r.Target == target && !scenarios[r.Scenario] {
		return inv("scenario", fmt.Sprintf("%q is not a scenario of the target's manifest", r.Scenario))
	}
	return r, nil
}

// Has reports whether name is a scenario of the manifest or a replay
// (valid or not) of the target.
func (s *Suite) Has(name string) bool {
	for _, e := range s.Manifest.Scenarios {
		if e.Name == name {
			return true
		}
	}
	for _, r := range s.Replays {
		if r.Name == name {
			return true
		}
	}
	for _, r := range s.Invalid {
		if r.Name == name {
			return true
		}
	}
	return false
}
