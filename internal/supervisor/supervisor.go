// SPDX-License-Identifier: GPL-3.0-or-later

// Package supervisor is `asil serve NAME`: the process that owns one
// instance's firmware through the driver (driver.go) and serves the control
// API on the instance's socket.
//
// Copied in outline from esphome-sil internal/supervisor at commit 5e52905
// (run file first, control socket, signal and down shutdown path, watch
// join), without the engine, the ESPHome probe, faults, fans and logs.
// The web listener is there with --web only (page.go).
package supervisor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/bus"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/events"
	"github.com/zeroflow/anduril-sil/internal/instance"
	"github.com/zeroflow/anduril-sil/internal/web"
)

// Options are test hooks; the zero value is production.
type Options struct {
	Clock      clock.Clock
	NewSession func(stderr *os.File) Session
	// Switch prepares spec for another light: its firmware is built and its plant resolved, nothing
	// else is touched. Speed, room temperature
	// and pause follow when this run has ended. Without it `asil light` is refused.
	Switch func(ctx context.Context, p instance.Paths, spec instance.Spec, r control.LightRequest) (instance.Spec, error)
}

type supervisor struct {
	paths  instance.Paths
	spec   instance.Spec
	log    *slog.Logger
	broker *events.Broker
	d      *Driver

	downOnce sync.Once
	downReq  chan struct{}
	switchFn func(ctx context.Context, r control.LightRequest) (instance.Spec, error)
	led      string         // that was asked for with the next light
	keepCell bool           // the next run has the same light with another LED: cell and sensor error stay
	switchMu sync.Mutex     // held while a switch is being prepared, and for good once one is agreed
	next     *instance.Spec // the light to go on with; set before nextReq is closed
	nextReq  chan struct{}
	life     context.Context // ends when this run is asked to end
	stateMu  sync.Mutex      // guards the two
	pending  *control.Switching
	failed   *control.SwitchError
	ending   chan struct{}   // closed once the firmware is stopped: streams say so and end
	stopped  chan struct{}   // closed once the firmware is stopped and the streams ended
	sigDone  <-chan struct{} // closed by a signal

	clock    clock.Clock
	streamMu sync.Mutex
	closing  bool           // no new streams once shutdown has begun
	streams  sync.WaitGroup // the watch streams still running
}

// streamDrain bounds how long shutdown waits for watch streams to send their
// last events and the stopped line (a reader that stopped reading).
const streamDrain = 5 * time.Second

// Serve runs the supervisor for instance name until `asil down` or a
// SIGTERM or SIGINT arrives; both take the same shutdown path. `asil light` ends the run
// too, and the same process goes on with the other light: same PID, port and run.json.
func Serve(ctx context.Context, name string, log *slog.Logger, opt Options) error {
	h := handover{run: 1}
	for {
		again, err := serve(ctx, name, log, opt, &h)
		if err != nil || !again {
			return err
		}
		h.run++
	}
}

// handover is what one run of an instance leaves to the next.
type handover struct {
	run int
	// prev is the light, as it was set when it ended, to go back to if the firmware of this run
	// does not start.
	prev *instance.Spec
	// failed says why the last switch failed.
	failed *control.SwitchError
	// led was asked for with the light that starts now.
	led string
}

