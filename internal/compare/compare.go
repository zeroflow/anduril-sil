// SPDX-License-Identifier: GPL-3.0-or-later

// Package compare runs a target's scenarios on two of its backends, the host
// build and the AVR image or two emulators, and compares the traces: the same
// values in the same order on every channel, each change within a time
// tolerance. The tolerance is a fixed part plus a share of the time the CPU was
// awake since the last button change, because the host build does not charge
// all of the firmware's code with time, and two emulators drift apart. It answers "is the bench right", where a suite
// run answers "is the firmware right".
package compare

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/zeroflow/anduril-sil/internal/golden"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// Tolerance is what a change may differ in time.
type Tolerance struct {
	Us           int64   // fixed part
	AwakePercent float64 // of the time awake since the last button change
	// CarryUs: for this long after a button change, the tolerance that
	// applied right before it still holds if it is larger. Something that
	// runs on over a press keeps the drift it had.
	CarryUs int64
	// ShortUs: states that last less are left out on both sides. Code takes
	// time on the AVR image between writes that share one sim time on the host.
	ShortUs int64
	Thermal *Thermal // nil: every change has the time limit above
	// MedianUs: the median of all shifts of a scenario may be so large; 0: no
	// limit. One small shift can grow to a PWM period and more, so the limits
	// above are wide; a systematic error moves most changes.
	MedianUs int64
}

// Thermal are the limits of dbg.level while the thermal regulation sets the
// level: from the first step-down after FromUs to the next button change. The
// same values must come in the same order as everywhere, but apart from the
// first step their times are free as long as the levels stay close.
type Thermal struct {
	FromUs  int64
	FirstUs int64   // the first step-down may be so far apart
	Levels  float64 // the levels may be so far apart at any time
}

// Regulation is what the thermal limits were applied to.
type Regulation struct {
	FromUs     int64   `json:"from_us"` // the earlier first step-down
	ToUs       int64   `json:"to_us"`   // the next button change
	FirstUs    int64   `json:"first_us"`
	FirstMaxUs int64   `json:"first_allowed_us"`
	LargestUs  int64   `json:"largest_us"` // of all its changes; not limited
	Levels     float64 `json:"levels"`
	LevelsMax  float64 `json:"levels_allowed"`
}

// Change is a value that a channel takes at a time.
type Change struct {
	T int64   `json:"t"`
	V float64 `json:"v"`
	S string  `json:"s,omitempty"`
}

func (c Change) value() string {
	if c.S != "" {
		return c.S
	}
	return scenario.FormatV(c.V)
}

// Shift is the time difference of one change on the two sides.
type Shift struct {
	Channel   string  `json:"channel"`
	T         int64   `json:"t"`          // on the first side
	Us        int64   `json:"us"`         // second side minus first side
	AllowedUs int64   `json:"allowed_us"` // its tolerance
	Share     float64 `json:"share"`      // of the tolerance used, 1 is all of it
}

// Difference is the first change of a channel that is beyond the tolerance.
type Difference struct {
	Channel string // empty for a median
	Kind    string // value, missing, time, level or median
	Sides   Sides
	A, B    *Change // on the first and the second side; nil: no such change there
	Msg     string
	Known   string // the reason of the listed difference
}

// MarshalJSON names the two changes by their backends.
func (d Difference) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	sep := "{"
	add := func(key string, v any, leave bool) (err error) {
		if leave {
			return nil
		}
		k, _ := json.Marshal(key)
		j, err := json.Marshal(v)
		b.WriteString(sep + string(k) + ":" + string(j))
		sep = ","
		return err
	}
	err := errors.Join(add("channel", d.Channel, d.Channel == ""), add("kind", d.Kind, false), add(d.Sides[0], d.A, d.A == nil),
		add(d.Sides[1], d.B, d.B == nil), add("msg", d.Msg, false), add("known", d.Known, d.Known == ""))
	b.WriteString("}")
	return b.Bytes(), err
}

// Sides are the names of the two backends.
type Sides [2]string

func (s Sides) name(i int) string {
	switch s[i] {
	case "host":
		return "host build"
	case "avr":
		return "AVR image"
	}
	return s[i]
}

// the is the side as a subject, on where something happens.
func (s Sides) the(i int) string {
	if n := s.name(i); n != s[i] {
		return "the " + n
	}
	return s[i]
}

func (s Sides) on(i int) string {
	if n := s.name(i); n != s[i] {
		return "on the " + n
	}
	return "in " + s[i]
}

