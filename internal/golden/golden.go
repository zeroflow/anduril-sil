// SPDX-License-Identifier: GPL-3.0-or-later

// Package golden projects scenario traces onto the channels that carry
// behaviour and compares them with checked-in goldens (design D7).
//
// The projection drops the clock prescaler, sleep, ADC and ADC reference
// channels (deny-list), then collapses frames: one line per channel per sim
// time with the last value, in the order of the channels' first appearance
// at that time. Goldens use the trace line format.
//
// On an emulated target code takes time, so every firmware change moves all
// later changes a little. Such a target compares with a time tolerance:
// per channel the same values in the same order, each near its golden time.
// Values that a channel holds for less than settleUs are dropped there,
// because a shift by one instruction decides whether two writes share a
// microsecond.
package golden

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// Denied reports whether the projection drops a channel. The ADC
// reference is reg.vref_adc0ref (avr32dd20) or reg.vref_adc0refsel (attiny1616);
// on the attiny1634 it is part of reg.admux.
func Denied(ch string) bool {
	switch ch {
	case "reg.clkpr", "reg.admux", "reg.adcsra", "reg.adcsrb", "dbg.voltage", "dbg.temperature":
		return true
	}
	return strings.HasPrefix(ch, "reg.clkctrl_") || ch == "sleep" ||
		strings.HasPrefix(ch, "reg.adc0_") || strings.HasPrefix(ch, "reg.vref_adc0ref")
}

// Project returns the golden form of a trace.
func Project(lines []scenario.Line) []byte {
	var b bytes.Buffer
	for i := 0; i < len(lines); {
		j := i
		for j < len(lines) && lines[j].T == lines[i].T {
			j++
		}
		// one sim time: last value per (kind, channel), first-appearance order
		type key struct{ k, ch string }
		var order []key
		last := map[key]scenario.Line{}
		for _, l := range lines[i:j] {
			if (l.K == "out" || l.K == "in") && Denied(l.Ch) {
				continue
			}
			k := key{l.K, l.Ch}
			if _, ok := last[k]; !ok {
				order = append(order, k)
			}
			last[k] = l
		}
		for _, k := range order {
			writeLine(&b, last[k])
		}
		i = j
	}
	return b.Bytes()
}

// settleUs is how long a value must last to count with a time tolerance.
const settleUs = 100

// settled drops the output values that last less than settleUs, and changes
// back to the value before them.
func settled(lines []scenario.Line) []scenario.Line {
	next := map[string]int64{} // time of the channel's next change, from the end
	drop := make([]bool, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		if l := lines[i]; l.K == "out" {
			t, ok := next[l.Ch]
			drop[i] = ok && t-l.T < settleUs
			next[l.Ch] = l.T
		}
	}
	type val struct {
		v float64
		s string
	}
	last := map[string]val{}
	var out []scenario.Line
	for i, l := range lines {
		if l.K == "out" {
			if old, ok := last[l.Ch]; drop[i] || (ok && old == val{l.V, l.S}) {
				continue
			}
			last[l.Ch] = val{l.V, l.S}
		}
		out = append(out, l)
	}
	return out
}

func q(s string) string { r, _ := json.Marshal(s); return string(r) }

func writeLine(b *bytes.Buffer, l scenario.Line) {
	switch {
	case l.K == "end":
		fmt.Fprintf(b, `{"t":%d,"k":"end","reason":%s,"status":%d}`+"\n", l.T, q(l.Reason), l.Status)
	case l.S != "":
		fmt.Fprintf(b, `{"t":%d,"k":%s,"ch":%s,"s":%s}`+"\n", l.T, q(l.K), q(l.Ch), q(l.S))
	default:
		fmt.Fprintf(b, `{"t":%d,"k":%s,"ch":%s,"v":%s}`+"\n", l.T, q(l.K), q(l.Ch), scenario.FormatV(l.V))
	}
}

// Mismatch describes how a projection differs from its golden.
type Mismatch struct {
	Channels []string `json:"channels"` // channels whose change sequences differ
	Got      []string `json:"got"`      // first differing lines of the run (up to 5)
	Want     []string `json:"want"`     // first differing lines of the golden (up to 5)
}

// MaxLines is how many differing lines a mismatch report shows per side.
const MaxLines = 5

