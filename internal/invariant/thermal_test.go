// SPDX-License-Identifier: GPL-3.0-or-later

package invariant

import (
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/scenario"
)

func thermalTrace(levelOffS int64, temps ...float64) []scenario.Line {
	ls := []scenario.Line{{T: 1, K: "out", Ch: "dbg.level", V: 150}}
	for i, c := range temps {
		t := int64(i) * 1_000_000
		if t == levelOffS*1_000_000 {
			ls = append(ls, scenario.Line{T: t, K: "out", Ch: "dbg.level", V: 0})
		}
		ls = append(ls, scenario.Line{T: t + 2, K: "in", Ch: "temp", V: c})
	}
	return ls
}

func TestThermal(t *testing.T) {
	m := Meta{Scenario: "s", EndUs: 8_000_000, Regulated: &Regulated{MaxC: 50, ByMs: 4000}}
	for name, c := range map[string]struct {
		lines  []scenario.Line
		status string
		msg    string
		t      int64
	}{
		"holds":             {thermalTrace(-1, 25, 45, 55, 50, 50, 49, 48, 47), Pass, "", 0},
		"too hot at by":     {thermalTrace(-1, 25, 45, 55, 56, 49, 49, 49, 49), Fail, "above 50 C", 4_000_000},
		"hot again later":   {thermalTrace(-1, 25, 45, 55, 49, 49, 49, 53, 49), Fail, "53 C on level 150", 6_000_002},
		"never hot":         {thermalTrace(-1, 25, 30, 35, 40, 41, 42, 42, 42), Fail, "inconclusive", 4_000_000},
		"off before by":     {thermalTrace(2, 25, 55, 55, 49, 45, 40, 40, 40), Fail, "light is off", 4_000_000},
		"off, then hot":     {thermalTrace(5, 25, 55, 55, 49, 49, 49, 60, 60), Pass, "", 0},
		"after the end":     {append(thermalTrace(-1, 25, 55, 49, 49, 49, 49), scenario.Line{T: 8_500_000, K: "in", Ch: "temp", V: 70}), Pass, "", 0},
		"short, never past": {thermalTrace(-1, 25, 55), Fail, "above 50 C", 4_000_000},
	} {
		v := CheckThermal(c.lines, m)
		if v.Status != c.status || v.T != c.t || !strings.Contains(v.Msg, c.msg) {
			t.Errorf("%s: %+v, want %s %q at %d", name, v, c.status, c.msg, c.t)
		}
	}
	// only a marked scenario gets the check
	for _, v := range Check(thermalTrace(-1, 25), d3aa(false), Meta{Scenario: "s"}) {
		if v.Invariant == Thermal {
			t.Error("unmarked scenario has a thermal verdict")
		}
	}
}
