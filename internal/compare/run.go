// SPDX-License-Identifier: GPL-3.0-or-later

package compare

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
	"github.com/zeroflow/anduril-sil/internal/suite"
)

// Statuses of a scenario.
const (
	Same    = "same"
	Known   = "known" // only listed differences
	Differs = "differs"
	Failed  = "run_failed" // a run did not reach the end of the scenario
)

// EmulatorMedianUs is the limit for the median shift of a scenario between two
// emulators, which run the same instructions (change p9-yasimavr-default, D4).
// The host build charges no time for most code, so with it there is none.
const EmulatorMedianUs = 100

// Scenario is the outcome of one scenario.
type Scenario struct {
	Name        string       `json:"name"`
	Status      string       `json:"status"`
	Plant       bool         `json:"plant"` // only state and level were compared
	Msg         string       `json:"msg,omitempty"`
	Largest     *Shift       `json:"largest,omitempty"`   // the largest time difference
	Tightest    *Shift       `json:"tightest,omitempty"`  // the one that used most of its tolerance
	MedianUs    *int64       `json:"median_us,omitempty"` // half of the time differences are this large or larger
	Regulation  *Regulation  `json:"thermal,omitempty"`   // where the thermal limits applied
	Differences []Difference `json:"differences"`         // the first one of each channel
}

// Report is compare.json.
type Report struct {
	Target       string                   `json:"target"`
	Commit       string                   `json:"commit"`
	Backends     Sides                    `json:"-"`                  // the two sides
	Sides        []string                 `json:"backends,omitempty"` // the same, for two emulators
	ToleranceMs  float64                  `json:"tolerance_ms"`
	AwakePercent float64                  `json:"awake_percent"`
	CarryMs      float64                  `json:"carry_ms"`
	ShortUs      int64                    `json:"short_us"`
	MedianUs     int64                    `json:"median_allowed_us,omitempty"` // for two emulators
	Scenarios    []Scenario               `json:"scenarios"`
	Stale        []suite.ListedDifference `json:"stale"` // listed differences that did not occur
}

// Failures are the names of the scenarios that fail the comparison.
func (r *Report) Failures() []string {
	f := []string{}
	for _, s := range r.Scenarios {
		if s.Status == Differs || s.Status == Failed {
			f = append(f, s.Name)
		}
	}
	return f
}

// Largest is the largest time difference of all scenarios, with its scenario.
func (r *Report) Largest() (string, *Shift) {
	name, max := "", (*Shift)(nil)
	for _, s := range r.Scenarios {
		if s.Largest != nil && (max == nil || abs(s.Largest.Us) > abs(max.Us)) {
			name, max = s.Name, s.Largest
		}
	}
	return name, max
}

// Options configure a run.
type Options struct {
	Backends Sides             // the two sides, the first is the reference of the times
	Firmware map[string]string // backend to binary, both of one commit
	Library  plant.Library
	Only     string // run only this scenario
}

