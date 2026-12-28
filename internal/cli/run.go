// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/bus"
	"github.com/zeroflow/anduril-sil/internal/lifecycle"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// RunCmd is `asil run` (design D9); it replaces cmd/asil-drive.
type RunCmd struct {
	Scenario  string `arg:"" help:"Scenario file (the scenario driver's JSON format)."`
	Trace     string `required:"" help:"Write the NDJSON trace to this file."`
	Target    string `default:"hank/emisar-d3aa" help:"Firmware target to build (fake: the fork's test firmware)."`
	Backend   string `help:"Backend: host, avr, simavr or yasimavr (default: host where the target has it, else yasimavr, which avr means too)."`
	FW        string `name:"fw" help:"Use this firmware binary instead of building --target."`
	GrantUs   int64  `name:"grant-us" help:"Longest grant in µs (0: grant to the next input change)."`
	EEPROM    string `name:"eeprom" help:"EEPROM file passed to the firmware (absent: erased, in memory)."`
	TestNoADC bool   `name:"test-no-adc" help:"Pass --test-no-adc to the firmware."`
}

// RunEnd is the run end of `asil run`.
type RunEnd struct {
	Reason string `json:"reason"`
	T      int64  `json:"t"`
	Status int    `json:"status"`
}

// RunResult is what `asil run` prints.
type RunResult struct {
	End    RunEnd `json:"end"`
	Target string `json:"target"`
	Commit string `json:"commit"`
	// Backend is one of the target's backends, or empty for a --fw binary without a build record.
	Backend string `json:"backend"`
	Trace   string `json:"trace"`
	// Plant is the plant the scenario ran with; null without one.
	Plant *plant.Summary `json:"plant"`
}

// Run implements `asil run`.
func (c *RunCmd) Run(env *runEnv) error {
	sc, err := scenario.Load(c.Scenario)
	if err != nil {
		return apperr.Failed("invalid_scenario", err.Error(), map[string]any{"scenario": c.Scenario})
	}
	if c.GrantUs < 0 {
		return apperr.Failed("invalid_argument", "--grant-us must not be negative", map[string]any{"grant_us": c.GrantUs})
	}
	backend, err := lifecycle.ResolveBackend(env.context, c.FW, c.Target, c.Backend)
	if err != nil {
		return err
	}
	var pc *plant.Config
	if sc.Plant != nil {
		// the models are loaded before anything is built (plant-model
		// "Plant in scenario files")
		repo, err := lifecycle.RepoRoot()
		if err != nil {
			return err
		}
		cfg, found, err := plant.Library{Root: repo}.Resolve(c.Target, sc.Plant.Choice())
		if err != nil {
			return err
		}
		if !found {
			return plant.NoLightModel(c.Target)
		}
		pc = cfg
	}
	tmp, err := os.MkdirTemp("", "asil-run-")
	if err != nil {
		return apperr.Infra("internal", "cannot create a temp directory: "+err.Error(), nil)
	}
	defer os.RemoveAll(tmp)
	fw, err := lifecycle.ResolveFirmware(env.context, c.FW, c.Target, backend, filepath.Join(tmp, "build.log"))
	if err != nil {
		return err
	}
	tracePath, _ := filepath.Abs(c.Trace)
	f, err := os.Create(tracePath)
	if err != nil {
		return apperr.Failed("invalid_argument", "cannot create the trace file: "+err.Error(), map[string]any{"trace": c.Trace})
	}
	var stderr bytes.Buffer
	var hello bus.Hello
	opt := scenario.Options{GrantUs: c.GrantUs, EEPROM: c.EEPROM, Stderr: &stderr, Hello: &hello, Plant: pc}
	if c.TestNoADC {
		opt.Args = append(opt.Args, "--test-no-adc")
	}
	end, runErr := scenario.Run(env.context, fw, sc, f, opt)
	if cerr := f.Close(); cerr != nil && runErr == nil {
		runErr = cerr
	}
	if stderr.Len() > 0 {
		_ = os.WriteFile(tracePath+".stderr", stderr.Bytes(), 0o644)
	}
	if runErr != nil {
		return apperr.Infra("firmware_start_failed", "the scenario run failed: "+runErr.Error(),
			map[string]any{"reason": end.Reason, "t": end.T, "status": end.Status, "trace": tracePath})
	}
	res := RunResult{End: RunEnd{end.Reason, end.T, end.Status}, Target: hello.Name, Commit: hello.Commit, Backend: backend, Trace: tracePath}
	if pc != nil {
		sum := pc.Summary()
		res.Plant = &sum
	}
	if end.Reason != "bye" {
		return apperr.Failed("firmware_ended", "the firmware ended with "+end.Reason+" before the scenario's end",
			map[string]any{"reason": end.Reason, "t": end.T, "status": end.Status, "trace": tracePath})
	}
	env.result = res
	return nil
}
