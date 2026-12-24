// SPDX-License-Identifier: GPL-3.0-or-later

package invariant

import (
	"fmt"

	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// Aux pin levels.
const (
	AuxOff  = 0 // output low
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

// AuxChanges lists the hue changes between lit frames up to endUs; dark
// frames are skipped and the drive level is ignored, so a blink does not
// count.
func AuxChanges(lines []scenario.Line, a *plant.Aux, endUs int64) []Change {
	var out []Change
	var last Colour
	seen := false
	Frames(lines, func(t int64, st *State) bool {
		if t > endUs {
			return false
		}
		c := AuxColour(a, st)
		if c.Dark() {
			return true
		}
		if seen && c.Hue() != last.Hue() {
			out = append(out, Change{t, last, c})
		}
		last, seen = c, true
		return true
	})
	return out
}

// CheckAuxChatter: from 60 s after the start until the scenario's end, no
// 60 s window holds more than one colour change.
func CheckAuxChatter(lines []scenario.Line, light *plant.Light, m Meta) Verdict {
	if light.Aux == nil {
		return Verdict{Invariant: AuxChatter, Scenario: m.Scenario, Status: NotApplicable, Msg: "the light model declares no aux pins"}
	}
	var ch []Change
	for _, c := range AuxChanges(lines, light.Aux, m.EndUs) {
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
