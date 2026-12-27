// SPDX-License-Identifier: GPL-3.0-or-later

// Package invariant decides the sil-invariants rules from a run's trace and
// the target's light model alone (design D5): no firmware runs here, so a
// verdict can be re-computed from stored files.
//
// Two views of a trace are used. A frame is the state of every channel
// after the last change at one sim time (several writes between two time
// points share a time); level, sleep and chatter are judged on frames.
// Power-off sequencing is about the order of writes inside one time, so it
// walks the lines in write order.
package invariant

import (
	"fmt"
	"sort"

	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// Names of the invariants, as reports show them.
const (
	LevelZero  = "level_zero"
	SleepOff   = "sleep_off"
	PowerOff   = "power_off"
	NeverStuck = "never_stuck"
	AuxChatter = "aux_chatter"
	SleepVolt  = "sleep_voltage"
	Thermal    = "thermal_regulation"
)

// Verdict statuses.
const (
	Pass          = "pass"
	Fail          = "fail"
	NotApplicable = "not_applicable"
)

// Verdict is the outcome of one invariant on one scenario. A failure names
// the sim time (µs) of the first violation and the values that break the
// rule.
type Verdict struct {
	Invariant string         `json:"invariant"`
	Scenario  string         `json:"scenario"`
	Status    string         `json:"status"`
	T         int64          `json:"t,omitempty"`
	Msg       string         `json:"msg,omitempty"`
	Values    map[string]any `json:"values,omitempty"`
}

// Meta is what the invariants need to know about the scenario.
type Meta struct {
	Scenario string
	EndUs    int64 // end of the scenario proper; the escape sequence follows
	Chatter  bool  // the scenario is marked for the aux chatter check
	// SleepVoltage: the scenario is marked for the sleep voltage check
	SleepVoltage bool
	// SettleUs: states that last at most this long do not count, for level
	// zero and aux colours, on a target whose code takes sim time between
	// writes that belong together
	SettleUs int64
	// LevelSettleUs replaces SettleUs for level zero when it is set
	LevelSettleUs int64
	// Regulated, when set: the scenario is marked for the thermal check
	Regulated *Regulated
}

// Regulated is what a scenario promises about its temperature: hotter than
// MaxC at some time before ByMs, and at most MaxC from then on.
type Regulated struct {
	MaxC float64 `toml:"max_c"`
	ByMs int64   `toml:"by_ms"`
}

// State is the value of every channel; strings hold string channels.
type State struct {
	V map[string]float64
	S map[string]string
}

func newState() *State { return &State{V: map[string]float64{}, S: map[string]string{}} }

func (s *State) apply(l scenario.Line) {
	if l.K != "out" {
		return
	}
	if l.S != "" {
		s.S[l.Ch] = l.S
	} else {
		s.V[l.Ch] = l.V
	}
}

// Frames calls fn with the state after the last change at each sim time
// that has an output change, in time order. fn must not keep st.
func Frames(lines []scenario.Line, fn func(t int64, st *State) bool) {
	st := newState()
	for i, l := range lines {
		st.apply(l)
		if l.K != "out" {
			continue
		}
		if i+1 < len(lines) && lines[i+1].T == l.T {
			continue
		}
		if !fn(l.T, st) {
			return
		}
	}
}

// Check runs every invariant that applies to the scenario. Verdicts come in
// a fixed order: level zero, sleep, power-off, never stuck, aux chatter,
// sleep voltage and thermal regulation (the last three only for marked
// scenarios).
func Check(lines []scenario.Line, light *plant.Light, m Meta) []Verdict {
	out := []Verdict{
		CheckLevelZero(lines, light, m),
		CheckSleepOff(lines, light, m),
		CheckPowerOff(lines, light, m),
		CheckNeverStuck(lines, m),
	}
	if m.Chatter {
		out = append(out, CheckAuxChatter(lines, light, m))
	}
	if m.SleepVoltage {
		out = append(out, CheckSleepVoltage(lines, light, m))
	}
	if m.Regulated != nil {
		out = append(out, CheckThermal(lines, m))
	}
	return out
}

func pass(name string, m Meta) Verdict {
	return Verdict{Invariant: name, Scenario: m.Scenario, Status: Pass}
}

// regsOf lists the channels the light model reads, with their values.
func regsOf(light *plant.Light, st *State) map[string]any {
	out := map[string]any{}
	for _, ch := range light.Outputs() {
		out[ch] = st.V[ch]
	}
	return out
}

// CheckLevelZero: at every frame where dbg.level is 0 the commanded LED
// current is 0. A disagreement of at most LevelSettleUs or else SettleUs is no
// violation.
func CheckLevelZero(lines []scenario.Line, light *plant.Light, m Meta) Verdict {
	if m.LevelSettleUs > 0 {
		m.SettleUs = m.LevelSettleUs
	}
	v := pass(LevelZero, m)
	var open *Verdict // a disagreement that has not lasted long enough yet
	lasted := func(t int64) bool {
		if open != nil && t-open.T > m.SettleUs {
			v = *open
		}
		return v.Status == Fail
	}
	Frames(lines, func(t int64, st *State) bool {
		if lasted(t) {
			return false
		}
		if st.V["dbg.level"] != 0 {
			open = nil
			return true
		}
		if i := plant.Commanded(light, st.V); i != 0 {
			vals := regsOf(light, st)
			vals["dbg.level"] = 0.0
			vals["current_a"] = i
			if open == nil {
				open = &Verdict{Invariant: LevelZero, Scenario: m.Scenario, Status: Fail, T: t, Values: vals,
					Msg: fmt.Sprintf("dbg.level is 0 but the commanded LED current is %.4g A", i)}
			}
			if m.SettleUs == 0 {
				v = *open
				return false
			}
			return true
		}
		open = nil
		return true
	})
	if len(lines) > 0 {
		lasted(lines[len(lines)-1].T)
	}
	return v
}

func holds(p plant.Pin, v float64) bool { return (uint64(v)&(1<<p.Bit) != 0) == (p.Level == 1) }

func sortedEnable(light *plant.Light) []string {
	names := make([]string, 0, len(light.Enable))
	for n := range light.Enable {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// CheckSleepOff: in standby or power-down the boost enable pin (if the
// light model declares one) is inactive and the commanded LED current is 0.
// Other enable pins may rest at their enabling level (the D3AA's IN- NFET
// is released whenever the light is idle).
func CheckSleepOff(lines []scenario.Line, light *plant.Light, m Meta) Verdict {
	v := pass(SleepOff, m)
	Frames(lines, func(t int64, st *State) bool {
		if s := st.V["sleep"]; s != 2 && s != 3 {
			return true
		}
		if p, ok := light.Enable[BoostPin]; ok && holds(p, st.V[p.Ch]) {
			v = Verdict{Invariant: SleepOff, Scenario: m.Scenario, Status: Fail, T: t,
				Values: map[string]any{"sleep": st.V["sleep"], p.Ch: st.V[p.Ch], "pin": BoostPin},
				Msg:    fmt.Sprintf("enable pin %s (%s bit %d) is active during sleep %g", BoostPin, p.Ch, p.Bit, st.V["sleep"])}
			return false
		}
		if i := plant.Commanded(light, st.V); i != 0 {
			v = Verdict{Invariant: SleepOff, Scenario: m.Scenario, Status: Fail, T: t,
				Values: map[string]any{"sleep": st.V["sleep"], "current_a": i},
				Msg:    fmt.Sprintf("commanded LED current %.4g A during sleep", i)}
			return false
		}
		return true
	})
	return v
}

// CheckPowerOff: with a clamp declared, every enable pin other than the
// clamp's own goes from active to inactive only while the clamp is at its
// clamping level, in write order.
func CheckPowerOff(lines []scenario.Line, light *plant.Light, m Meta) Verdict {
	if light.Clamp == nil {
		return Verdict{Invariant: PowerOff, Scenario: m.Scenario, Status: NotApplicable, Msg: "the light model declares no clamp"}
	}
	c := light.Clamp.Pin
	v := pass(PowerOff, m)
	st := newState()
	for _, l := range lines {
		if l.K != "out" || l.S != "" {
			continue
		}
		before := st.V[l.Ch]
		st.apply(l)
		for _, n := range sortedEnable(light) {
			p := light.Enable[n]
			if p.Ch != l.Ch || (p.Ch == c.Ch && p.Bit == c.Bit) {
				continue
			}
			if holds(p, before) && !holds(p, l.V) && !holds(c, st.V[c.Ch]) {
				return Verdict{Invariant: PowerOff, Scenario: m.Scenario, Status: Fail, T: l.T,
					Values: map[string]any{"pin": n, l.Ch: l.V, c.Ch: st.V[c.Ch]},
					Msg: fmt.Sprintf("%s (%s bit %d) turned off while the clamp (%s bit %d) was released",
						n, p.Ch, p.Bit, c.Ch, c.Bit)}
			}
		}
	}
	return v
}

// StuckLimitUs is how long after the scenario's end dbg.state may take to
// reach off_state.
const StuckLimitUs = 30_000_000

// BoostPin is the light model's enable pin that powers the LED stage; sleep
// off checks it.
const BoostPin = "boost"

// CheckNeverStuck: dbg.state is off_state at some time within 30 s after
// the scenario's end (while the escape sequence runs).
func CheckNeverStuck(lines []scenario.Line, m Meta) Verdict {
	state := ""
	for _, l := range lines {
		if l.T > m.EndUs+StuckLimitUs {
			break
		}
		if l.K == "out" && l.Ch == "dbg.state" {
			state = l.S
		}
		if l.T >= m.EndUs && state == "off_state" {
			return pass(NeverStuck, m)
		}
	}
	return Verdict{Invariant: NeverStuck, Scenario: m.Scenario, Status: Fail, T: m.EndUs + StuckLimitUs,
		Values: map[string]any{"dbg.state": state},
		Msg:    fmt.Sprintf("dbg.state stayed in %s; no off_state within 30 s after the scenario", orNone(state))}
}

func orNone(s string) string {
	if s == "" {
		return "(no state)"
	}
	return s
}
