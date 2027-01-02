// SPDX-License-Identifier: GPL-3.0-or-later

// Package lifecycle is `asil up` and `asil down`: firmware resolution, the
// instance lock, the EEPROM identity, the self-exec'd supervisor and its
// readiness, and stopping it again.
//
// Copied in outline from esphome-sil internal/lifecycle at commit 5e52905
// (up/down skeleton, self-exec, readiness poll, forced stop), without the
// Docker build, fans and seeds.
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/instance"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// Defaults of up (design D10, asil-instance "Boot inputs").
const (
	DefaultTarget     = "hank/emisar-d3aa"
	DefaultVBat       = 3.7
	DefaultTemp       = 25
	DefaultWallLimitS = 10
	MinSpeed          = control.MinSpeed
	MaxSpeed          = control.MaxSpeed
)

// Readiness and stop budgets (design D2).
const (
	readyEvery  = 250 * time.Millisecond
	readyBudget = 30 * time.Second
	downBudget  = 15 * time.Second
	goneBudget  = 5 * time.Second
	logTail     = 40
)

// Plant modes of up (asil-instance "Plant mode at up").
const (
	PlantAuto = "auto"
	PlantOn   = "on"
	PlantNone = "none"
)

// UpOptions are the flags of `asil up`. A nil pointer is a flag that was
// not given.
type UpOptions struct {
	Name   string
	Target string
	// Backend is host or avr; empty is the target's default.
	Backend string
	FW      string
	Manual  bool
	Speed   float64
	// Plant is auto (the default: on when the target has a light model),
	// on or none.
	Plant string
	// VBat and Temp are the fixed boot inputs without a plant.
	VBat *float64
	Temp *float64
	// Battery, SOC and Ambient choose the plant's cell and start state.
	Battery string
	LED     string // "" for the light's own
	SOC     *float64
	Ambient *float64
	// SensorOffset is the error of the light's temperature sensor (C); nil is an exact one.
	SensorOffset *float64
	FreshEEPROM  bool
	WallLimitS   int
	// Args are extra firmware arguments (tests).
	Args []string
	// Web serves the page (web.go); the others need it.
	Web        bool
	Listen     string
	WebPort    int
	AllowHosts []string
	UIDir      string
}

// UpResult is what `asil up` prints.
type UpResult struct {
	Instance string `json:"instance"`
	PID      int    `json:"pid"`
	Target   string `json:"target"`
	Commit   string `json:"commit"`
	// Backend is host or avr, or empty for a --fw binary without a build record.
	Backend string  `json:"backend"`
	Mode    string  `json:"mode"`
	Speed   float64 `json:"speed"`
	// Plant is the plant the instance runs with; null without one.
	Plant *plant.Summary `json:"plant"`
	// Web is where the page is; absent without --web.
	Web *instance.WebInfo `json:"web,omitempty"`
}

// ServeCommand builds the supervisor process for an instance; tests replace
// it. The default re-executes this binary as `asil serve NAME`.
var ServeCommand = func(name string) (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, apperr.Infra("serve_failed", "cannot find the asil executable", map[string]any{"error": err.Error()})
	}
	return exec.Command(exe, "serve", name), nil
}

func (o *UpOptions) validate() error {
	if o.Target == "" {
		o.Target = DefaultTarget
	}
	if o.Speed == 0 {
		o.Speed = 1
	}
	if o.Speed < MinSpeed || o.Speed > MaxSpeed {
		return apperr.Failed("invalid_argument", fmt.Sprintf("--speed must be between %g and %g, got %g", MinSpeed, MaxSpeed, o.Speed),
			map[string]any{"speed": o.Speed})
	}
	if o.WallLimitS < 0 {
		return apperr.Failed("invalid_argument", "--wall-limit must not be negative", map[string]any{"wall_limit_s": o.WallLimitS})
	}
	if o.Plant == "" {
		o.Plant = PlantAuto
	}
	if o.Plant != PlantAuto && o.Plant != PlantOn && o.Plant != PlantNone {
		return apperr.Failed("invalid_argument", fmt.Sprintf("--plant must be auto, on or none, got %q", o.Plant), map[string]any{"plant": o.Plant})
	}
	if o.Plant == PlantNone && o.plantFlags() != "" {
		return apperr.Failed("invalid_argument", "--"+o.plantFlags()+" needs the plant; it does not go with --plant none", map[string]any{"flag": o.plantFlags()})
	}
	if o.Plant == PlantOn && o.fixedFlags() != "" {
		return o.errFixed()
	}
	for ch, v := range map[string]*float64{"vbat": o.VBat, "temp": o.Temp} {
		if v != nil {
			if err := control.CheckInput(ch, *v); err != nil {
				return err
			}
		}
	}
	if err := o.checkWeb(); err != nil {
		return err
	}
	return o.choice().CheckRanges()
}

