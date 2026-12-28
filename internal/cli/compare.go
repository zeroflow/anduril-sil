// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/compare"
	"github.com/zeroflow/anduril-sil/internal/lifecycle"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/suite"
)

// CompareCmd is `asil compare`: two backends of a target against each other.
type CompareCmd struct {
	Target   string   `required:"" help:"Target with two backends, whose suite's scenarios run on both."`
	Out      string   `required:"" help:"Directory for compare.json, summary.md and traces/."`
	Only     string   `help:"Compare only this scenario."`
	Backends []string `placeholder:"A,B" help:"The two backends (default: host and avr where the target has them, else yasimavr and simavr)."`
}

// CompareResult is what `asil compare` prints when the backends agree.
type CompareResult struct {
	Target    string        `json:"target"`
	Commit    string        `json:"commit"`
	Backends  []string      `json:"backends"`
	Scenarios int           `json:"scenarios"`
	Known     []string      `json:"known"` // scenarios with listed differences
	Largest   *LargestShift `json:"largest"`
	Report    string        `json:"report"`
}

// LargestShift is the largest time difference of the comparison.
type LargestShift struct {
	Scenario string  `json:"scenario"`
	Channel  string  `json:"channel"`
	T        int64   `json:"t"`
	Ms       float64 `json:"ms"` // second backend minus first
}

// sides are the two backends to compare: --backends, or the target's first
// two. Load takes the first one because a comparison needs neither goldens
// nor a settle time.
func (c *CompareCmd) sides(env *runEnv, has []string) (compare.Sides, error) {
	want := c.Backends
	if len(want) == 0 {
		if len(has) == 0 { // no such target, or no backend for its chip: the next steps say so
			return compare.Sides{lifecycle.BackendHost, lifecycle.BackendAVR}, nil
		}
		if want = has; len(has) < 2 {
			return compare.Sides{}, apperr.Failed("backend_unavailable", "target "+c.Target+" has only the backend "+strings.Join(has, "")+"; a comparison needs two",
				map[string]any{"target": c.Target, "available": has})
		}
		want = want[:2]
	}
	if len(want) != 2 {
		return compare.Sides{}, apperr.Failed("invalid_argument", "--backends needs two names, got "+strings.Join(want, ","), map[string]any{"backends": want})
	}
	var s compare.Sides
	for i, w := range want {
		b, err := lifecycle.ResolveBackend(env.context, "", c.Target, w)
		if err != nil {
			return s, err
		}
		s[i] = b
	}
	if s[0] == s[1] {
		return s, apperr.Failed("invalid_argument", "--backends names "+s[0]+" twice for "+c.Target, map[string]any{"backends": want})
	}
	return s, nil
}

// Run implements `asil compare`.
func (c *CompareCmd) Run(env *runEnv) error {
	repo, err := lifecycle.RepoRoot()
	if err != nil {
		return err
	}
	backends, err := lifecycle.Backends(env.context, c.Target)
	if err != nil {
		return err
	}
	sides, err := c.sides(env, backends)
	if err != nil {
		return err
	}
	s, err := suite.Load(repo, c.Target, sides[0], backends)
	if err != nil {
		return err
	}
	if s.Manifest.Compare == nil {
		file := filepath.Join(suite.Dir, c.Target, "suite.toml")
		return apperr.Failed("invalid_argument", file+": compare: missing; asil compare needs tolerance_ms and awake_percent", map[string]any{"file": file, "field": "compare"})
	}
	if c.Only != "" && !slices.ContainsFunc(s.Manifest.Scenarios, func(e suite.ScenarioEntry) bool { return e.Name == c.Only }) {
		return apperr.Failed("invalid_argument", "--only "+c.Only+" names no scenario of the suite", map[string]any{"only": c.Only, "target": c.Target})
	}
	out, _ := filepath.Abs(c.Out)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return apperr.Failed("invalid_argument", "cannot create --out: "+err.Error(), map[string]any{"out": c.Out})
	}
	tmp, err := os.MkdirTemp("", "asil-compare-")
	if err != nil {
		return apperr.Infra("internal", "cannot create a temp directory: "+err.Error(), nil)
	}
	defer os.RemoveAll(tmp)
	fw := map[string]string{}
	for _, b := range sides {
		if fw[b], err = lifecycle.ResolveFirmware(env.context, "", c.Target, b, filepath.Join(tmp, b+".log")); err != nil {
			return err
		}
	}
	r, err := compare.Run(env.context, s, out, compare.Options{Backends: sides, Firmware: fw, Library: plant.Library{Root: repo}, Only: c.Only})
	if err != nil {
		return err
	}
	report := filepath.Join(out, "compare.json")
	if f := r.Failures(); len(f) > 0 || len(r.Stale) > 0 {
		var msg []string
		if len(f) > 0 {
			msg = append(msg, strconv.Itoa(len(f))+" scenario(s) differ: "+strings.Join(f, ", "))
		}
		for _, l := range r.Stale {
			msg = append(msg, "stale entry: "+l.Channel+" in "+l.Scenario+" does not differ")
		}
		return apperr.Failed("backends_differ", strings.Join(msg, "; ")+"; see "+filepath.Join(out, "summary.md"),
			map[string]any{"scenarios": f, "stale": r.Stale, "report": report, "target": r.Target, "commit": r.Commit})
	}
	res := CompareResult{Target: r.Target, Commit: r.Commit, Backends: sides[:], Scenarios: len(r.Scenarios), Known: []string{}, Report: report}
	for _, sc := range r.Scenarios {
		if sc.Status == compare.Known {
			res.Known = append(res.Known, sc.Name)
		}
	}
	if name, l := r.Largest(); l != nil {
		res.Largest = &LargestShift{Scenario: name, Channel: l.Channel, T: l.T, Ms: float64(l.Us) / 1000}
	}
	env.result = res
	return nil
}
