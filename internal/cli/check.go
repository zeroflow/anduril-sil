// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/lifecycle"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/suite"
)

// CheckCmd is `asil check` (design D10): the target's whole suite.
type CheckCmd struct {
	Target       string `default:"hank/emisar-d3aa" help:"Target whose suite (suite/<target>/suite.toml) runs."`
	Backend      string `help:"Backend: host, avr, simavr or yasimavr (default: host where the target has it, else yasimavr, which avr means too)."`
	Out          string `required:"" help:"Directory for verdict.json, junit.xml, summary.md and traces/."`
	UpdateGolden bool   `name:"update-golden" help:"Rewrite goldens that differ or are missing (reported as updated)."`
	Only         string `help:"Run only this scenario (with its replays) or this replay."`
}

// CheckResult is what `asil check` prints when every check passes.
type CheckResult struct {
	Target  string       `json:"target"`
	Commit  string       `json:"commit"`
	Backend string       `json:"backend"`
	Counts  suite.Counts `json:"counts"`
	Verdict string       `json:"verdict"`
	Updated []string     `json:"updated_goldens"`
}

// Run implements `asil check`.
func (c *CheckCmd) Run(env *runEnv) error {
	repo, err := lifecycle.RepoRoot()
	if err != nil {
		return err
	}
	backends, err := lifecycle.Backends(env.context, c.Target)
	if err != nil {
		return err
	}
	backend, err := lifecycle.ResolveBackend(env.context, "", c.Target, c.Backend)
	if err != nil {
		return err
	}
	s, err := suite.Load(repo, c.Target, backend, backends)
	if err != nil {
		return err
	}
	if c.UpdateGolden && s.Goldens == "" {
		return apperr.Failed("invalid_argument", "--update-golden: the suite compares no goldens on the backend "+backend, map[string]any{"backend": backend, "target": c.Target})
	}
	if c.Only != "" && !s.Has(c.Only) {
		return apperr.Failed("invalid_argument", "--only "+c.Only+" names no scenario or replay of the suite",
			map[string]any{"only": c.Only, "target": c.Target})
	}
	lib := plant.Library{Root: repo}
	light, found, err := lib.Light(c.Target)
	if err != nil {
		return err
	}
	if !found {
		return plant.NoLightModel(c.Target)
	}
	out, _ := filepath.Abs(c.Out)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return apperr.Failed("invalid_argument", "cannot create --out: "+err.Error(), map[string]any{"out": c.Out})
	}
	tmp, err := os.MkdirTemp("", "asil-check-")
	if err != nil {
		return apperr.Infra("internal", "cannot create a temp directory: "+err.Error(), nil)
	}
	defer os.RemoveAll(tmp)

	builds := 0
	fw := func(ctx context.Context, p *suite.PatchRef) (string, error) {
		builds++
		var lp *lifecycle.Patch
		if p != nil {
			lp = &lifecycle.Patch{File: p.File, Reverse: p.Reverse}
		}
		bin, err := lifecycle.ResolvePatchedFirmware(ctx, "", c.Target, backend, lp, filepath.Join(tmp, "build-"+strconv.Itoa(builds)+".log"))
		if err != nil && p != nil {
			return "", patchError(err)
		}
		return bin, err
	}
	v, err := s.Run(env.context, out, suite.Options{Firmware: fw, Light: &light, Library: lib, UpdateGolden: c.UpdateGolden, Only: c.Only})
	if err != nil {
		return err
	}
	verdict := filepath.Join(out, "verdict.json")
	if v.Counts.Failed > 0 {
		return apperr.Failed("checks_failed", strconv.Itoa(v.Counts.Failed)+" check(s) failed; see "+filepath.Join(out, "summary.md"),
			map[string]any{"counts": v.Counts, "verdict": verdict, "target": v.Target, "commit": v.Commit, "backend": v.Backend})
	}
	env.result = CheckResult{Target: v.Target, Commit: v.Commit, Backend: v.Backend, Counts: v.Counts, Verdict: verdict, Updated: v.Updated}
	return nil
}

// patchError keeps the build script's "does not apply" line (patch and
// first rejected file) as the replay's message.
func patchError(err error) error {
	ae := apperr.AsError(err)
	if tail, _ := ae.Detail["tail"].(string); tail != "" {
		for _, l := range strings.Split(tail, "\n") {
			if strings.Contains(l, "does not apply") {
				return errors.New(strings.TrimPrefix(strings.TrimSpace(l), "build-fw.sh: "))
			}
		}
	}
	return err
}