// Run compares the suite's scenarios on the two backends and writes
// compare.json, summary.md and traces/<backend>/<scenario>.ndjson to out.
// The manifest must have its [compare] table.
func Run(ctx context.Context, s *suite.Suite, out string, opt Options) (*Report, error) {
	set := s.Manifest.Compare
	r := &Report{Target: s.Manifest.Target, Commit: suite.CommitOf(opt.Firmware[opt.Backends[0]]), Backends: opt.Backends, ToleranceMs: set.ToleranceMs, AwakePercent: set.AwakePercent, CarryMs: set.CarryMs, ShortUs: set.ShortUs,
		Scenarios: []Scenario{}, Stale: []suite.ListedDifference{}}
	if c := suite.CommitOf(opt.Firmware[opt.Backends[1]]); c != r.Commit {
		return nil, fmt.Errorf("the firmware %s is of commit %q, the one %s of %q", opt.Backends.on(0), r.Commit, opt.Backends.on(1), c)
	}
	if opt.Backends != (Sides{"host", "avr"}) {
		r.Sides = opt.Backends[:]
	}
	if !slices.Contains(opt.Backends[:], "host") {
		r.MedianUs = EmulatorMedianUs
	}
	for _, e := range s.Manifest.Scenarios {
		if opt.Only == "" || opt.Only == e.Name {
			r.Scenarios = append(r.Scenarios, Scenario{Name: e.Name, Differences: []Difference{}})
		}
	}
	_ = os.RemoveAll(filepath.Join(out, "traces")) // no traces left over from an earlier run
	backends := opt.Backends
	for _, b := range backends {
		if err := os.MkdirAll(filepath.Join(out, "traces", b), 0o755); err != nil {
			return nil, err
		}
	}

	type result struct {
		lines []scenario.Line
		err   error
	}
	results := make([][2]result, len(r.Scenarios))
	files := make([]*scenario.Scenario, len(r.Scenarios))
	sem := make(chan struct{}, runtime.NumCPU())
	var wg sync.WaitGroup
	for i := range r.Scenarios {
		sc := &r.Scenarios[i]
		file, pc, err := s.LoadScenario(sc.Name, opt.Library)
		if err != nil {
			return nil, err
		}
		files[i], sc.Plant = file, pc != nil
		for j, b := range backends {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				var buf bytes.Buffer
				_, err := scenario.Run(ctx, opt.Firmware[b], file, &buf, scenario.Options{Plant: pc})
				if werr := os.WriteFile(filepath.Join(out, "traces", b, sc.Name+".ndjson"), buf.Bytes(), 0o644); err == nil {
					err = werr
				}
				var lines []scenario.Line
				if err == nil {
					lines, err = scenario.ReadTrace(buf.Bytes())
				}
				results[i][j] = result{lines, err}
			}()
		}
	}
	wg.Wait()

	used := map[int]bool{}
	for i := range r.Scenarios {
		sc := &r.Scenarios[i]
		sc.Status = Same
		for j, b := range backends {
			if err := results[i][j].err; err != nil {
				sc.Status = Failed
				sc.Msg = strings.TrimPrefix(sc.Msg+"; "+b+": "+err.Error(), "; ")
			}
		}
		if sc.Status == Failed {
			continue
		}
		tol := Tolerance{Us: int64(set.ToleranceMs * 1000), AwakePercent: set.AwakePercent, CarryUs: int64(set.CarryMs * 1000), ShortUs: set.ShortUs, MedianUs: r.MedianUs}
		for _, l := range set.Thermal {
			if l.Scenario == sc.Name {
				tol.Thermal = &Thermal{FromUs: l.FromMs * 1000, FirstUs: int64(l.FirstStepMs * 1000), Levels: l.MaxLevels}
			}
		}
		sc.Differences, sc.Largest, sc.Tightest, sc.Regulation, sc.MedianUs = Traces(backends, results[i][0].lines, results[i][1].lines, sc.Plant, files[i].EndMs*1000, tol)
		if sc.Differences == nil {
			sc.Differences = []Difference{}
		}
		for k := range sc.Differences {
			d := &sc.Differences[k]
			for n, l := range set.Differences {
				if covers(l, sc.Name, *d) {
					used[n], d.Known = true, l.Reason
				}
			}
			if d.Known == "" {
				sc.Status = Differs
			} else if sc.Status == Same {
				sc.Status = Known
			}
		}
	}
	for n, l := range set.Differences {
		if !used[n] && (opt.Only == "" || opt.Only == l.Scenario) {
			r.Stale = append(r.Stale, l)
		}
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(out, "compare.json"), append(b, '\n'), 0o644); err != nil {
		return nil, err
	}
	return r, os.WriteFile(filepath.Join(out, "summary.md"), []byte(Summary(r)), 0o644)
}