func serve(ctx context.Context, name string, log *slog.Logger, opt Options, h *handover) (again bool, err error) {
	p, err := instance.PathsFor(name)
	if err != nil {
		return false, err
	}
	spec, err := instance.ReadSpec(p)
	if err != nil {
		return false, err
	}
	if opt.Clock == nil {
		opt.Clock = clock.NewReal()
	}
	log = log.With("instance", name)
	mode := control.ModeRealtime
	if spec.Manual {
		mode = control.ModeManual
	}

	// run.json is written before anything is started, so a half-started
	// instance can be found and stopped.
	rf := instance.RunFile{Schema: 1, Instance: name, PID: os.Getpid(), RunDir: p.RunDir, APISock: p.APISock(),
		Target: spec.Target, Mode: mode, Speed: spec.Speed}
	if spec.Plant != nil {
		sum := spec.Plant.Summary()
		rf.Plant = &sum
	}
	var webInfo *instance.WebInfo
	if spec.Web != nil {
		webInfo = &spec.Web.WebInfo
		rf.Web = webInfo
	}
	if err := instance.WriteRunFile(p, rf); err != nil {
		return false, err
	}
	defer func() {
		if again {
			return // the next run replaces both
		}
		_ = os.Remove(p.RunJSON())
		_ = os.Remove(p.APISock())
	}()

	fwLog, err := os.OpenFile(p.FirmwareLog(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return false, apperr.Infra("run_file_failed", "cannot open firmware.log", map[string]any{"path": p.FirmwareLog(), "error": err.Error()})
	}
	defer fwLog.Close()
	newSession := func() Session { return bus.NewSession(bus.Options{Stderr: fwLog}) }
	if opt.NewSession != nil {
		newSession = func() Session { return opt.NewSession(fwLog) }
	}
	args := []string{"--eeprom", spec.EEPROM, "--wall-limit", strconv.Itoa(spec.WallLimitS)}
	args = append(args, spec.Args...)

	s := &supervisor{paths: p, spec: spec, log: log, broker: events.NewBroker(),
		downReq: make(chan struct{}), nextReq: make(chan struct{}), ending: make(chan struct{}), stopped: make(chan struct{}), clock: opt.Clock}
	s.failed = h.failed
	var started func(error)
	if prev := h.prev; prev != nil {
		s.setSwitching(control.LightRequest{Target: spec.Target, LED: h.led}, control.SwitchStarting)
		s.switchMu.Lock() // until the firmware runs; if it does not, this run is over
		started = func(err error) {
			if err == nil {
				s.setSwitching(control.LightRequest{}, "")
				s.switchMu.Unlock()
				return
			}
			back := *prev
			s.next = &back
			s.fail(control.LightRequest{Target: spec.Target, LED: h.led}, apperr.Infra("firmware_start_failed", "the firmware of "+spec.Target+" did not start: "+err.Error(), nil))
			close(s.nextReq)
		}
	}
	h.prev = nil
	if opt.Switch != nil {
		s.switchFn = func(ctx context.Context, r control.LightRequest) (instance.Spec, error) {
			return opt.Switch(ctx, p, spec, r)
		}
	}
	s.d = NewDriver(DriverConfig{
		Instance: name, Backend: spec.Backend, PID: os.Getpid(), Manual: spec.Manual, Speed: spec.Speed, Paused: spec.Paused,
		VBat: spec.VBat, Temp: spec.Temp, Plant: spec.Plant, Clock: opt.Clock, Broker: s.broker, Log: log,
		Command:    func() *exec.Cmd { return exec.Command(spec.Firmware, args...) },
		NewSession: newSession,
		Record:     spec.Web != nil,
		Session:    fmt.Sprintf("%d.%d-%s", os.Getpid(), h.run, clock.WallStamp()),
		Web:        webInfo,
		Started:    started,
	})

	// Bound before anything starts: a taken port ends the supervisor.
	var webLn net.Listener
	if spec.Web != nil {
		if webLn, err = instance.ListenWeb(spec.Web.Listen, spec.Web.Port); err != nil {
			return false, err
		}
		defer webLn.Close()
	}

	ln, err := control.Listen(p.APISock())
	if err != nil {
		return false, err
	}
	drvCtx, drvCancel := context.WithCancel(context.Background())
	s.life = drvCtx
	srvCtx, srvCancel := context.WithCancel(context.Background())
	srvDone := make(chan error, 1)
	go func() { srvDone <- control.ServeListener(srvCtx, ln, control.NewHandler(s)) }()
	webDone := make(chan error, 1)
	if webLn == nil {
		webDone <- nil
	} else {
		h := web.Guard(web.NewHandler(s, web.Options{Static: s.staticFS(), Clock: opt.Clock, Log: log}),
			web.GuardOptions{AllowHosts: spec.Web.AllowHosts})
		go func() {
			webDone <- web.Serve(srvCtx, web.Limit(webLn, opt.Clock, web.ListenerOptions{}), web.LimitBody(h, opt.Clock, 0))
		}()
		log.Info("web page serving", "url", webInfo.URL)
	}

	go s.d.Run(drvCtx)
	log.Info("instance serving", "pid", os.Getpid(), "api_sock", p.APISock(), "firmware", spec.Firmware, "mode", mode)

	sigCtx, stopSignals := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stopSignals()
	s.sigDone = sigCtx.Done()
	select {
	case <-sigCtx.Done():
		log.Info("shutdown requested by signal")
	case <-s.downReq:
		log.Info("shutdown requested by down")
	case <-s.nextReq:
		log.Info("switching the light", "target", s.next.Target)
	}
	// The firmware ends with bye before the streams end with their stopped
	// line and before run.json and the socket go away.
	drvCancel()
	<-s.d.Done()
	s.streamMu.Lock()
	s.closing = true
	s.streamMu.Unlock()
	s.broker.Close()
	close(s.ending)
	s.waitStreams()
	close(s.stopped)
	srvCancel()
	srvErr := errors.Join(<-srvDone, <-webDone)
	log.Info("instance stopped")
	if srvErr != nil || s.switchTo() == "" {
		return false, srvErr
	}
	h.failed = s.failed
	next := *s.next
	if h.failed == nil { // a switch, not the way back from one
		now := s.d.Settings(spec)
		h.prev, h.led = &now, s.led
		next.Speed, next.Paused = now.Speed, now.Paused
		if now.Plant != nil && next.Plant != nil {
			pc := *next.Plant
			pc.Ambient = now.Plant.Ambient
			if s.keepCell {
				pc.Battery, pc.SOC, pc.SensorOffset = now.Plant.Battery, now.Plant.SOC, now.Plant.SensorOffset
			}
			next.Plant = &pc
		}
	}
	if err := instance.WriteSpec(p, next); err != nil {
		return false, err
	}
	return true, nil
}

// waitStreams waits until every watch stream has sent its stopped line, or
// streamDrain has passed.
func (s *supervisor) waitStreams() {
	done := make(chan struct{})
	go func() { s.streams.Wait(); close(done) }()
	t := s.clock.NewTimer(streamDrain)
	defer t.Stop()
	select {
	case <-done:
	case <-t.C():
		s.log.Warn("watch streams did not end in time", "timeout", streamDrain)
	}
}

// switchTo is the target that this run is followed by. A down or a signal that came in
// meanwhile wins: then there is none.
func (s *supervisor) switchTo() string {
	select {
	case <-s.nextReq:
	default:
		return ""
	}
	select {
	case <-s.downReq:
		return ""
	case <-s.sigDone:
		return ""
	default:
		return s.next.Target
	}
}

func (s *supervisor) stoppedLine() control.StoppedLine {
	return control.StoppedLine{T: s.d.Status().T, K: "stopped", Restart: s.switchTo()}
}

// setSwitching tells the pages what is going on; an empty request ends it.
func (s *supervisor) setSwitching(r control.LightRequest, phase string) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.pending = nil
	if r.Target != "" {
		s.pending, s.failed = &control.Switching{Target: r.Target, LED: r.LED, Phase: phase}, nil
	}
}

