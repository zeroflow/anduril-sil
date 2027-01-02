// SPDX-License-Identifier: GPL-3.0-or-later

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/bus"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/events"
	"github.com/zeroflow/anduril-sil/internal/instance"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// Session is the part of bus.Session the driver uses, so that tests can
// script firmware ends (reset, no_progress) that the fake firmware cannot
// produce on demand.
type Session interface {
	Set(ch string, v float64)
	Start(ctx context.Context, cmd *exec.Cmd) error
	Hello() bus.Hello
	RunUntil(until int64) ([]bus.Out, error)
	Stop() (bus.End, error)
}

var _ Session = (*bus.Session)(nil)

// lagLogEvery keeps a backend that is too slow from filling the log.
const lagLogEvery = time.Minute

// inputOrder is the order of the boot inputs: the order of the e2e scenario
// files' initial inputs (design D6).
var inputOrder = []string{"vbat", "temp", "button"}

// Real-time pacing (design D4).
const (
	// Tick is the real-time pacing period on the injected clock.
	Tick = 10 * time.Millisecond
	// MaxLag is the largest lag of sim time behind its wall-clock target;
	// beyond it the target moves and the excess counts as skipped.
	MaxLag = 2 * time.Second
	// maxGrant bounds one real-time grant so that requests are served
	// between grants. Outputs do not depend on how time is split.
	maxGrant = 100 * time.Millisecond
)

// DriverConfig configures a Driver.
type DriverConfig struct {
	Instance string
	Backend  string // host or avr; for status only
	PID      int
	Manual   bool
	Speed    float64 // real-time factor, > 0 (ignored in manual mode)
	Paused   bool    // time stands still until Pause(false) (not in manual mode)
	VBat     float64
	Temp     float64
	// Plant, when set, drives vbat and temp (VBat and Temp are ignored).
	Plant  *plant.Config
	Clock  clock.Clock
	Broker *events.Broker
	Log    *slog.Logger
	// Command returns the firmware command for one boot (the session
	// appends --bus PATH).
	Command func() *exec.Cmd
	// NewSession returns a fresh session; nil means bus.NewSession.
	NewSession func() Session
	// Started, when set, hears how the first boot went. It must not block.
	Started func(error)
	// Record keeps what the web page shows (Live, History); Session names this run there.
	Record  bool
	Session string
	// Web is for status only.
	Web *instance.WebInfo
}

// Driver is the goroutine that owns the lockstep session (design D3): the
// input values, the sim-time offset across firmware boots, the scheduled
// input queue and real-time pacing. Control handlers reach it through
// requests; Status reads a snapshot it publishes.
type Driver struct {
	cfg  DriverConfig
	reqs chan func()
	done chan struct{} // closed when Run returns
	// stopping is set when Run starts shutting down.
	stopping atomic.Bool

	mu  sync.Mutex // guards st and rec; taken before the broker's lock
	st  control.Status
	rec *recorder // nil without Record

	// Owned by the driver goroutine.
	runCtx  context.Context // ends when the instance stops
	sess    Session
	sessCtx context.Context
	offset  int64 // instance sim time of the current session's 0
	now     int64 // instance sim time reached
	inputs  map[string]float64
	queue   []queued
	presses []*pending
	halted  bool
	boots   int
	open    bool // the tailcap: no power, sess is nil
	// halfPressed: a press was cut short by a halt with the button maybe down.
	halfPressed bool
	// holder is the connection that holds the button; 0 is none.
	holder int64

	// The plant (nil without one), the sim time of its last step and its
	// debug values to emit at the first boot.
	plant     *plant.Plant
	plantT    int64
	plantBoot []plant.Value

	// Real time.
	speed     float64
	paused    bool
	wallStart time.Duration
	simStart  int64
	skipped   int64
	lagLogged time.Duration // when the log last said that the backend is too slow
}

// queued is one scheduled input change.
type queued struct {
	t     int64
	ch    string
	v     float64
	press *pending // set on the last edge of a press
}

// pending is a press whose last edge has not been applied yet.
type pending struct {
	res  control.PressResult
	done chan error // buffered 1
}

