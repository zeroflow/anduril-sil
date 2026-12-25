// SPDX-License-Identifier: GPL-3.0-or-later

package invariant

import (
	"fmt"

	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// Aux pin levels.
const (
	AuxOff  = 0 // output low, or a floating input
	AuxLow  = 1 // input with pull-up
	AuxHigh = 2 // output high
)

// Colour is the shown aux colour: the level of red, green and blue.
type Colour [3]int

// Dark reports whether every channel is off (a dark blink frame).
func (c Colour) Dark() bool { return c == Colour{} }

// Name is a short name: the lit channels, e.g. "gb" for cyan, with an
// upper-case letter for high.
func (c Colour) Name() string {
	s := ""
	for i, n := range "rgb" {
		switch c[i] {
		case AuxLow:
			s += string(n)
		case AuxHigh:
			s += string(n - 'a' + 'A')
		}
	}
	if s == "" {
		return "dark"
	}
	return s
}

// Hue is the set of lit channels, ignoring the drive level: the colour as
// the eye sees it. Blink modes alternate low and high drive of one hue.
func (c Colour) Hue() string {
	s := ""
	for i, n := range "rgb" {
		if c[i] != AuxOff {
			s += string(n)
		}
	}
	if s == "" {
		return "dark"
	}
	return s
}

func pinLevel(p plant.AuxPin, st *State) int {
	m := uint64(1) << p.Bit
	if uint64(st.V[p.Ch])&m == 0 {
		if p.Pull != "" && uint64(st.V[p.Pull])&m == 0 {
			return AuxOff // floating
		}
		return AuxLow
	}
	if uint64(st.V[p.Out])&m != 0 {
		return AuxHigh
	}
	return AuxOff
}

// AuxColour decodes the shown colour from a state.
func AuxColour(a *plant.Aux, st *State) Colour {
	return Colour{pinLevel(a.R, st), pinLevel(a.G, st), pinLevel(a.B, st)}
}

// Chatter window and start (sil-invariants "Aux colour does not chatter").
const (
	ChatterWindowUs = 60_000_000
	ChatterStartUs  = 60_000_000
)

// Change is a colour change at a sim time.
type Change struct {
	T        int64
	From, To Colour
}

// shown is a lit colour from a sim time on.
type shown struct {
	t int64
	c Colour
}

// colours lists the lit colours in time order. Dark frames are skipped, and
// with settleUs also colours that last at most that long: the pins of one
// colour are written one after the other.
func colours(lines []scenario.Line, a *plant.Aux, settleUs int64) []shown {
	var out []shown
	cur, open := shown{}, false
	flush := func(t int64) {
		if open && !cur.c.Dark() && (settleUs == 0 || t-cur.t > settleUs) {
			out = append(out, cur)
		}
	}
	Frames(lines, func(t int64, st *State) bool {
		if c := AuxColour(a, st); !open || c != cur.c {
			flush(t)
			cur, open = shown{t, c}, true
		}
		return true
	})
	if len(lines) > 0 {
		flush(lines[len(lines)-1].T)
	}
	return out
}

// AuxChanges lists the hue changes between lit colours up to endUs; the
// drive level is ignored, so a blink does not count.
func AuxChanges(lines []scenario.Line, a *plant.Aux, endUs, settleUs int64) []Change {
	var out []Change
	cs := colours(lines, a, settleUs)
	for i := 1; i < len(cs) && cs[i].t <= endUs; i++ {
		if cs[i].c.Hue() != cs[i-1].c.Hue() {
			out = append(out, Change{cs[i].t, cs[i-1].c, cs[i].c})
		}
	}
	return out
}

// CheckAuxChatter: from 60 s after the start until the scenario's end, no
// 60 s window holds more than one colour change.
func CheckAuxChatter(lines []scenario.Line, light *plant.Light, m Meta) Verdict {
	if light.Aux == nil {
		return Verdict{Invariant: AuxChatter, Scenario: m.Scenario, Status: NotApplicable, Msg: "the light model declares no aux pins"}
	}
	var ch []Change
	for _, c := range AuxChanges(lines, light.Aux, m.EndUs, m.SettleUs) {
		if c.T >= ChatterStartUs {
			ch = append(ch, c)
		}
	}
	worst, at := 0, 0
	for i := range ch {
		n := 0
		for j := i; j < len(ch) && ch[j].T < ch[i].T+ChatterWindowUs; j++ {
			n++
		}
		if n > worst {
			worst, at = n, i
		}
	}
	if worst <= 1 {
		v := pass(AuxChatter, m)
		v.Values = map[string]any{"changes": len(ch)}
		return v
	}
	names := []string{}
	for j := at; j < len(ch) && ch[j].T < ch[at].T+ChatterWindowUs; j++ {
		names = append(names, ch[j].To.Hue())
	}
	return Verdict{Invariant: AuxChatter, Scenario: m.Scenario, Status: Fail, T: ch[at+1].T,
		Values: map[string]any{"changes_in_window": worst, "changes": len(ch), "colours": names, "window_start_us": ch[at].T},
		Msg:    fmt.Sprintf("%d aux colour changes within 60 s from %.3f s (%s -> %v)", worst, float64(ch[at].T)/1e6, ch[at].From.Hue(), names)}
}

// SleepVoltageLimitUs is how long after a battery voltage step the shown
// colour may keep its old hue (sil-invariants "Sleep voltage is measured").
const SleepVoltageLimitUs = 10_000_000

// CheckSleepVoltage: in a scenario where the light sleeps with its aux LEDs
// in voltage colour and every scripted vbat step crosses a colour threshold,
// the shown hue changes within 10 s of each step. Dark frames are skipped.
// The first vbat value is the start, not a step. A trace without a step, or
// a step before any colour was shown, fails: nothing would be checked.
func CheckSleepVoltage(lines []scenario.Line, light *plant.Light, m Meta) Verdict {
	if light.Aux == nil {
		return Verdict{Invariant: SleepVolt, Scenario: m.Scenario, Status: NotApplicable, Msg: "the light model declares no aux pins"}
	}
	fail := func(t int64, vals map[string]any, msg string) Verdict {
		return Verdict{Invariant: SleepVolt, Scenario: m.Scenario, Status: Fail, T: t, Values: vals, Msg: msg}
	}
	type step struct {
		t int64
		v float64
	}
	var steps []step
	seen, last := false, 0.0
	for _, l := range lines {
		if l.K != "in" || l.Ch != "vbat" || l.T > m.EndUs {
			continue
		}
		if seen && l.V != last {
			steps = append(steps, step{l.T, l.V})
		}
		seen, last = true, l.V
	}
	if len(steps) == 0 {
		return fail(0, nil, "the scenario has no battery voltage step")
	}
	hues := colours(lines, light.Aux, m.SettleUs)
	for _, s := range steps {
		before, changed := "", false
		for _, h := range hues {
			switch {
			case h.t <= s.t:
				before = h.c.Hue()
			case h.t <= s.t+SleepVoltageLimitUs && before != "" && h.c.Hue() != before:
				changed = true
			}
		}
		if changed {
			continue
		}
		vals := map[string]any{"vbat": s.v, "colour": before}
		if before == "" {
			return fail(s.t, vals, fmt.Sprintf("no aux colour was shown before the step to %g V at %.3f s", s.v, float64(s.t)/1e6))
		}
		return fail(s.t, vals, fmt.Sprintf("the aux colour stayed %s for 10 s after the battery stepped to %g V at %.3f s", before, s.v, float64(s.t)/1e6))
	}
	v := pass(SleepVolt, m)
	v.Values = map[string]any{"steps": len(steps)}
	return v
}
