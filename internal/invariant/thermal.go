// SPDX-License-Identifier: GPL-3.0-or-later

package invariant

import (
	"fmt"

	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// CheckThermal: thermal regulation brings the MCU temperature (the plant's
// temp input) down to MaxC by ByMs and keeps it there until the scenario's
// end or until the light is off. A run that never gets hotter than MaxC, or
// whose light is off at ByMs, tests nothing and fails as inconclusive.
func CheckThermal(lines []scenario.Line, m Meta) Verdict {
	r := m.Regulated
	by := r.ByMs * 1000
	fail := func(t int64, temp, level float64, msg string) Verdict {
		return Verdict{Invariant: Thermal, Scenario: m.Scenario, Status: Fail, T: t, Msg: msg,
			Values: map[string]any{"temp_c": temp, "dbg.level": level, "max_c": r.MaxC}}
	}
	var temp, level, peak float64
	reached := false // the state at by has been judged
	judge := func(t int64) *Verdict {
		if temp > r.MaxC {
			v := fail(t, temp, level, fmt.Sprintf("the MCU is at %.4g C on level %g, above %g C at or after %.4g s", temp, level, r.MaxC, float64(by)/1e6))
			return &v
		}
		return nil
	}
	arrive := func() *Verdict {
		reached = true
		switch {
		case peak <= r.MaxC:
			v := fail(by, temp, level, fmt.Sprintf("inconclusive: the MCU reached only %.4g C before %.4g s, not more than %g C", peak, float64(by)/1e6, r.MaxC))
			return &v
		case level == 0:
			v := fail(by, temp, level, fmt.Sprintf("inconclusive: the light is off at %.4g s", float64(by)/1e6))
			return &v
		}
		return judge(by)
	}
	for _, l := range lines {
		if l.T > m.EndUs {
			break
		}
		if !reached && l.T > by {
			if v := arrive(); v != nil {
				return *v
			}
		}
		switch {
		case l.K == "in" && l.Ch == "temp":
			temp = l.V
			peak = max(peak, temp)
			if reached {
				if v := judge(l.T); v != nil {
					return *v
				}
			}
		case l.K == "out" && l.Ch == "dbg.level":
			level = l.V
			if reached && level == 0 {
				return pass(Thermal, m)
			}
		}
	}
	if !reached {
		if v := arrive(); v != nil {
			return *v
		}
	}
	return pass(Thermal, m)
}