// NewDriver returns a driver; Run starts it.
func NewDriver(cfg DriverConfig) *Driver {
	if cfg.NewSession == nil {
		cfg.NewSession = func() Session { return bus.NewSession(bus.Options{}) }
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	mode := control.ModeRealtime
	if cfg.Manual {
		mode = control.ModeManual
	}
	d := &Driver{
		cfg:    cfg,
		reqs:   make(chan func(), 16),
		done:   make(chan struct{}),
		speed:  cfg.Speed,
		paused: cfg.Paused,
		inputs: map[string]float64{"vbat": cfg.VBat, "temp": cfg.Temp, "button": 0},
	}
	if cfg.Plant != nil {
		d.plant = plant.New(cfg.Plant)
		in, dbg := d.plant.Boot()
		for _, v := range in {
			d.inputs[v.Ch] = v.V
		}
		d.inputs[plant.ChAmbient] = cfg.Plant.Ambient
		if o := cfg.Plant.SensorOffset; o != 0 {
			d.inputs[plant.ChSensorOffset] = o
		}
		d.plantBoot = dbg
	}
	d.st = control.Status{
		Schema:   control.SchemaVersion,
		Instance: cfg.Instance,
		Backend:  cfg.Backend,
		PID:      cfg.PID,
		Phase:    control.PhaseStarting,
		Mode:     mode,
		Speed:    cfg.Speed,
		Paused:   cfg.Paused,
		Inputs:   map[string]float64{},
		Outputs:  map[string]float64{},
		Web:      cfg.Web,
	}
	if cfg.Record {
		var light *plant.Light
		var led *plant.LED
		if cfg.Plant != nil {
			light, led = &cfg.Plant.Light, &cfg.Plant.LED
		}
		d.rec = newRecorder(light, led)
	}
	if cfg.Plant != nil {
		sum := cfg.Plant.Summary()
		d.st.Plant = &control.PlantStatus{Light: sum.Light, LightName: sum.LightName, LED: sum.LED, LEDName: sum.LEDName, Tier: sum.Tier, Battery: sum.Battery, Ambient: sum.Ambient}
	}
	return d
}

// Done is closed when Run has returned.
func (d *Driver) Done() <-chan struct{} { return d.done }

// Run boots the firmware and drives it until ctx ends; then it ends the
// firmware with bye. It runs on a locked OS thread for its whole life: the
// firmware is started with Pdeathsig, which fires when the starting thread
// exits, so a killed supervisor takes its firmware with it.
func (d *Driver) Run(ctx context.Context) {
	runtime.LockOSThread() // never unlocked: the thread ends with the goroutine
	defer close(d.done)
	sessCtx, cancelSess := context.WithCancel(context.Background())
	defer cancelSess()
	d.sessCtx, d.runCtx = sessCtx, ctx

	if err := d.boot(); err != nil {
		d.cfg.Log.Error("firmware did not start", "error", err)
		d.halt()
		if d.cfg.Started != nil {
			d.cfg.Started(err)
		}
	} else {
		d.emit(events.Event{T: d.now, K: "phase", Phase: control.PhaseReady})
		if d.cfg.Started != nil {
			d.cfg.Started(nil)
		}
	}

	var tick <-chan time.Duration
	if !d.cfg.Manual {
		t := d.cfg.Clock.NewTicker(Tick)
		defer t.Stop()
		tick = t.C()
		d.wallStart = d.cfg.Clock.Now()
		d.simStart = d.now
	}
	for {
		select {
		case <-ctx.Done():
			d.shutdown()
			return
		case fn := <-d.reqs:
			fn()
		case <-tick:
			d.tick()
		}
	}
}

// call runs fn on the driver goroutine and waits until it has run.
func (d *Driver) call(ctx context.Context, fn func()) error {
	if d.stopping.Load() {
		return errStopping()
	}
	ran := make(chan struct{})
	select {
	case d.reqs <- func() { fn(); close(ran) }:
	case <-ctx.Done():
		return ctx.Err()
	case <-d.done:
		return errStopping()
	}
	select {
	case <-ran:
		return nil
	case <-d.done:
		return errStopping()
	}
}

func errStopping() error {
	return apperr.Failed("stopping", "the instance is stopping", nil)
}

func errHalted(last *control.End) error {
	detail := map[string]any{}
	msg := "the firmware has ended; the instance is halted (asil down stops it)"
	if last != nil {
		detail["reason"], detail["t"], detail["status"] = last.Reason, last.T, last.Status
		msg = fmt.Sprintf("the firmware ended with %s at %d us; the instance is halted (asil down stops it)", last.Reason, last.T)
	}
	return apperr.Failed("halted", msg, detail)
}

// ---------------------------------------------------------------- status

// Status returns a copy of the published status.
func (d *Driver) Status() control.Status {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.copyStatus()
}

func (d *Driver) copyStatus() control.Status {
	st := d.st
	st.Inputs = make(map[string]float64, len(d.st.Inputs))
	for k, v := range d.st.Inputs {
		st.Inputs[k] = v
	}
	st.Outputs = make(map[string]float64, len(d.st.Outputs))
	for k, v := range d.st.Outputs {
		st.Outputs[k] = v
	}
	if d.st.LastEnd != nil {
		e := *d.st.LastEnd
		st.LastEnd = &e
	}
	if d.st.Plant != nil {
		p := *d.st.Plant
		st.Plant = &p
	}
	return st
}

// Subscribe registers a watcher and returns the snapshot consistent with
// it: every event with a higher seq than seq reaches the subscription.
func (d *Driver) Subscribe(kinds []string) (sub *events.Sub, snap control.Status, seq uint64, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	sub, err = d.cfg.Broker.Subscribe(kinds)
	if err != nil {
		return nil, control.Status{}, 0, err
	}
	return sub, d.copyStatus(), sub.Start(), nil
}

// emit publishes ev and folds it into the status, under one lock, so that
// a snapshot and its seq always agree.
func (d *Driver) emit(ev events.Event) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cfg.Broker.Publish(ev)
	if d.rec != nil {
		d.rec.event(ev, &d.st)
	}
	switch ev.K {
	case "in":
		d.st.Inputs[ev.Ch] = ev.V
		if ev.Ch == plant.ChAmbient && d.st.Plant != nil {
			d.st.Plant.Ambient = ev.V
		}
	case "out":
		if ev.S != "" {
			break // string channels (dbg.state) are in the event stream only
		}
		d.st.Outputs[ev.Ch] = clean(ev.V)
		if d.st.Plant != nil {
			d.st.Plant.Fold(ev.Ch, clean(ev.V))
		}
	case "boot":
		d.st.Boots, d.st.Target, d.st.Commit = ev.Boots, ev.Target, ev.Commit
	case "end":
		d.st.LastEnd = &control.End{Reason: ev.Reason, T: ev.T, Status: ev.Status}
		if d.rec != nil {
			forgetOutputs(&d.st) // the next firmware reports changes from 0 only
		}
	case "phase":
		d.st.Phase = ev.Phase
	}
	if ev.T > d.st.T {
		d.st.T = ev.T
	}
}

