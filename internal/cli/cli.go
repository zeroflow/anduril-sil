// SPDX-License-Identifier: GPL-3.0-or-later

// Package cli is the asil command line: kong parsing, exactly one JSON
// value on stdout per command (watch: an NDJSON stream), exit classes 0, 1
// and 2, instance resolution, and the commands.
//
// Copied in outline from esphome-sil internal/cli at commit 5e52905
// (Execute, writeJSON, fail, exitSignal, --quiet, slog to stderr, signal
// context, stream relay, resolve), without the analyze verbs.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/alecthomas/kong"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/instance"
	"github.com/zeroflow/anduril-sil/internal/lifecycle"
	"github.com/zeroflow/anduril-sil/internal/supervisor"
)

// envInstance names the default instance of the instance commands.
const envInstance = "ASIL_INSTANCE"

// CLI is the command tree.
type CLI struct {
	Quiet bool `help:"Write nothing to stderr on success." short:"q"`

	Up        UpCmd        `cmd:"" help:"Build the firmware and start an instance; returns after the firmware's handshake."`
	Down      DownCmd      `cmd:"" help:"Stop an instance (stopped:false when it was not running)."`
	Status    StatusCmd    `cmd:"" help:"Print an instance's status."`
	List      ListCmd      `cmd:"" help:"List the live instances."`
	Set       SetCmd       `cmd:"" help:"Set inputs (button, vbat, temp; ambient with a plant) at one sim time: asil set vbat=3.2 temp=45."`
	Press     PressCmd     `cmd:"" help:"Press the button in click notation: NC (N clicks) or NH (N-1 clicks and a hold), N 1..20."`
	Step      StepCmd      `cmd:"" help:"Advance sim time of a manual instance (Go duration: 8s, 100ms)."`
	Watch     WatchCmd     `cmd:"" help:"Follow an instance as NDJSON: a snapshot line, one line per event, a stopped line."`
	Tailcap   TailcapCmd   `cmd:"" help:"Open the tailcap (cuts the power) or close it (boots the firmware with its EEPROM)."`
	Cell      CellCmd      `cmd:"" help:"Swap the cell: power cut, new cell, fresh boot; the light keeps its heat."`
	Pause     PauseCmd     `cmd:"" help:"Stop sim time of a real-time instance; step still works."`
	Resume    ResumeCmd    `cmd:"" help:"Let sim time go on after a pause."`
	Light     LightCmd     `cmd:"" help:"Go on with another light in the same instance."`
	Speed     SpeedCmd     `cmd:"" help:"Change the real-time speed factor (0.01 to 1000)."`
	Live      LiveCmd      `cmd:"" help:"Print the whole light as the web page sees it (needs up --web)."`
	History   HistoryCmd   `cmd:"" help:"Print the recent past for the scope (needs up --web)."`
	Catalog   CatalogCmd   `cmd:"" help:"List the lights, the cells that fit and the recordings of the running light."`
	Recording RecordingCmd `cmd:"" help:"Print a recording of the real light, its time counted from the start of the run."`
	Run       RunCmd       `cmd:"" help:"Run a scenario file against a firmware without an instance; the trace goes to --trace."`
	Check     CheckCmd     `cmd:"" help:"Run a target's suite: scenarios, invariants, goldens, known issues and bug replays; reports go to --out."`
	Compare   CompareCmd   `cmd:"" help:"Run a target's scenarios on two backends and compare the traces; report and traces go to --out."`
	Serve     ServeCmd     `cmd:"" hidden:"" help:"Run the supervisor of an instance (started by up)."`
}

// runEnv is what every command's Run gets.
type runEnv struct {
	context  context.Context
	stdout   io.Writer
	stderr   io.Writer
	quiet    bool
	result   any
	silent   bool // the command wrote stdout itself (watch)
	streamed bool // watch wrote at least one line
}

// exitSignal unwinds out of kong when it wants to exit (help).
type exitSignal int

// Main runs asil with args and returns the exit status.
func Main(args []string) int { return Execute(args, os.Stdout, os.Stderr) }

