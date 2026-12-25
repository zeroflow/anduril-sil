// SPDX-License-Identifier: GPL-3.0-or-later

// Package compare runs a target's scenarios on both of its backends, the
// host build and the AVR image, and compares the traces: the same values in
// the same order on every channel, each change within a time tolerance. The
// tolerance is a fixed part plus a share of the time the CPU was awake since
// the last button change, because the host build does not charge all of the
// firmware's code with time. It answers "is the bench right", where a suite
// run answers "is the firmware right".
package compare

import (
	"cmp"
	"encoding/json"
	"fmt"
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
	T         int64   `json:"t"`          // on the host build
	Us        int64   `json:"us"`         // AVR image minus host build
	AllowedUs int64   `json:"allowed_us"` // its tolerance
	Share     float64 `json:"share"`      // of the tolerance used, 1 is all of it
}

// Difference is the first change of a channel that is beyond the tolerance.
type Difference struct {
	Channel string  `json:"channel"`
	Kind    string  `json:"kind"`           // value, missing or time
	Host    *Change `json:"host,omitempty"` // nil: the host build has no such change
	AVR     *Change `json:"avr,omitempty"`
	Msg     string  `json:"msg"`
	Known   string  `json:"known,omitempty"` // the reason of the listed difference
}

// Traces compares the two traces of one scenario. With a plant only the
// state and the level count, because plant values react to microseconds. It
// returns the first difference of each channel, the largest shift and the
// shift that used most of its tolerance (nil without any change).
func Traces(host, avr []scenario.Line, withPlant bool, endUs int64, tol Tolerance) (diffs []Difference, largest, tightest *Shift) {
	h, a := changes(host, withPlant, tol.ShortUs), changes(avr, withPlant, tol.ShortUs)
	ha, aa := newAwake(host), newAwake(avr)
	buttons := buttonTimes(host)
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
			d := Difference{Channel: ch}
			if i < len(x) {
				d.Host = &x[i]
			}
			if i < len(y) {
				d.AVR = &y[i]
			}
			if d.Host == nil || d.AVR == nil {
				only, side := d.Host, "host build"
				if only == nil {
					only, side = d.AVR, "AVR image"
				}
				// later changes of this side lie even closer to the end
				if only.T+allowed(only.T) >= endUs {
					break
				}
				d.Kind = "missing"
				d.Msg = fmt.Sprintf("%s: only the %s has the change to %s at %s", ch, side, only.value(), sec(only.T))
				diffs = append(diffs, d)
				break
			}
			if d.Host.V != d.AVR.V || d.Host.S != d.AVR.S {
				d.Kind = "value"
				d.Msg = fmt.Sprintf("%s: change %d is %s at %s on the host build and %s at %s on the AVR image",
					ch, i+1, d.Host.value(), sec(d.Host.T), d.AVR.value(), sec(d.AVR.T))
				diffs = append(diffs, d)
				break
			}
			s := Shift{Channel: ch, T: d.Host.T, Us: d.AVR.T - d.Host.T, AllowedUs: allowed(min(d.Host.T, d.AVR.T))}
			s.Share = float64(abs(s.Us)) / float64(max(1, s.AllowedUs))
			if largest == nil || abs(s.Us) > abs(largest.Us) {
				largest = &s
			}
			if tightest == nil || s.Share > tightest.Share {
				tightest = &s
			}
			if abs(s.Us) > s.AllowedUs {
				d.Kind = "time"
				d.Msg = fmt.Sprintf("%s: the change to %s comes at %s on the host build and at %s on the AVR image, %.1f ms apart; %.1f ms are allowed",
					ch, d.Host.value(), sec(d.Host.T), sec(d.AVR.T), float64(abs(s.Us))/1000, float64(s.AllowedUs)/1000)
				diffs = append(diffs, d)
				break
			}
		}
	}
	// the earliest difference first: later ones often follow from it
	slices.SortStableFunc(diffs, func(x, y Difference) int { return cmp.Compare(x.at(), y.at()) })
	return diffs, largest, tightest
}

func (d Difference) at() int64 {
	switch {
	case d.Host == nil:
		return d.AVR.T
	case d.AVR == nil:
		return d.Host.T
	}
	return min(d.Host.T, d.AVR.T)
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