// Compare compares a projection with a golden; nil means they match.
func Compare(got, want []byte) *Mismatch {
	if bytes.Equal(got, want) {
		return nil
	}
	g, w := split(got), split(want)
	gc, wc := byChannel(g), byChannel(w)
	m := &Mismatch{Channels: []string{}, Got: []string{}, Want: []string{}}
	seen := map[string]bool{}
	for _, side := range [][]string{g, w} {
		for _, l := range side {
			ch := chanOf(l)
			if seen[ch] {
				continue
			}
			seen[ch] = true
			if strings.Join(gc[ch], "\n") != strings.Join(wc[ch], "\n") {
				m.Channels = append(m.Channels, ch)
			}
		}
	}
	diff := map[string]bool{}
	for _, ch := range m.Channels {
		diff[ch] = true
	}
	// the first lines on differing channels that the other side lacks
	gs, ws := set(g), set(w)
	for _, l := range g {
		if diff[chanOf(l)] && !ws[l] && len(m.Got) < MaxLines {
			m.Got = append(m.Got, l)
		}
	}
	for _, l := range w {
		if diff[chanOf(l)] && !gs[l] && len(m.Want) < MaxLines {
			m.Want = append(m.Want, l)
		}
	}
	return m
}

// CompareTolerant compares per channel: the same values in the same order,
// each at most tolUs from its golden time. A mismatch shows the first
// differing change of each channel.
func CompareTolerant(got, want []byte, tolUs int64) *Mismatch {
	g, w := split(got), split(want)
	gc, wc := byChannel(g), byChannel(w)
	m := &Mismatch{Channels: []string{}, Got: []string{}, Want: []string{}}
	seen := map[string]bool{}
	for _, l := range append(append([]string{}, w...), g...) {
		ch := chanOf(l)
		if seen[ch] {
			continue
		}
		seen[ch] = true
		a, b := gc[ch], wc[ch]
		for i := range max(len(a), len(b)) {
			if i < len(a) && i < len(b) && near(a[i], b[i], tolUs) {
				continue
			}
			m.Channels = append(m.Channels, ch)
			if i < len(a) && len(m.Got) < MaxLines {
				m.Got = append(m.Got, a[i])
			}
			if i < len(b) && len(m.Want) < MaxLines {
				m.Want = append(m.Want, b[i])
			}
			break
		}
	}
	if len(m.Channels) == 0 {
		return nil
	}
	return m
}

// near: the lines are equal but for a time difference of at most tolUs.
func near(a, b string, tolUs int64) bool {
	ta, ra := splitTime(a)
	tb, rb := splitTime(b)
	return ra == rb && ta-tb <= tolUs && tb-ta <= tolUs
}

// splitTime splits a golden line {"t":N,... into N and the rest.
func splitTime(l string) (int64, string) {
	n, rest, _ := strings.Cut(strings.TrimPrefix(l, `{"t":`), ",")
	t, _ := strconv.ParseInt(n, 10, 64)
	return t, rest
}

func split(b []byte) []string {
	s := strings.TrimRight(string(b), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func set(ls []string) map[string]bool {
	m := map[string]bool{}
	for _, l := range ls {
		m[l] = true
	}
	return m
}

func chanOf(line string) string {
	var l struct {
		K  string `json:"k"`
		Ch string `json:"ch"`
	}
	_ = json.Unmarshal([]byte(line), &l)
	if l.Ch == "" {
		return l.K
	}
	return l.Ch
}

func byChannel(ls []string) map[string][]string {
	m := map[string][]string{}
	for _, l := range ls {
		ch := chanOf(l)
		m[ch] = append(m[ch], l)
	}
	return m
}

// Result is the outcome of one golden check.
type Result struct {
	Scenario string    `json:"scenario"`
	Status   string    `json:"status"` // match, mismatch, golden_missing, updated, update_failed
	Path     string    `json:"path"`   // relative to the suite directory
	Mismatch *Mismatch `json:"mismatch,omitempty"`
}

// Check compares the projection of lines with the golden at path, or with
// update rewrites it when it differs or is missing. rel is the path as
// reports show it. tolUs 0 compares byte for byte, more with that tolerance.
func Check(scen, path, rel string, lines []scenario.Line, tolUs int64, update bool) Result {
	compare := Compare
	if tolUs > 0 {
		lines = settled(lines)
		compare = func(got, want []byte) *Mismatch { return CompareTolerant(got, want, tolUs) }
	}
	got := Project(lines)
	r := Result{Scenario: scen, Path: rel}
	want, err := os.ReadFile(path)
	var diff *Mismatch
	if err == nil {
		diff = compare(got, want)
	}
	switch {
	case err == nil && diff == nil:
		r.Status = "match"
	case update:
		werr := os.MkdirAll(filepath.Dir(path), 0o755)
		if werr == nil {
			werr = os.WriteFile(path, got, 0o644)
		}
		r.Status = "updated"
		if werr != nil {
			r.Status = "update_failed"
		}
	case err != nil:
		r.Status = "golden_missing"
	default:
		r.Status = "mismatch"
		r.Mismatch = diff
	}
	return r
}