// forgetOutputs drops the outputs of a firmware that is gone.
func forgetOutputs(st *control.Status) {
	for ch := range st.Outputs {
		if !slices.Contains(plant.DebugChannels, ch) {
			delete(st.Outputs, ch)
		}
	}
}

// clean is a float32 value as the float64 of its shortest text, so that
// status shows 3.7 and not 3.700000047683716.
func clean(v float64) float64 {
	f, _ := strconv.ParseFloat(events.FormatV(v), 64)
	return f
}

func (d *Driver) setFwPID(pid int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.st.FwPID = pid
}

func (d *Driver) publishTime(lag int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.st.T = d.now
	d.st.LagUs = lag
	d.st.SkippedUs = d.skipped
	if d.rec != nil {
		d.rec.reach(d.now, &d.st)
	}
}

// update changes the status (and the recorder, when there is one) under the lock.
func (d *Driver) update(fn func(st *control.Status, rec *recorder)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	fn(&d.st, d.rec)
}

// mark adds a mark for the scope.
func (d *Driver) mark(kind, text string) {
	d.update(func(_ *control.Status, rec *recorder) {
		if rec != nil {
			rec.mark(d.now, kind, text)
		}
	})
}

// ---------------------------------------------------------------- firmware

// boot starts a firmware process with the current inputs as its snapshot
// and emits them as in events at the boot's sim time, then boot.
func (d *Driver) boot() error {
	s := d.cfg.NewSession()
	for _, ch := range inputOrder {
		s.Set(ch, d.inputs[ch])
	}
	cmd := d.cfg.Command()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if err := s.Start(d.sessCtx, cmd); err != nil {
		end, _ := s.Stop()
		reason := end.Reason
		if reason == "" {
			reason = "start_failed"
		}
		d.emit(events.Event{T: d.now, K: "end", Reason: reason, Status: end.Status})
		return err
	}
	d.sess = s
	if cmd.Process != nil {
		d.setFwPID(cmd.Process.Pid)
	}
	for _, ch := range inputOrder {
		d.emit(events.Event{T: d.now, K: "in", Ch: ch, V: d.inputs[ch]})
	}
	if d.plant != nil {
		d.emit(events.Event{T: d.now, K: "in", Ch: plant.ChAmbient, V: d.inputs[plant.ChAmbient]})
		if o, ok := d.inputs[plant.ChSensorOffset]; ok {
			d.emit(events.Event{T: d.now, K: "in", Ch: plant.ChSensorOffset, V: o})
		}
		if d.boots > 0 {
			d.plant.ResetOutputs(d.now) // a new firmware process starts from reset values
		}
		for _, v := range d.plantBoot {
			d.emit(events.Event{T: d.now, K: "out", Ch: v.Ch, V: v.V})
		}
		d.plantBoot = nil
	}
	d.boots++
	h := s.Hello()
	d.emit(events.Event{T: d.now, K: "boot", Boots: d.boots, Target: h.Name, Commit: h.Commit})
	d.cfg.Log.Info("firmware booted", "boots", d.boots, "t", d.now, "target", h.Name, "commit", h.Commit)
	return nil
}

