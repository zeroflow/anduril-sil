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

// CompareCmd is `asil compare`: both backends of a target against each other.
type CompareCmd struct {
	Target string `required:"" help:"Target with a host build and an AVR image, whose suite's scenarios run on both."`
	Out    string `required:"" help:"Directory for compare.json, summary.md and traces/."`
	Only   string `help:"Compare only this scenario."`
}

// CompareResult is what `asil compare` prints when the backends agree.
type CompareResult struct {
	Target    string        `json:"target"`
	Commit    string        `json:"commit"`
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
	Ms       float64 `json:"ms"` // AVR image minus host build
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
	for _, b := range []string{lifecycle.BackendHost, lifecycle.BackendAVR} {
		if len(backends) > 0 && !slices.Contains(backends, b) {
			return apperr.Failed("backend_unavailable", "target "+c.Target+" has no "+b+" backend, only "+strings.Join(backends, ", ")+"; a comparison needs both",
				map[string]any{"target": c.Target, "backend": b, "available": backends})
		}
	}
	s, err := suite.Load(repo, c.Target, lifecycle.BackendHost, backends)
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
	for _, b := range []string{lifecycle.BackendHost, lifecycle.BackendAVR} {
		if fw[b], err = lifecycle.ResolveFirmware(env.context, "", c.Target, b, filepath.Join(tmp, b+".log")); err != nil {
			return err
		}
	}
	r, err := compare.Run(env.context, s, out, compare.Options{Firmware: fw, Library: plant.Library{Root: repo}, Only: c.Only})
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
	res := CompareResult{Target: r.Target, Commit: r.Commit, Scenarios: len(r.Scenarios), Known: []string{}, Report: report}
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