// plantFlags names the first plant flag given ("" for none).
func (o *UpOptions) plantFlags() string {
	switch {
	case o.Battery != "":
		return "battery"
	case o.LED != "":
		return "led"
	case o.SOC != nil:
		return "soc"
	case o.Ambient != nil:
		return "ambient"
	case o.SensorOffset != nil:
		return "sensor-offset"
	}
	return ""
}

// fixedFlags names the first fixed-input flag given ("" for none).
func (o *UpOptions) fixedFlags() string {
	switch {
	case o.VBat != nil:
		return "vbat"
	case o.Temp != nil:
		return "temp"
	}
	return ""
}

func (o *UpOptions) errFixed() error {
	f := o.fixedFlags()
	return apperr.Failed("invalid_argument", "--"+f+" is driven by the plant; use --battery, --led, --soc, --ambient and --sensor-offset, or --plant none",
		map[string]any{"flag": f})
}

func (o *UpOptions) choice() plant.Choice {
	ch := plant.Choice{Battery: o.Battery, LED: o.LED, SOC: plant.DefaultSOC, Ambient: plant.DefaultAmbient}
	if o.SOC != nil {
		ch.SOC = *o.SOC
	}
	if o.Ambient != nil {
		ch.Ambient = *o.Ambient
	}
	if o.SensorOffset != nil {
		ch.SensorOffset = *o.SensorOffset
	}
	return ch
}

// resolvePlant loads the plant of o.Target from the repo's model files
// (nil without a plant), and checks the flags against the outcome.
func (o *UpOptions) resolvePlant() (*plant.Config, error) {
	if o.Plant == PlantNone {
		return nil, nil
	}
	repo, err := RepoRoot()
	if err != nil {
		return nil, err
	}
	cfg, found, err := plant.Library{Root: repo}.Resolve(o.Target, o.choice())
	switch {
	case err != nil:
		return nil, err
	case !found && o.Plant == PlantOn:
		return nil, plant.NoLightModel(o.Target)
	case !found && o.plantFlags() != "":
		return nil, apperr.Failed("invalid_argument", fmt.Sprintf("--%s needs the plant, and no light model names target %s", o.plantFlags(), o.Target),
			map[string]any{"flag": o.plantFlags(), "target": o.Target})
	case found && o.fixedFlags() != "":
		return nil, o.errFixed()
	}
	return cfg, nil
}

// fixed returns the fixed boot inputs (defaults for flags not given).
func (o *UpOptions) fixed() (vbat, temp float64) {
	vbat, temp = DefaultVBat, DefaultTemp
	if o.VBat != nil {
		vbat = *o.VBat
	}
	if o.Temp != nil {
		temp = *o.Temp
	}
	return vbat, temp
}