// grant runs the firmware up to until (instance time, at most the next
// queued input). A reset reboots the firmware and continues from the reset's
// sim time; any other end halts the instance and returns the halted error.
func (d *Driver) grant(until int64) (int, error) {
	if d.sess == nil { // no power: only time and heat go on
		d.now = until
		d.plantTick()
		return 0, nil
	}
	outs, err := d.sess.RunUntil(until - d.offset)
	for _, o := range outs {
		d.emit(events.Event{T: d.offset + o.T, K: "out", Ch: o.Ch, V: float64(o.V), S: o.S})
		if d.plant != nil && o.S == "" {
			d.plant.Observe(d.offset+o.T, o.Ch, float64(o.V))
		}
	}
	if err == nil {
		d.now = until
		d.plantTick()
		return len(outs), nil
	}
	var ended *bus.EndedError
	t := d.now
	if errors.As(err, &ended) {
		t = d.offset + ended.T
	}
	end, _ := d.sess.Stop()
	d.sess = nil
	d.setFwPID(0)
	reason := end.Reason
	if reason == "" {
		reason = "lost"
	}
	d.now = t
	d.emit(events.Event{T: t, K: "end", Reason: reason, Status: end.Status})
	d.cfg.Log.Warn("firmware ended", "reason", reason, "t", t, "status", end.Status, "error", err)
	if reason == "reset" {
		d.offset = t
		if err := d.boot(); err == nil {
			return len(outs), nil
		}
	}
	d.halt()
	return len(outs), errHalted(d.Status().LastEnd)
}

// plantTick steps the plant at a tick boundary (design D1): the firmware's
// outputs up to the boundary are emitted; the plant steps; its debug
// outputs are emitted; the new vbat and temp are set on the session and
// emitted. Queued inputs of the same time are applied after it.
func (d *Driver) plantTick() {
	if d.plant == nil || d.now%plant.TickUs != 0 || d.now <= d.plantT {
		return
	}
	d.plantStep()
}

// plantStep steps the plant to the current time and passes on what changed.
func (d *Driver) plantStep() {
	d.plantT = d.now
	in, dbg := d.plant.Step(d.now)
	for _, v := range dbg {
		d.emit(events.Event{T: d.now, K: "out", Ch: v.Ch, V: v.V})
	}
	for _, v := range in {
		if d.sess != nil {
			d.sess.Set(v.Ch, v.V)
		}
		d.inputs[v.Ch] = v.V
		d.emit(events.Event{T: d.now, K: "in", Ch: v.Ch, V: v.V})
	}
}

// capTick ends a grant at the next plant tick boundary at the latest.
func (d *Driver) capTick(until int64) int64 {
	if d.plant == nil {
		return until
	}
	return min(until, (d.now/plant.TickUs+1)*plant.TickUs)
}

// halt moves the instance to halted: the queue is dropped and waiting
// presses fail.
func (d *Driver) halt() {
	d.halted = true
	d.halfPressed = d.halfPressed || len(d.presses) > 0
	d.queue = nil
	err := errHalted(d.Status().LastEnd)
	for _, p := range d.presses {
		p.done <- err
	}
	d.presses = nil
	if d.sess != nil {
		_, _ = d.sess.Stop()
		d.sess = nil
	}
	d.setFwPID(0)
	d.publishTime(0)
	d.emit(events.Event{T: d.now, K: "phase", Phase: control.PhaseHalted})
}