func (s *supervisor) fail(r control.LightRequest, err error) {
	e := apperr.AsError(err)
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.pending, s.failed = nil, &control.SwitchError{Target: r.Target, LED: r.LED, Code: e.Code, Message: e.Message, Detail: e.Detail}
}

// dress adds to the driver's state what only the supervisor knows.
func (s *supervisor) dress(l *control.Live) {
	l.Firmware.UI = s.ui()
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	l.Switching, l.SwitchError = s.pending, s.failed
}

// Light implements control.Control. The running light goes on while the other one is built, and
// stays if that fails. Then this run ends and Serve starts the next.
func (s *supervisor) Light(ctx context.Context, r control.LightRequest) (control.LightResult, error) {
	if s.switchFn == nil {
		return control.LightResult{}, apperr.Failed("wrong_mode", "this instance cannot switch its light", nil)
	}
	if !s.switchMu.TryLock() {
		return control.LightResult{}, apperr.Failed("light_switching", "another light is being started already", nil)
	}
	if r.Target == "" {
		r.Target = s.spec.Target
	}
	s.setSwitching(r, control.SwitchBuilding)
	// not ctx: a page that is closed or sleeps meanwhile does not stop it
	next, err := s.switchFn(s.life, r)
	if err != nil {
		s.fail(r, err)
		s.switchMu.Unlock()
		return control.LightResult{}, err
	}
	s.setSwitching(r, control.SwitchStarting)
	s.next, s.led = &next, r.LED
	s.keepCell = r.LED != "" && r.Target == s.spec.Target
	close(s.nextReq)
	select {
	case <-s.stopped:
	case <-ctx.Done():
	}
	out := control.LightResult{Target: r.Target, T: s.d.Status().T}
	if next.Plant != nil {
		sum := next.Plant.Summary()
		out.Light, out.LED, out.LEDName, out.Tier = sum.LightName, sum.LED, sum.LEDName, sum.Tier
	}
	return out, nil
}

