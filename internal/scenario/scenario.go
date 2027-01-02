// SPDX-License-Identifier: GPL-3.0-or-later

// Package scenario runs a scripted input sequence against a host firmware
// over the lockstep sim-bus and writes an NDJSON trace.
//
// A scenario is JSON:
//
//	{
//	  "initial": [{"ch": "vbat", "v": 3.7}, {"ch": "temp", "v": 25}],
//	  "events":  [{"t_ms": 8000, "ch": "button", "v": 1},
//	              {"t_ms": 8100, "ch": "button", "v": 0}],
//	  "end_ms":  20000,
//	  "env":     {"adc_noise_lsb": 2, "seed": 1}
//	}
//
// The optional env block starts the firmware with seeded ADC noise
// (--adc-noise SIGMA --seed N): sigma in ADC steps, seed a non-negative
// integer. Without it the firmware runs without noise.
//
// The initial inputs form the handshake snapshot. Each event takes effect at
// its time exactly: the driver grants time up to it, sets the input and goes
// on. The trace has one line per input change, output change and the run
// end, with sim time t in µs and the keys in a fixed order:
//
//	{"t":8000000,"k":"in","ch":"button","v":1}
//	{"t":8000000,"k":"out","ch":"sleep","v":0}
//	{"t":20000000,"k":"end","reason":"bye","status":0}
//
// Grant boundaries (done) are not traced, so the trace does not depend on
// how the driver splits time into grants.
package scenario

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"

	"github.com/zeroflow/anduril-sil/internal/bus"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// Input is one input value.
type Input struct {
	Ch string  `json:"ch"`
	V  float64 `json:"v"`
}

// Event is an input change at a sim time in milliseconds.
type Event struct {
	TMs int64   `json:"t_ms"`
	Ch  string  `json:"ch"`
	V   float64 `json:"v"`
}

// Scenario is a scripted run.
type Scenario struct {
	Initial []Input `json:"initial"`
	Events  []Event `json:"events"`
	EndMs   int64   `json:"end_ms"`
	// Plant, when present, runs the plant of the run's target: it drives
	// vbat and temp, and events may change ambient.
	Plant *PlantBlock `json:"plant,omitempty"`
	// Env, when present, sets the firmware's environment noise.
	Env *EnvBlock `json:"env,omitempty"`
}

// EnvBlock is the scenario's environment: seeded ADC noise.
type EnvBlock struct {
	ADCNoiseLSB float64 `json:"adc_noise_lsb"`
	Seed        float64 `json:"seed"`
}

// maxSeed keeps a seed exact in a JSON number (float64).
const maxSeed = 1 << 53

// Args are the firmware arguments of the block.
func (e *EnvBlock) Args() []string {
	return []string{"--adc-noise", strconv.FormatFloat(e.ADCNoiseLSB, 'g', -1, 64),
		"--seed", strconv.FormatUint(uint64(e.Seed), 10)}
}

// PlantBlock chooses the plant's battery, LED and start state; absent values
// take the defaults of asil up.
type PlantBlock struct {
	Battery string   `json:"battery"`
	LED     string   `json:"led"` // "" for the light's own
	SOC     *float64 `json:"soc"`
	Ambient *float64 `json:"ambient"`
	// SensorOffset is the error of the MCU's temperature sensor of one real light, C
	SensorOffset float64 `json:"sensor_offset"`
}

// Choice is the block as a plant choice.
func (b *PlantBlock) Choice() plant.Choice {
	ch := plant.Choice{Battery: b.Battery, LED: b.LED, SOC: plant.DefaultSOC, Ambient: plant.DefaultAmbient, SensorOffset: b.SensorOffset}
	if b.SOC != nil {
		ch.SOC = *b.SOC
	}
	if b.Ambient != nil {
		ch.Ambient = *b.Ambient
	}
	return ch
}