// Up starts instance o.Name and returns once its firmware has completed the
// sim-bus handshake.
func Up(ctx context.Context, o UpOptions) (UpResult, error) {
	p, err := instance.PathsFor(o.Name)
	if err != nil {
		return UpResult{}, err
	}
	if err := o.validate(); err != nil {
		return UpResult{}, err
	}
	pc, err := o.resolvePlant()
	if err != nil {
		return UpResult{}, err
	}
	backend, err := ResolveBackend(ctx, o.FW, o.Target, o.Backend)
	if err != nil {
		return UpResult{}, err
	}
	if err := p.CheckSocketPath(); err != nil {
		return UpResult{}, err
	}
	if err := instance.EnsureRunParent(p); err != nil {
		return UpResult{}, err
	}
	release, err := instance.LockInstance(p)
	if err != nil {
		return UpResult{}, err
	}
	defer release()
	if rf, err := instance.ReadRunFile(p); err == nil {
		return UpResult{}, apperr.Failed("already_running", "instance "+p.Name+" is already running",
			map[string]any{"instance": p.Name, "pid": rf.PID})
	}
	if err := bindEEPROM(p, o.Target, o.FreshEEPROM, o.Web); err != nil {
		return UpResult{}, err
	}
	eeprom, err := instance.EEPROMFor(p, o.Target)
	if err != nil {
		return UpResult{}, err
	}
	web, err := o.webSpec(p)
	if err != nil {
		return UpResult{}, err
	}
	if err := instance.ResetRunDir(p); err != nil {
		return UpResult{}, err
	}
	fw, err := ResolveFirmware(ctx, o.FW, o.Target, backend, p.BuildLog())
	if err != nil {
		return UpResult{}, err
	}
	vbat, temp := o.fixed()
	spec := instance.Spec{Schema: 1, Instance: p.Name, Firmware: fw, Target: o.Target, Backend: backend, Manual: o.Manual, Speed: o.Speed,
		VBat: vbat, Temp: temp, WallLimitS: o.WallLimitS, EEPROM: eeprom, Args: o.Args, Plant: pc, Web: web}
	if o.FW == "" && pc != nil {
		spec.SimpleUI = pc.Light.SimpleUI
	}
	if repo, err := RepoRoot(); err == nil {
		spec.Repo = repo // without one there is no plant either
	}
	if err := instance.WriteSpec(p, spec); err != nil {
		return UpResult{}, err
	}
	srv, err := startServe(p)
	if err != nil {
		return UpResult{}, err
	}
	st, err := waitReady(ctx, p, srv)
	if err != nil {
		_, _ = stop(p, srv.cmd.Process.Pid)
		instance.RemoveRunDir(p)
		return UpResult{}, err
	}
	res := UpResult{Instance: p.Name, PID: srv.cmd.Process.Pid, Target: st.Target, Commit: st.Commit, Backend: backend, Mode: st.Mode, Speed: st.Speed}
	if pc != nil {
		sum := pc.Summary()
		res.Plant = &sum
	}
	if web != nil {
		res.Web = &web.WebInfo
	}
	return res, nil
}

// bindEEPROM checks identity.json against target (target_mismatch) and
// starts an erased EEPROM on first use or with --fresh-eeprom, which leaves those of other lights
// alone. With perTarget another target is no mistake: an instance with a page can be switched between lights and has one EEPROM for each.
func bindEEPROM(p instance.Paths, target string, fresh, perTarget bool) error {
	id, exists, err := instance.ReadIdentity(p)
	if err != nil && !fresh {
		return err
	}
	if exists && err == nil && (id.Target == target || perTarget) && !fresh {
		return nil
	}
	if exists && err == nil && id.Target != target && !fresh {
		return apperr.Failed("target_mismatch",
			fmt.Sprintf("instance %s holds an EEPROM of %s; use --target %s, or --fresh-eeprom to start %s with an erased EEPROM", p.Name, id.Target, id.Target, target),
			map[string]any{"instance": p.Name, "stored": id.Target, "target": target})
	}
	return instance.FreshEEPROM(p, target, !perTarget)
}

type serveProc struct {
	cmd    *exec.Cmd
	exited chan struct{}
}