// Execute parses args, runs the command and writes its one JSON value (or
// the error object) to stdout. It returns the exit status.
func Execute(args []string, stdout, stderr io.Writer) int {
	env := &runEnv{stdout: stdout, stderr: stderr}
	var cli CLI
	// kong writes help to stderr: stdout carries JSON only.
	parser, err := kong.New(&cli,
		kong.Name("asil"),
		kong.Description("Software-in-the-loop bench for Anduril firmware: simulated lights driven over the sim-bus."),
		kong.Writers(stderr, stderr),
		kong.Exit(func(code int) { panic(exitSignal(code)) }),
		kong.Bind(env),
	)
	if err != nil {
		return fail(stdout, stderr, apperr.Infra("internal", err.Error(), nil))
	}
	var kctx *kong.Context
	if code, exited := catchExit(func() { kctx, err = parser.Parse(args) }); exited {
		if code == 0 {
			_ = writeJSON(stdout, map[string]any{"help": true})
			return 0
		}
		return fail(stdout, stderr, apperr.Failed("invalid_argument", "bad command line", nil))
	}
	if err != nil {
		return fail(stdout, stderr, apperr.Failed("invalid_argument", err.Error(), nil))
	}

	env.quiet = cli.Quiet
	if env.quiet {
		env.stderr = io.Discard
	}
	setupLogging(stderr, env.quiet)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	env.context = ctx
	if err := kctx.Run(); err != nil {
		if env.streamed {
			// the stream has started: stdout holds NDJSON, the error goes to stderr only
			ae := apperr.AsError(err)
			fmt.Fprintf(stderr, "asil: %s: %s\n", ae.Code, ae.Message)
			return apperr.ExitCode(ae)
		}
		return fail(stdout, stderr, err)
	}
	if env.silent {
		return 0
	}
	if err := writeJSON(stdout, env.result); err != nil {
		return fail(stdout, stderr, apperr.Infra("internal", "cannot write the result: "+err.Error(), nil))
	}
	return 0
}

func catchExit(f func()) (code int, exited bool) {
	defer func() {
		if r := recover(); r != nil {
			es, ok := r.(exitSignal)
			if !ok {
				panic(r)
			}
			code, exited = int(es), true
		}
	}()
	f()
	return 0, false
}