// Traces compares the two traces of one scenario, from the backends sides. With a plant only the
// state and the level count, because plant values react to microseconds. It
// returns the first difference of each channel, the largest shift and the
// shift that used most of its tolerance (nil without any change), and what
// tol.Thermal was applied to (nil without it), and the median of the shifts' sizes
// (nil without any change).
func Traces(sides Sides, first, second []scenario.Line, withPlant bool, endUs int64, tol Tolerance) (diffs []Difference, largest, tightest *Shift, reg *Regulation, median *int64) {
	var shifts []int64
	h, a := changes(first, withPlant, tol.ShortUs), changes(second, withPlant, tol.ShortUs)
	ha, aa := newAwake(first), newAwake(second)
	buttons := buttonTimes(first)
	// from the last button change before t; both sides get the same inputs
	own := func(t int64) int64 {
		since := int64(0)
		if i, _ := slices.BinarySearch(buttons, t); i > 0 {
			since = buttons[i-1]
		}
		return tol.Us + int64(tol.AwakePercent/100*float64(min(ha.between(since, t), aa.between(since, t))))
	}
	allowed := func(t int64) int64 {
		most := own(t)
		i, _ := slices.BinarySearch(buttons, t)
		for i--; i >= 0 && t-buttons[i] <= tol.CarryUs; i-- {
			most = max(most, own(buttons[i])) // no chain: what a change carries ends CarryUs after it
		}
		return most
	}
	const level = "dbg.level"
	step := -1 // index of the first thermal step-down
	if th := tol.Thermal; th != nil {
		reg = &Regulation{ToUs: endUs, FirstMaxUs: th.FirstUs, LevelsMax: th.Levels}
		if i := sort.Search(len(buttons), func(i int) bool { return buttons[i] > th.FromUs }); i < len(buttons) {
			reg.ToUs = buttons[i]
		}
		i, j := stepDown(h[level], th.FromUs, reg.ToUs), stepDown(a[level], th.FromUs, reg.ToUs)
		if i < 0 || i != j {
			// without the same first step on both sides the usual limits hold
			msg := fmt.Sprintf("%s: no first thermal step-down on both sides between %s and %s", level, sec(th.FromUs), sec(reg.ToUs))
			diffs = append(diffs, Difference{Channel: level, Kind: "missing", Sides: sides, A: &Change{T: th.FromUs}, Msg: msg})
			reg = nil
		} else {
			step = i
			reg.FromUs = min(h[level][i].T, a[level][i].T)
			reg.FirstUs = a[level][i].T - h[level][i].T
		}
	}
	names := map[string]bool{}
	for ch := range h {
		names[ch] = true
	}
	for ch := range a {
		names[ch] = true
	}
	order := make([]string, 0, len(names))
	for ch := range names {
		order = append(order, ch)
	}
	sort.Strings(order)
	for _, ch := range order {
		x, y := h[ch], a[ch]
		for i := range max(len(x), len(y)) {
			d := Difference{Channel: ch, Sides: sides}
			if i < len(x) {
				d.A = &x[i]
			}
			if i < len(y) {
				d.B = &y[i]
			}
			if d.A == nil || d.B == nil {
				only, side := d.A, sides.the(0)
				if only == nil {
					only, side = d.B, sides.the(1)
				}
				// later changes of this side lie even closer to the end
				if only.T+allowed(only.T) >= endUs {
					break
				}
				d.Kind = "missing"
				d.Msg = fmt.Sprintf("%s: only %s has the change to %s at %s", ch, side, only.value(), sec(only.T))
				diffs = append(diffs, d)
				break
			}
			if d.A.V != d.B.V || d.A.S != d.B.S {
				d.Kind = "value"
				d.Msg = fmt.Sprintf("%s: change %d is %s at %s %s and %s at %s %s",
					ch, i+1, d.A.value(), sec(d.A.T), sides.on(0), d.B.value(), sec(d.B.T), sides.on(1))
				diffs = append(diffs, d)
				break
			}
			s := Shift{Channel: ch, T: d.A.T, Us: d.B.T - d.A.T, AllowedUs: allowed(min(d.A.T, d.B.T))}
			if ch == level && reg != nil && i >= step && max(d.A.T, d.B.T) < reg.ToUs {
				if abs(s.Us) > abs(reg.LargestUs) {
					reg.LargestUs = s.Us
				}
				if i > step {
					continue // the distance of the levels counts, below
				}
				s.AllowedUs = reg.FirstMaxUs
			}
			shifts = append(shifts, abs(s.Us))
			s.Share = float64(abs(s.Us)) / float64(max(1, s.AllowedUs))
			if largest == nil || abs(s.Us) > abs(largest.Us) {
				largest = &s
			}
			if tightest == nil || s.Share > tightest.Share {
				tightest = &s
			}
			if abs(s.Us) > s.AllowedUs {
				d.Kind = "time"
				d.Msg = fmt.Sprintf("%s: the change to %s comes at %s %s and at %s %s, %.1f ms apart; %.1f ms are allowed",
					ch, d.A.value(), sec(d.A.T), sides.on(0), sec(d.B.T), sides.on(1), float64(abs(s.Us))/1000, float64(s.AllowedUs)/1000)
				diffs = append(diffs, d)
				break
			}
		}
	}
	if reg != nil {
		var d *Difference
		if reg.Levels, d = levelGap(sides, h[level], a[level], reg.FromUs, reg.ToUs, reg.LevelsMax); d != nil &&
			!slices.ContainsFunc(diffs, func(x Difference) bool { return x.Channel == level }) {
			diffs = append(diffs, *d)
		}
	}
	// the earliest difference first: later ones often follow from it
	slices.SortStableFunc(diffs, func(x, y Difference) int { return cmp.Compare(x.at(), y.at()) })
	if len(shifts) > 0 {
		slices.Sort(shifts)
		median = &shifts[len(shifts)/2]
		if tol.MedianUs > 0 && *median > tol.MedianUs {
			diffs = append(diffs, Difference{Kind: "median", Sides: sides,
				Msg: fmt.Sprintf("half of its %d changes are %d us or more apart; %d us are allowed", len(shifts), *median, tol.MedianUs)})
		}
	}
	return diffs, largest, tightest, reg, median
}