// covers tells whether l lists d. The first difference of a channel counts,
// so one before FromMs makes the scenario fail.
func covers(l suite.ListedDifference, name string, d Difference) bool {
	return d.Kind != "median" && l.Scenario == name && l.Channel == d.Channel && d.at() >= l.FromMs*1000
}

// Summary is summary.md.
func Summary(r *Report) string {
	var b strings.Builder
	title := r.Backends.name(0) + " against " + r.Backends.name(1)
	if r.Backends[0] == "host" {
		title = "H" + title[1:]
	}
	fmt.Fprintf(&b, "## %s: %s @ %.12s\n\n", title, r.Target, r.Commit)
	fmt.Fprintf(&b, "Tolerance: %g ms plus %g %% of the time awake since the last button change. "+
		"For %g ms after a button change, the tolerance from before it holds if it is larger. States shorter than %d us are left out.\n\n",
		r.ToleranceMs, r.AwakePercent, r.CarryMs, r.ShortUs)
	if r.MedianUs > 0 {
		fmt.Fprintf(&b, "The median of a scenario's time differences may be %d us.\n\n", r.MedianUs)
	}
	b.WriteString("| scenario | result | largest difference | at | channel | most of the tolerance used | median |\n|---|---|---:|---:|---|---:|---:|\n")
	for _, s := range r.Scenarios {
		res := s.Status
		if s.Plant {
			res += " (state and level)"
		}
		l, t := s.Largest, s.Tightest
		if l == nil {
			fmt.Fprintf(&b, "| `%s` | %s | - | - | - | - | - |\n", s.Name, res)
			continue
		}
		median := "-"
		if s.MedianUs != nil {
			median = fmt.Sprintf("%d us", *s.MedianUs)
		}
		fmt.Fprintf(&b, "| `%s` | %s | %+.1f ms | %.3f s | `%s` | %.0f %% (`%s` at %.3f s) | %s |\n",
			s.Name, res, float64(l.Us)/1000, float64(l.T)/1e6, l.Channel, t.Share*100, t.Channel, float64(t.T)/1e6, median)
	}
	title = "\n### Thermal regulation\n\n"
	for _, s := range r.Scenarios {
		if g := s.Regulation; g != nil {
			fmt.Fprintf(&b, "%s- `%s`, %.3f to %.3f s: first step-down %+.1f ms apart (%.0f ms allowed), levels at most %g apart (%g allowed), changes up to %+.1f ms (no limit)\n",
				title, s.Name, float64(g.FromUs)/1e6, float64(g.ToUs)/1e6, float64(g.FirstUs)/1000, float64(g.FirstMaxUs)/1000, g.Levels, g.LevelsMax, float64(g.LargestUs)/1000)
			title = ""
		}
	}
	section := func(title string, known bool) {
		first := true
		for _, s := range r.Scenarios {
			if s.Msg != "" && !known {
				if first {
					fmt.Fprintf(&b, "\n### %s\n\n", title)
				}
				first = false
				fmt.Fprintf(&b, "- `%s` did not run to its end: %s\n", s.Name, s.Msg)
			}
			for _, d := range s.Differences {
				if (d.Known != "") != known {
					continue
				}
				if first {
					fmt.Fprintf(&b, "\n### %s\n\n", title)
				}
				first = false
				fmt.Fprintf(&b, "- `%s`: %s", s.Name, d.Msg)
				if known {
					fmt.Fprintf(&b, " (%s)", d.Known)
				}
				b.WriteString("\n")
			}
		}
	}
	section("Differences", false)
	section("Known differences", true)
	if len(r.Stale) > 0 {
		b.WriteString("\n### Stale entries\n\n")
		for _, l := range r.Stale {
			fmt.Fprintf(&b, "- `%s` in `%s` did not differ from %g s on; remove it from the manifest's `compare.difference`\n", l.Channel, l.Scenario, float64(l.FromMs)/1000)
		}
	}
	return b.String()
}