// setupLogging sends slog to stderr: text on a terminal, JSON otherwise;
// --quiet discards it.
func setupLogging(stderr io.Writer, quiet bool) {
	var h slog.Handler
	switch f, _ := stderr.(*os.File); {
	case quiet:
		h = slog.DiscardHandler
	case f != nil && isTerminal(f):
		h = slog.NewTextHandler(stderr, nil)
	default:
		h = slog.NewJSONHandler(stderr, nil)
	}
	slog.SetDefault(slog.New(h))
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// writeJSON is the only way a JSON value reaches stdout: the value is
// marshalled completely first, so an unencodable value writes nothing.
func writeJSON(w io.Writer, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}

type errorBody struct {
	Error *apperr.Error `json:"error"`
}

// fail prints the error object on stdout and a one-line message on stderr,
// and returns the exit status.
func fail(stdout, stderr io.Writer, err error) int {
	ae := apperr.AsError(err)
	if werr := writeJSON(stdout, errorBody{ae}); werr != nil {
		_ = writeJSON(stdout, errorBody{&apperr.Error{Code: ae.Code, Message: ae.Message, Exit: ae.Exit}})
	}
	fmt.Fprintf(stderr, "asil: %s: %s\n", ae.Code, ae.Message)
	return apperr.ExitCode(ae)
}

// ---------------------------------------------------------------- resolve

// InstanceFlag is how an instance command names its instance: a positional name
// where the command has one, and -i/--instance.
type InstanceFlag struct {
	Instance string `short:"i" help:"Instance name (default: $ASIL_INSTANCE, else the only live instance)."`
}

// resolveInstance names the instance: the command line, else
// $ASIL_INSTANCE, else the single live instance; otherwise
// instance_ambiguous with the live names in detail.candidates.
func resolveInstance(positional, flag string) (string, error) {
	if positional != "" && flag != "" && positional != flag {
		return "", apperr.Failed("invalid_argument", "the positional name and -i name different instances",
			map[string]any{"positional": positional, "instance": flag})
	}
	if positional != "" {
		return positional, nil
	}
	if flag != "" {
		return flag, nil
	}
	if v := os.Getenv(envInstance); v != "" {
		return v, nil
	}
	live, err := instance.Live()
	if err != nil {
		return "", err
	}
	if len(live) == 1 {
		return live[0], nil
	}
	msg := "no running instance found; pass a name or set " + envInstance
	if len(live) > 1 {
		msg = fmt.Sprintf("several instances are running (%s); pass a name or set %s", strings.Join(live, ", "), envInstance)
	}
	return "", apperr.Failed("instance_ambiguous", msg, map[string]any{"candidates": live})
}

// connect resolves the instance and returns a client for its live supervisor.
func connect(positional, flag string) (instance.Paths, *control.Client, error) {
	name, err := resolveInstance(positional, flag)
	if err != nil {
		return instance.Paths{}, nil, err
	}
	p, err := instance.PathsFor(name)
	if err != nil {
		return instance.Paths{}, nil, err
	}
	rf, err := instance.ReadRunFile(p)
	if err != nil {
		return instance.Paths{}, nil, err
	}
	return p, control.Dial(rf.APISock), nil
}

// parseMs reads a duration as a Go duration (2s, 60ms) or a bare number of
// milliseconds (2000).
func parseMs(flag, s string) (int64, error) {
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, apperr.Failed("invalid_argument", fmt.Sprintf("--%s needs a duration (2s, 60ms) or a number of ms, got %q", flag, s), map[string]any{flag: s})
	}
	return d.Milliseconds(), nil
}

// ---------------------------------------------------------------- commands

// UpCmd is `asil up`.
type UpCmd struct {
	Name string `arg:"" optional:"" help:"Instance name."`
	InstanceFlag
	Target       string   `default:"hank/emisar-d3aa" help:"Firmware target (fake: the fork's test firmware)."`
	Backend      string   `help:"Backend: host, avr, simavr or yasimavr (default: host where the target has it, else yasimavr, which avr means too)."`
	FW           string   `name:"fw" help:"Use this firmware binary instead of building --target."`
	Manual       bool     `help:"Manual time: sim time moves only on step and press."`
	Speed        float64  `default:"1" help:"Real-time speed factor (0.01 to 1000)."`
	Plant        string   `default:"auto" enum:"auto,on,none" help:"Plant: auto (on when the target has a light model), on or none (fixed vbat and temp)."`
	Battery      string   `help:"Plant: battery model id (default: the light model's)."`
	LED          string   `name:"led" help:"Plant: LED model id (default: the light's own; asil catalog lists those that fit)."`
	SOC          *float64 `name:"soc" help:"Plant: state of charge at boot, 0 to 1 (default 1)."`
	Ambient      *float64 `help:"Plant: ambient temperature, -40 to 60 C (default 25)."`
	SensorOffset *float64 `name:"sensor-offset" help:"Plant: error of the light's temperature sensor, -10 to 10 C (default 0, an exact one; asil catalog names the measured light's). Write --sensor-offset=-8.1."`
	VBat         *float64 `name:"vbat" help:"Without a plant: battery voltage at boot (V, default 3.7)."`
	Temp         *float64 `help:"Without a plant: temperature at boot (C, default 25)."`
	FreshEEPROM  bool     `name:"fresh-eeprom" help:"Start from an erased EEPROM (also allows a target change)."`
	WallLimit    string   `default:"10s" help:"The firmware's --wall-limit (whole seconds, 0 = off)."`
	Web          bool     `help:"Serve the web page of the instance; without authentication."`
	Listen       string   `help:"Web: IP address to listen on (default 127.0.0.1, this machine only; 0.0.0.0 is the whole network)."`
	WebPort      int      `help:"Web: port (default: the instance's own, chosen once from 8054 on)."`
	AllowHost    []string `help:"Web: another host name the page may be opened by (repeatable)."`
	UIDir        string   `name:"ui-dir" help:"Web: serve the page from this directory instead of the binary (page development)."`
}