// stepDown is the index of the first change after from and before to that
// lowers the level, -1 without one.
func stepDown(c []Change, from, to int64) int {
	for i := 1; i < len(c) && c[i].T < to; i++ {
		if c[i].T >= from && c[i].V < c[i-1].V {
			return i
		}
	}
	return -1
}

// levelGap is the largest distance of the two levels in from <= t < to, and
// the first difference beyond most.
func levelGap(sides Sides, h, a []Change, from, to int64, most float64) (gap float64, d *Difference) {
	i, j := -1, -1 // the change that holds on each side
	for {
		t := to
		if i+1 < len(h) {
			t = min(t, h[i+1].T)
		}
		if j+1 < len(a) {
			t = min(t, a[j+1].T)
		}
		// i and j hold up to t
		if i >= 0 && j >= 0 && t > from {
			g := math.Abs(h[i].V - a[j].V)
			gap = max(gap, g)
			if g > most && d == nil {
				at := max(from, h[i].T, a[j].T)
				d = &Difference{Channel: "dbg.level", Kind: "level", Sides: sides, A: &h[i], B: &a[j],
					Msg: fmt.Sprintf("dbg.level: at %s the level is %s %s and %s %s; %g levels are allowed in thermal regulation",
						sec(at), h[i].value(), sides.on(0), a[j].value(), sides.on(1), most)}
			}
		}
		if t >= to {
			return gap, d
		}
		for i+1 < len(h) && h[i+1].T == t {
			i++
		}
		for j+1 < len(a) && a[j+1].T == t {
			j++
		}
	}
}

func (d Difference) at() int64 {
	switch {
	case d.A == nil:
		return d.B.T
	case d.B == nil:
		return d.A.T
	}
	return min(d.A.T, d.B.T)
}

func sec(us int64) string { return fmt.Sprintf("%.6f s", float64(us)/1e6) }

func abs(v int64) int64 { return max(v, -v) }

// changes returns what each compared channel changes to, without the states
// shorter than shortUs and without changes to the value it already has.
func changes(lines []scenario.Line, withPlant bool, shortUs int64) map[string][]Change {
	all := map[string][]Change{}
	for _, l := range lines {
		if l.K != "out" || golden.Denied(l.Ch) || (withPlant && l.Ch != "dbg.state" && l.Ch != "dbg.level") {
			continue
		}
		all[l.Ch] = append(all[l.Ch], Change{T: l.T, V: l.V, S: l.S})
	}
	for ch, c := range all {
		var kept []Change
		for i, x := range c {
			if i+1 < len(c) && c[i+1].T-x.T < shortUs {
				continue
			}
			if n := len(kept); n > 0 && kept[n-1].V == x.V && kept[n-1].S == x.S {
				continue
			}
			kept = append(kept, x)
		}
		all[ch] = kept
	}
	return all
}

// buttonTimes are the times at which the button input changes.
func buttonTimes(lines []scenario.Line) []int64 {
	var t []int64
	last := 0.0
	for _, l := range lines {
		if l.K == "in" && l.Ch == "button" && l.V != last {
			t, last = append(t, l.T), l.V
		}
	}
	return t
}

// awake knows how long the CPU was awake: not in standby or power-down.
type awake struct {
	t   []int64 // changes of the sleep channel
	on  []bool  // awake from there on
	sum []int64 // time awake up to there
}

func newAwake(lines []scenario.Line) *awake {
	a := &awake{t: []int64{0}, on: []bool{true}, sum: []int64{0}}
	for _, l := range lines {
		if l.K == "out" && l.Ch == "sleep" {
			a.sum = append(a.sum, a.until(l.T))
			a.t, a.on = append(a.t, l.T), append(a.on, l.V == 0)
		}
	}
	return a
}

func (a *awake) until(t int64) int64 {
	i := sort.Search(len(a.t), func(i int) bool { return a.t[i] > t }) - 1
	if a.on[i] {
		return a.sum[i] + t - a.t[i]
	}
	return a.sum[i]
}

func (a *awake) between(from, to int64) int64 { return a.until(to) - a.until(from) }

// MarshalJSON writes a string channel's value (dbg.state) without a number.
func (c Change) MarshalJSON() ([]byte, error) {
	if c.S != "" {
		return json.Marshal(map[string]any{"t": c.T, "s": c.S})
	}
	return json.Marshal(map[string]any{"t": c.T, "v": c.V})
}