// Load reads and validates a scenario file.
func Load(path string) (*Scenario, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse decodes and validates a scenario. Unknown fields are errors.
func Parse(b []byte) (*Scenario, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var sc Scenario
	if err := dec.Decode(&sc); err != nil {
		return nil, fmt.Errorf("scenario: %w", err)
	}
	if err := sc.Validate(); err != nil {
		return nil, err
	}
	return &sc, nil
}

// Validate checks times and channel names. Events keep their order; events
// at the same time apply in file order.
func (sc *Scenario) Validate() error {
	if sc.EndMs <= 0 {
		return errors.New("scenario: end_ms must be > 0")
	}
	if e := sc.Env; e != nil {
		if !(e.ADCNoiseLSB >= 0 && e.ADCNoiseLSB <= 1000) {
			return fmt.Errorf("scenario: env.adc_noise_lsb %g must be in 0..1000 (ADC steps)", e.ADCNoiseLSB)
		}
		if e.Seed < 0 || e.Seed != float64(int64(e.Seed)) || e.Seed > maxSeed {
			return fmt.Errorf("scenario: env.seed %g must be a non-negative integer", e.Seed)
		}
	}
	// with a plant, vbat and temp are the plant's; ambient needs one
	owned := func(ch string) error {
		switch {
		case sc.Plant != nil && (ch == plant.ChVBat || ch == plant.ChTemp):
			return fmt.Errorf("the plant drives %s; set ambient instead, or drop the plant block", ch)
		case sc.Plant == nil && ch == plant.ChAmbient:
			return errors.New("ambient needs a plant block")
		}
		return nil
	}
	for i, in := range sc.Initial {
		if in.Ch == "" {
			return fmt.Errorf("scenario: initial[%d] has no ch", i)
		}
		if err := owned(in.Ch); err != nil {
			return fmt.Errorf("scenario: initial[%d]: %w", i, err)
		}
		if in.Ch == plant.ChAmbient {
			return fmt.Errorf("scenario: initial[%d]: the start ambient goes into the plant block", i)
		}
	}
	for i, ev := range sc.Events {
		if ev.Ch == "" {
			return fmt.Errorf("scenario: events[%d] has no ch", i)
		}
		if err := owned(ev.Ch); err != nil {
			return fmt.Errorf("scenario: events[%d]: %w", i, err)
		}
		if ev.TMs < 0 || ev.TMs > sc.EndMs {
			return fmt.Errorf("scenario: events[%d] at %d ms is outside 0..end_ms (%d)", i, ev.TMs, sc.EndMs)
		}
		if i > 0 && ev.TMs < sc.Events[i-1].TMs {
			return fmt.Errorf("scenario: events[%d] at %d ms is earlier than the one before", i, ev.TMs)
		}
	}
	return nil
}

// Options configure a run.
type Options struct {
	// GrantUs is the longest grant in µs; 0 grants straight to the next event.
	GrantUs int64
	// EEPROM is the firmware's EEPROM file (--eeprom); "" keeps it in memory.
	EEPROM string
	// Args are extra firmware arguments, e.g. "--test-no-adc".
	Args []string
	// Stderr receives the firmware's stderr; nil captures it into End.Stderr.
	Stderr io.Writer
	// Hello, when set, receives the firmware's hello once the handshake is
	// done (asil run reports its target and commit).
	Hello *bus.Hello
	// Plant is the resolved plant of a scenario with a plant block (the
	// caller loads the models); nil without one.
	Plant *plant.Config
}

// Run starts fw, plays the scenario and writes the trace. It returns how the
// firmware ended. A run that the firmware ends early (no_progress, reset,
// ...) is not an error: the trace and End record it.
func Run(ctx context.Context, fw string, sc *Scenario, trace io.Writer, opt Options) (bus.End, error) {
	w := bufio.NewWriter(trace)
	defer w.Flush()

	s := bus.NewSession(bus.Options{Stderr: opt.Stderr})
	var p *plant.Plant
	if opt.Plant != nil {
		// the plant's boot inputs first, then the file's, then ambient and
		// the plant's debug values (the supervisor's order at boot)
		p = plant.New(opt.Plant)
		in, dbg := p.Boot()
		for _, v := range in {
			s.Set(v.Ch, v.V)
			writeIn(w, 0, v.Ch, v.V)
		}
		for _, in := range sc.Initial {
			s.Set(in.Ch, in.V)
			writeIn(w, 0, in.Ch, in.V)
		}
		writeIn(w, 0, plant.ChAmbient, opt.Plant.Ambient)
		for _, v := range dbg {
			writeOutV(w, 0, v.Ch, v.V)
		}
	} else {
		for _, in := range sc.Initial {
			s.Set(in.Ch, in.V)
			writeIn(w, 0, in.Ch, in.V)
		}
	}
	args := append([]string{}, opt.Args...)
	if sc.Env != nil {
		args = append(args, sc.Env.Args()...)
	}
	if opt.EEPROM != "" {
		args = append(args, "--eeprom", opt.EEPROM)
	}
	if err := s.Start(ctx, exec.CommandContext(ctx, fw, args...)); err != nil {
		end, _ := s.Stop()
		return end, err
	}
	if opt.Hello != nil {
		*opt.Hello = s.Hello()
	}

	endUs := sc.EndMs * 1000
	next := 0 // next event
	now := int64(0)
	for {
		// events due now take effect before the next grant
		for next < len(sc.Events) && sc.Events[next].TMs*1000 == now {
			ev := sc.Events[next]
			if ev.Ch == plant.ChAmbient {
				p.SetAmbient(now, ev.V)
			} else {
				s.Set(ev.Ch, ev.V)
			}
			writeIn(w, now, ev.Ch, ev.V)
			next++
		}
		if now == endUs && next == len(sc.Events) {
			break
		}
		until := endUs
		if next < len(sc.Events) {
			until = sc.Events[next].TMs * 1000
		}
		if opt.GrantUs > 0 && now+opt.GrantUs < until {
			until = now + opt.GrantUs
		}
		if p != nil {
			until = min(until, (now/plant.TickUs+1)*plant.TickUs)
		}
		outs, err := s.RunUntil(until)
		for _, o := range outs {
			writeOut(w, o)
			if p != nil {
				if o.S == "" {
					p.Observe(o.T, o.Ch, float64(o.V))
				}
			}
		}
		var ended *bus.EndedError
		if errors.As(err, &ended) {
			end, _ := s.Stop() // the end frame came; Stop only waits for the process
			writeEnd(w, end)
			return end, nil
		}
		if err != nil {
			end, _ := s.Stop()
			return end, err
		}
		now = until
		if p != nil && now%plant.TickUs == 0 {
			// the plant steps at the boundary before the events of its time
			in, dbg := p.Step(now)
			for _, v := range dbg {
				writeOutV(w, now, v.Ch, v.V)
			}
			for _, v := range in {
				s.Set(v.Ch, v.V)
				writeIn(w, now, v.Ch, v.V)
			}
		}
	}
	end, err := s.Stop()
	writeEnd(w, end)
	return end, err
}

// FormatV writes a value the way the wire does: the shortest float32 text.
func FormatV(v float64) string { return strconv.FormatFloat(float64(float32(v)), 'g', -1, 32) }

func writeIn(w *bufio.Writer, t int64, ch string, v float64) {
	fmt.Fprintf(w, `{"t":%d,"k":"in","ch":%s,"v":%s}`+"\n", t, quote(ch), FormatV(v))
}

func writeOut(w *bufio.Writer, o bus.Out) {
	if o.S != "" {
		fmt.Fprintf(w, `{"t":%d,"k":"out","ch":%s,"s":%s}`+"\n", o.T, quote(o.Ch), quote(o.S))
		return
	}
	fmt.Fprintf(w, `{"t":%d,"k":"out","ch":%s,"v":%s}`+"\n", o.T, quote(o.Ch), FormatV(float64(o.V)))
}

func writeOutV(w *bufio.Writer, t int64, ch string, v float64) {
	fmt.Fprintf(w, `{"t":%d,"k":"out","ch":%s,"v":%s}`+"\n", t, quote(ch), FormatV(v))
}

func writeEnd(w *bufio.Writer, e bus.End) {
	fmt.Fprintf(w, `{"t":%d,"k":"end","reason":%s,"status":%d}`+"\n", e.T, quote(e.Reason), e.Status)
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// Line is one decoded trace line, for tests and tools.
type Line struct {
	T      int64   `json:"t"`
	K      string  `json:"k"`
	Ch     string  `json:"ch,omitempty"`
	V      float64 `json:"v,omitempty"`
	S      string  `json:"s,omitempty"` // a string channel's value (dbg.state)
	Reason string  `json:"reason,omitempty"`
	Status int     `json:"status,omitempty"`
}

// ReadTrace decodes a trace.
func ReadTrace(b []byte) ([]Line, error) {
	var lines []Line
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		var l Line
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			return nil, fmt.Errorf("trace line %d: %w", len(lines)+1, err)
		}
		lines = append(lines, l)
	}
	return lines, sc.Err()
}