func (d *Driver) shutdown() {
	d.stopping.Store(true)
	d.emit(events.Event{T: d.now, K: "phase", Phase: control.PhaseStopping})
	for _, p := range d.presses {
		p.done <- errStopping()
	}
	d.presses = nil
	if d.sess != nil {
		end, err := d.sess.Stop()
		d.sess = nil
		d.setFwPID(0)
		reason := end.Reason
		if reason == "" {
			reason = "lost"
		}
		d.emit(events.Event{T: d.offset + end.T, K: "end", Reason: reason, Status: end.Status})
		d.cfg.Log.Info("firmware stopped", "reason", reason, "status", end.Status, "error", err)
	}
}

// ---------------------------------------------------------------- time

// applyDue applies every queued input due at the current sim time, in
// queue order, and completes presses whose last edge it applied.
func (d *Driver) applyDue() {
	for len(d.queue) > 0 && d.queue[0].t <= d.now {
		q := d.queue[0]
		d.queue = d.queue[1:]
		switch {
		case q.ch == plant.ChAmbient:
			d.plant.SetAmbient(d.now, q.v)
		case q.ch == plant.ChSensorOffset:
			d.plant.SetSensorOffset(q.v)
		case d.sess != nil:
			d.sess.Set(q.ch, q.v)
		}
		d.inputs[q.ch] = q.v
		d.emit(events.Event{T: d.now, K: "in", Ch: q.ch, V: q.v})
		if q.press != nil {
			q.press.res.T = d.now
			q.press.done <- nil
			for i, p := range d.presses {
				if p == q.press {
					d.presses = append(d.presses[:i], d.presses[i+1:]...)
					break
				}
			}
		}
	}
}

// enqueue adds an input at instance time t after every queued input at or
// before t.
func (d *Driver) enqueue(q queued) {
	i := len(d.queue)
	for i > 0 && d.queue[i-1].t > q.t {
		i--
	}
	d.queue = append(d.queue, queued{})
	copy(d.queue[i+1:], d.queue[i:])
	d.queue[i] = q
}

// advanceTo grants time up to target, never across a queued input, and
// applies the inputs due at target. It returns the number of output
// changes, or the halted error. Between two grants it gives up when ctx (the
// request) or the instance ends: nobody waits for the rest then.
func (d *Driver) advanceTo(ctx context.Context, target int64) (int, error) {
	n := 0
	for {
		if d.runCtx.Err() != nil {
			return n, errStopping()
		}
		if err := ctx.Err(); err != nil {
			d.publishTime(0)
			return n, err
		}
		if d.halted {
			return n, errHalted(d.Status().LastEnd)
		}
		d.applyDue()
		if d.now >= target {
			d.publishTime(0)
			return n, nil
		}
		until := target
		if len(d.queue) > 0 && d.queue[0].t < until {
			until = d.queue[0].t
		}
		k, err := d.grant(d.capTick(until))
		n += k
		if err != nil {
			return n, err
		}
	}
}

// tick is one real-time pacing step: grant up to the wall-clock target,
// at most one tick of wall time long, and yield to waiting requests.
func (d *Driver) tick() {
	if d.halted || d.paused {
		return
	}
	clk := d.cfg.Clock
	start := clk.Now()
	target := d.target(start)
	if lag := target - d.now; lag > MaxLag.Microseconds() {
		excess := lag - MaxLag.Microseconds()
		d.simStart -= excess
		d.skipped += excess
		target -= excess
		if d.lagLogged == 0 || start-d.lagLogged >= lagLogEvery {
			d.lagLogged = start
			d.cfg.Log.Warn("the backend is slower than the speed asked for; sim time runs at its pace", "behind_us", d.skipped)
		}
	}
	for d.now < target && len(d.reqs) == 0 && clk.Now()-start < Tick {
		d.applyDue()
		until := min(target, d.now+maxGrant.Microseconds())
		if len(d.queue) > 0 && d.queue[0].t < until {
			until = d.queue[0].t
		}
		if _, err := d.grant(d.capTick(until)); err != nil {
			return
		}
	}
	d.applyDue()
	d.publishTime(max(0, target-d.now))
	d.update(func(_ *control.Status, rec *recorder) {
		if rec != nil {
			rec.pace(start, d.now)
		}
	})
}

// target is the sim time that belongs to the wall time.
func (d *Driver) target(wall time.Duration) int64 {
	return d.simStart + int64(d.speed*float64((wall-d.wallStart).Microseconds()))
}

// ---------------------------------------------------------------- requests

