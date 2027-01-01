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
}

type supervisor struct {
	paths  instance.Paths
	spec   instance.Spec
	log    *slog.Logger
	broker *events.Broker
	d      *Driver

	downOnce sync.Once
	downReq  chan struct{}
	ending   chan struct{} // closed once the firmware is stopped: streams say so and end
	stopped  chan struct{} // closed once the firmware is stopped and the streams ended

	clock    clock.Clock
	streamMu sync.Mutex
	closing  bool           // no new streams once shutdown has begun
	streams  sync.WaitGroup // the watch streams still running
}

// streamDrain bounds how long shutdown waits for watch streams to send their
// last events and the stopped line (a reader that stopped reading).
const streamDrain = 5 * time.Second

// Serve runs the supervisor for instance name until `asil down` or a
// SIGTERM or SIGINT arrives; both take the same shutdown path.
func Serve(ctx context.Context, name string, log *slog.Logger, opt Options) error {
	p, err := instance.PathsFor(name)
	if err != nil {
		return err
	}
	spec, err := instance.ReadSpec(p)
	if err != nil {
		return err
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
		return err
	}
	defer func() {
		_ = os.Remove(p.RunJSON())
		_ = os.Remove(p.APISock())
	}()

	fwLog, err := os.OpenFile(p.FirmwareLog(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return apperr.Infra("run_file_failed", "cannot open firmware.log", map[string]any{"path": p.FirmwareLog(), "error": err.Error()})
	}
	defer fwLog.Close()
	newSession := func() Session { return bus.NewSession(bus.Options{Stderr: fwLog}) }
	if opt.NewSession != nil {
		newSession = func() Session { return opt.NewSession(fwLog) }
	}
	args := []string{"--eeprom", spec.EEPROM, "--wall-limit", strconv.Itoa(spec.WallLimitS)}
	args = append(args, spec.Args...)

	s := &supervisor{paths: p, spec: spec, log: log, broker: events.NewBroker(),
		downReq: make(chan struct{}), ending: make(chan struct{}), stopped: make(chan struct{}), clock: opt.Clock}
	s.d = NewDriver(DriverConfig{
		Instance: name, Backend: spec.Backend, PID: os.Getpid(), Manual: spec.Manual, Speed: spec.Speed,
		VBat: spec.VBat, Temp: spec.Temp, Plant: spec.Plant, Clock: opt.Clock, Broker: s.broker, Log: log,
		Command:    func() *exec.Cmd { return exec.Command(spec.Firmware, args...) },
		NewSession: newSession,
		Record:     spec.Web != nil,
		Session:    fmt.Sprintf("%d-%s", os.Getpid(), clock.WallStamp()),
		Web:        webInfo,
	})

	// Bound before anything starts: a taken port ends the supervisor.
	var webLn net.Listener
	if spec.Web != nil {
		if webLn, err = instance.ListenWeb(spec.Web.Listen, spec.Web.Port); err != nil {
			return err
		}
		defer webLn.Close()
	}

	ln, err := control.Listen(p.APISock())
	if err != nil {
		return err
	}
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

	drvCtx, drvCancel := context.WithCancel(context.Background())
	go s.d.Run(drvCtx)
	log.Info("instance serving", "pid", os.Getpid(), "api_sock", p.APISock(), "firmware", spec.Firmware, "mode", mode)

	sigCtx, stopSignals := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stopSignals()
	select {
	case <-sigCtx.Done():
		log.Info("shutdown requested by signal")
	case <-s.downReq:
		log.Info("shutdown requested by down")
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
	return srvErr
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
				return send(control.StoppedLine{T: s.d.Status().T, K: "stopped"})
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