// Run implements `asil up`.
func (c *UpCmd) Run(env *runEnv) error {
	name := c.Name
	if name == "" {
		name = c.Instance
	}
	if name == "" {
		name = os.Getenv(envInstance)
	}
	if name == "" {
		return apperr.Failed("invalid_argument", "up needs an instance name", nil)
	}
	ms, err := parseMs("wall-limit", c.WallLimit)
	if err != nil {
		return err
	}
	res, err := lifecycle.Up(env.context, lifecycle.UpOptions{
		Name: name, Target: c.Target, Backend: c.Backend, FW: c.FW, Manual: c.Manual, Speed: c.Speed,
		Plant: c.Plant, Battery: c.Battery, LED: c.LED, SOC: c.SOC, Ambient: c.Ambient, SensorOffset: c.SensorOffset,
		VBat: c.VBat, Temp: c.Temp, FreshEEPROM: c.FreshEEPROM, WallLimitS: int((ms + 999) / 1000),
		Web: c.Web, Listen: c.Listen, WebPort: c.WebPort, AllowHosts: c.AllowHost, UIDir: c.UIDir,
	})
	env.result = res
	return err
}

// DownCmd is `asil down`.
type DownCmd struct {
	Name string `arg:"" optional:"" help:"Instance name."`
	InstanceFlag
}

// Run implements `asil down`.
func (c *DownCmd) Run(env *runEnv) error {
	name, err := resolveInstance(c.Name, c.Instance)
	if err != nil {
		return err
	}
	res, err := lifecycle.Down(env.context, name)
	env.result = res
	return err
}

// StatusCmd is `asil status`.
type StatusCmd struct {
	Name string `arg:"" optional:"" help:"Instance name."`
	InstanceFlag
}

// Run implements `asil status`.
func (c *StatusCmd) Run(env *runEnv) error {
	_, client, err := connect(c.Name, c.Instance)
	if err != nil {
		return err
	}
	st, err := client.Status(env.context)
	env.result = st
	return err
}

// ListCmd is `asil list`.
type ListCmd struct{}

// ListEntry is one live instance.
type ListEntry struct {
	Instance string `json:"instance"`
	PID      int    `json:"pid"`
	Phase    string `json:"phase"`
	Target   string `json:"target"`
	Mode     string `json:"mode"`
	T        int64  `json:"t"`
}

// Run implements `asil list`.
func (c *ListCmd) Run(env *runEnv) error {
	live, err := instance.Live()
	if err != nil {
		return err
	}
	out := []ListEntry{}
	for _, name := range live {
		_, client, err := connect(name, "")
		if err != nil {
			continue // stopped meanwhile
		}
		st, err := client.Status(env.context)
		if err != nil {
			continue
		}
		out = append(out, ListEntry{Instance: name, PID: st.PID, Phase: st.Phase, Target: st.Target, Mode: st.Mode, T: st.T})
	}
	env.result = map[string]any{"instances": out}
	return nil
}

// SetCmd is `asil set`.
type SetCmd struct {
	Values []string `arg:"" help:"CH=V pairs: button (0/1), vbat (V), temp (C); with a plant ambient (C) instead of vbat and temp."`
	InstanceFlag
}

// Run implements `asil set`.
func (c *SetCmd) Run(env *runEnv) error {
	var req control.SetRequest
	for _, kv := range c.Values {
		ch, raw, ok := strings.Cut(kv, "=")
		if !ok || ch == "" {
			return apperr.Failed("invalid_argument", fmt.Sprintf("%q is not CH=V", kv), map[string]any{"arg": kv})
		}
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			if cerr := control.CheckInput(ch, 0); cerr != nil {
				return cerr // unknown channel first
			}
			return apperr.Failed("value_out_of_range", fmt.Sprintf("%s=%s is not a number", ch, raw), map[string]any{"ch": ch, "v": raw})
		}
		req.Values = append(req.Values, control.Value{Ch: ch, V: v})
	}
	if err := req.Validate(); err != nil {
		return err
	}
	_, client, err := connect("", c.Instance)
	if err != nil {
		return err
	}
	res, err := client.Set(env.context, req)
	env.result = res
	return err
}