// Status implements control.Control.
func (s *supervisor) Status(context.Context) (control.Status, error) { return s.d.Status(), nil }

// Down implements control.Control: it answers once the firmware is stopped
// and every stream has ended; the process exits after the reply.
func (s *supervisor) Down(ctx context.Context) (control.DownResult, error) {
	s.downOnce.Do(func() { close(s.downReq) })
	select {
	case <-s.stopped:
	case <-ctx.Done():
		return control.DownResult{}, ctx.Err()
	}
	return control.DownResult{Instance: s.paths.Name, Stopped: true}, nil
}

// Set implements control.Control.
func (s *supervisor) Set(ctx context.Context, r control.SetRequest) (control.SetResult, error) {
	return s.d.Set(ctx, r)
}

// Press implements control.Control.
func (s *supervisor) Press(ctx context.Context, r control.PressRequest) (control.PressResult, error) {
	return s.d.Press(ctx, r)
}

// Step implements control.Control.
func (s *supervisor) Step(ctx context.Context, r control.StepRequest) (control.StepResult, error) {
	return s.d.Step(ctx, r)
}

// Watch implements control.Control (design D6): the snapshot with the seq of
// the last event it includes, then every later event that passes the
// filter, in seq order, then the stopped line. A reader that cannot keep up
// loses events and is told with a lagged line; it never slows the driver.
func (s *supervisor) Watch(ctx context.Context, req control.WatchRequest, send func(v any) error) error {
	if err := req.Validate(); err != nil {
		return err
	}
	if !s.joinStream() {
		return errStopping()
	}
	defer s.streams.Done()
	sub, snap, seq, err := s.d.Subscribe(req.Kinds)
	switch {
	case errors.Is(err, events.ErrTooMany):
		return apperr.Infra("too_many_streams", "this instance already serves 16 streams; close one first",
			map[string]any{"limit": events.MaxSubscribers})
	case errors.Is(err, events.ErrClosed):
		return errStopping()
	case err != nil:
		return apperr.Failed("invalid_argument", err.Error(), nil)
	}
	defer sub.Close()
	if err := send(control.SnapshotLine{T: snap.T, K: "snapshot", Seq: seq, Status: snap}); err != nil {
		return err
	}
	for {
		select {
		case ev, ok := <-sub.C():
			if !ok {
				return send(s.stoppedLine())
			}
			if !req.Match(ev) {
				continue
			}
			if err := send(ev); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