func (d *Driver) refuse() error {
	if d.halted {
		return errHalted(d.Status().LastEnd)
	}
	return nil
}

// Set queues the values at the current sim time, in order, and applies them.
func (d *Driver) Set(ctx context.Context, r control.SetRequest) (control.SetResult, error) {
	var res control.SetResult
	var rerr error
	err := d.call(ctx, func() {
		if rerr = d.refuse(); rerr != nil {
			return
		}
		if rerr = d.checkMode(r.Values); rerr != nil {
			return
		}
		for _, v := range r.Values {
			if v.Ch == "button" && v.V == 0 {
				d.holder = 0
			}
			d.enqueue(queued{t: d.now, ch: v.Ch, v: v.V})
		}
		d.applyDue()
		d.publishTime(d.Status().LagUs)
		res = control.SetResult{T: d.now, Values: r.Values}
	})
	if err != nil {
		return control.SetResult{}, err
	}
	return res, rerr
}

// checkMode refuses vbat and temp while the plant drives them, and ambient and
// sensor_offset without a plant (wrong_mode), before any value is applied.
func (d *Driver) checkMode(values []control.Value) error {
	for _, v := range values {
		switch {
		case d.plant != nil && (v.Ch == plant.ChVBat || v.Ch == plant.ChTemp):
			return apperr.Failed("wrong_mode", fmt.Sprintf("%s is driven by the plant; set ambient instead, or start the instance with --plant none", v.Ch),
				map[string]any{"ch": v.Ch})
		case d.plant == nil && (v.Ch == plant.ChAmbient || v.Ch == plant.ChSensorOffset):
			return apperr.Failed("wrong_mode", v.Ch+" needs the plant; this instance runs without one (--plant none or a target without a light model)",
				map[string]any{"ch": v.Ch})
		}
	}
	return nil
}

// Step advances sim time in manual mode.
func (d *Driver) Step(ctx context.Context, r control.StepRequest) (control.StepResult, error) {
	var res control.StepResult
	var rerr error
	err := d.call(ctx, func() {
		if !d.cfg.Manual && !d.paused {
			rerr = apperr.Failed("wrong_mode", "step works in manual mode (up --manual) or while paused (asil pause); this instance runs in real time", nil)
			return
		}
		if rerr = d.refuse(); rerr != nil {
			return
		}
		n, err := d.advanceTo(ctx, d.now+r.Us)
		res, rerr = control.StepResult{T: d.now, OutChanges: n}, err
	})
	if err != nil {
		return control.StepResult{}, err
	}
	return res, rerr
}

// Press queues the edges of a click sequence from the current sim time and
// returns after the last release (manual: by advancing to it; real time:
// when the pacing reaches it).
func (d *Driver) Press(ctx context.Context, r control.PressRequest) (control.PressResult, error) {
	edges, err := r.Edges()
	if err != nil {
		return control.PressResult{}, err
	}
	var p *pending
	var rerr error
	err = d.call(ctx, func() {
		if rerr = d.refuse(); rerr != nil {
			return
		}
		if d.paused {
			rerr = apperr.Failed("paused", "time stands still, so a press would not end; resume first", nil)
			return
		}
		if d.pressed() {
			rerr = apperr.Failed("button_busy", "the button is pressed or a press is in progress", nil)
			return
		}
		start := d.now
		p = &pending{done: make(chan error, 1), res: control.PressResult{
			Seq: r.Seq, FirstT: start, LastT: start + edges[len(edges)-1].Offset, Edges: len(edges),
		}}
		for i, e := range edges {
			q := queued{t: start + e.Offset, ch: "button", v: e.V}
			if i == len(edges)-1 {
				q.press = p
			}
			d.enqueue(q)
		}
		d.presses = append(d.presses, p)
		if d.cfg.Manual {
			_, _ = d.advanceTo(ctx, p.res.LastT) // a halt fails p
		} else {
			d.applyDue()
		}
	})
	if err != nil {
		return control.PressResult{}, err
	}
	if rerr != nil {
		return control.PressResult{}, rerr
	}
	select {
	case err := <-p.done:
		return p.res, err
	case <-ctx.Done(): // the rest of the press goes on without its caller
		return control.PressResult{}, ctx.Err()
	case <-d.done:
		return control.PressResult{}, errStopping()
	}
}

// sync waits until every request sent before it has run (tests).
func (d *Driver) sync(ctx context.Context) error { return d.call(ctx, func() {}) }