// startServe starts the supervisor in its own session with stdout and stderr
// appended to serve.log.
func startServe(p instance.Paths) (*serveProc, error) {
	cmd, err := ServeCommand(p.Name)
	if err != nil {
		return nil, err
	}
	log, err := os.OpenFile(p.ServeLog(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, apperr.Infra("serve_failed", "cannot open serve.log", map[string]any{"path": p.ServeLog(), "error": err.Error()})
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, apperr.Infra("serve_failed", "cannot start the supervisor", map[string]any{"error": err.Error()})
	}
	sp := &serveProc{cmd: cmd, exited: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(sp.exited) }()
	return sp, nil
}

// waitReady polls status until the phase is ready; halted, a supervisor
// exit or the budget fail with serve_failed and the log tails.
func waitReady(ctx context.Context, p instance.Paths, srv *serveProc) (control.Status, error) {
	clk := clock.NewReal()
	wctx, cancel := clock.WithTimeout(ctx, clk, readyBudget)
	defer cancel()
	c := control.Dial(p.APISock())
	fail := func(why string, st *control.Status) error {
		detail := map[string]any{"instance": p.Name, "serve_log": ReadTail(p.ServeLog(), logTail),
			"firmware_log": ReadTail(p.FirmwareLog(), logTail)}
		if st != nil && st.LastEnd != nil {
			detail["end"] = st.LastEnd
		}
		return apperr.Infra("serve_failed", "the instance did not start: "+why, detail)
	}
	for {
		select {
		case <-srv.exited:
			return control.Status{}, fail("the supervisor exited", nil)
		default:
		}
		st, err := c.Status(wctx)
		if err == nil {
			switch st.Phase {
			case control.PhaseReady:
				return st, nil
			case control.PhaseHalted:
				return st, fail("the firmware ended before the handshake", &st)
			}
		}
		if serr := clk.Sleep(wctx, readyEvery); serr != nil {
			if clock.TimedOut(wctx) {
				return control.Status{}, fail(fmt.Sprintf("not ready within %s", readyBudget), nil)
			}
			return control.Status{}, ctx.Err()
		}
	}
}

// Down stops instance name. An instance that is not live succeeds with
// stopped false (after removing what a dead supervisor left behind).
func Down(ctx context.Context, name string) (control.DownResult, error) {
	p, err := instance.PathsFor(name)
	if err != nil {
		return control.DownResult{}, err
	}
	release, err := instance.LockInstance(p)
	if err != nil {
		return control.DownResult{}, err
	}
	defer release()
	rf, err := instance.LoadRunFile(p)
	if err != nil || !instance.ProcessAlive(rf, p.Name) {
		var ae *apperr.Error
		if err != nil && (!errors.As(err, &ae) || ae.Code != "not_running") {
			return control.DownResult{}, err
		}
		instance.RemoveRunDir(p)
		return control.DownResult{Instance: name, Stopped: false}, nil
	}
	stopped, err := stop(p, rf.PID)
	if err != nil {
		return control.DownResult{}, err
	}
	instance.RemoveRunDir(p)
	return control.DownResult{Instance: name, Stopped: stopped}, nil
}

// stop asks the supervisor to stop over the API, then terminates and kills
// it if it is still there. It returns once the process is gone.
func stop(p instance.Paths, pid int) (bool, error) {
	clk := clock.NewReal()
	ctx, cancel := clock.WithTimeout(context.Background(), clk, downBudget)
	_, apiErr := control.Dial(p.APISock()).Down(ctx)
	cancel()
	if apiErr == nil && waitGone(clk, pid, goneBudget) {
		return true, nil
	}
	_ = syscall.Kill(pid, syscall.SIGTERM)
	if waitGone(clk, pid, goneBudget) {
		return true, nil
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	if waitGone(clk, pid, goneBudget) {
		return true, nil
	}
	return false, apperr.Infra("stop_timeout", fmt.Sprintf("the supervisor %d did not stop", pid), map[string]any{"pid": pid})
}

func waitGone(clk clock.Clock, pid int, d time.Duration) bool {
	ctx, cancel := clock.WithTimeout(context.Background(), clk, d)
	defer cancel()
	for instance.Alive(pid) {
		if clk.Sleep(ctx, 20*time.Millisecond) != nil {
			return !instance.Alive(pid)
		}
	}
	return true
}