// PressCmd is `asil press`.
type PressCmd struct {
	Seq   string `arg:"" help:"NC or NH, N 1..20."`
	Press string `default:"60ms" help:"How long a click holds the button."`
	Gap   string `default:"120ms" help:"Time between clicks."`
	Hold  string `default:"500ms" help:"How long the H of NH holds the button."`
	InstanceFlag
}

// Run implements `asil press`.
func (c *PressCmd) Run(env *runEnv) error {
	req := control.PressRequest{Seq: c.Seq}
	var err error
	if req.PressMs, err = parseMs("press", c.Press); err != nil {
		return err
	}
	if req.GapMs, err = parseMs("gap", c.Gap); err != nil {
		return err
	}
	if req.HoldMs, err = parseMs("hold", c.Hold); err != nil {
		return err
	}
	if _, err := req.Edges(); err != nil {
		return err
	}
	_, client, err := connect("", c.Instance)
	if err != nil {
		return err
	}
	res, err := client.Press(env.context, req)
	env.result = res
	return err
}

// StepCmd is `asil step`.
type StepCmd struct {
	Duration string `arg:"" help:"How far to advance (Go duration: 8s, 100ms)."`
	InstanceFlag
}

// Run implements `asil step`.
func (c *StepCmd) Run(env *runEnv) error {
	d, err := time.ParseDuration(c.Duration)
	if err != nil {
		return apperr.Failed("invalid_argument", fmt.Sprintf("step needs a Go duration (8s, 100ms), got %q", c.Duration), map[string]any{"duration": c.Duration})
	}
	req := control.StepRequest{Us: d.Microseconds()}
	if err := req.Validate(); err != nil {
		return err
	}
	_, client, err := connect("", c.Instance)
	if err != nil {
		return err
	}
	res, err := client.Step(env.context, req)
	env.result = res
	return err
}

// WatchCmd is `asil watch`.
type WatchCmd struct {
	Name  string   `arg:"" optional:"" help:"Instance name."`
	Kind  []string `help:"Only these kinds (in, out, boot, end, phase), comma separated."`
	Ch    string   `help:"Only in/out events of channels matching this shell pattern."`
	Count int      `help:"End after N events that pass the filter (0: until the instance stops)."`
	InstanceFlag
}

// Run implements `asil watch`: NDJSON lines on stdout as they come.
func (c *WatchCmd) Run(env *runEnv) error {
	if c.Count < 0 {
		return apperr.Failed("invalid_argument", "--count must not be negative", map[string]any{"count": c.Count})
	}
	req := control.WatchRequest{Kinds: c.Kind, Ch: c.Ch}
	if err := req.Validate(); err != nil {
		return err
	}
	_, client, err := connect(c.Name, c.Instance)
	if err != nil {
		return err
	}
	env.silent = true
	n := 0
	return client.Watch(env.context, req, func(v any) error {
		line := v.(json.RawMessage)
		if _, err := env.stdout.Write(append(line, '\n')); err != nil {
			return err
		}
		env.streamed = true
		var h struct {
			K string `json:"k"`
		}
		_ = json.Unmarshal(line, &h)
		if c.Count > 0 && h.K != "snapshot" && h.K != "lagged" && h.K != "stopped" {
			if n++; n == c.Count {
				return control.ErrStopRelay
			}
		}
		return nil
	})
}

// ServeCmd is the hidden `asil serve NAME`.
type ServeCmd struct {
	Name string `arg:""`
}

// Run implements `asil serve`.
func (c *ServeCmd) Run(env *runEnv) error {
	env.silent = true
	err := supervisor.Serve(env.context, c.Name, slog.Default(), supervisor.Options{Switch: lifecycle.SwitchLight})
	if err != nil && errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
