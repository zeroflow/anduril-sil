// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"maps"
	"math"
	"slices"
)

// TickUs is the plant tick in µs of sim time (design D1): the plant steps
// at sim times that are multiples of it.
const TickUs = 10_000

// maxSegUs bounds one integration step, so that a caller that steps over a
// long span still integrates stably.
const maxSegUs = TickUs

// Channels of the plant: the inputs it drives and its debug outputs.
const (
	ChVBat    = "vbat"
	ChTemp    = "temp"
	ChAmbient = "ambient"
	// ChSensorOffset is the error of the MCU's temperature sensor, an input of a running instance.
	ChSensorOffset = "sensor_offset"

	ChILedCmd = "plant.i_led_cmd"
	ChILed    = "plant.i_led"
	ChLumens  = "plant.lumens"
	ChPVBat   = "plant.vbat"
	ChIBat    = "plant.i_bat"
	ChSOC     = "plant.soc"
	ChTHead   = "plant.t_head"
	ChTDriver = "plant.t_driver"
)

// DebugChannels are the plant's debug outputs in the order they are sent.
var DebugChannels = []string{ChILedCmd, ChILed, ChLumens, ChPVBat, ChIBat, ChSOC, ChTHead, ChTDriver}

// steps per unit of each channel (design D8): 1 mV, 0.1 C, 0.01 mA, ...
var steps = map[string]float64{
	ChVBat: 1000, ChTemp: 10,
	ChILedCmd: 100, ChILed: 100, ChLumens: 10, ChPVBat: 1000, ChIBat: 1, ChSOC: 10000, ChTHead: 10, ChTDriver: 10,
}

// Round rounds v of channel ch to the channel's resolution, half away from
// zero.
func Round(ch string, v float64) float64 {
	k := steps[ch]
	return math.Round(v*k) / k
}

// Value is one channel value.
type Value struct {
	Ch string
	V  float64
}

type change struct {
	t  int64
	ch string
	v  float64
}

// Plant is one running plant. It is not safe for concurrent use: its owner
// (the supervisor's driver or the scenario driver) calls it from one
// goroutine.
type Plant struct {
	cfg     *Config
	regs    map[string]float64 // the output channels the light model reads
	pending []change           // output changes since t
	t       int64              // sim time (µs) the state has reached
	st      state
	sent    map[string]float64 // last rounded value sent per channel
	last    map[string]float64 // last rounded debug values (status)
}

// New returns the plant at sim time 0, with the firmware's outputs at
// their reset values (0).
func New(cfg *Config) *Plant {
	p := &Plant{cfg: cfg, regs: map[string]float64{}, sent: map[string]float64{}, last: map[string]float64{}}
	for _, ch := range cfg.Light.Outputs() {
		p.regs[ch] = 0
	}
	p.st = state{soc: cfg.SOC, tHead: cfg.Ambient, tDriver: cfg.Ambient, tBody: cfg.Ambient, tSensor: cfg.Ambient, ambient: cfg.Ambient}
	return p
}

// Summary is what up, run.json and status report about a plant.
type Summary struct {
	Light   string  `json:"light"`
	Battery string  `json:"battery"`
	SOC     float64 `json:"soc"`
	Ambient float64 `json:"ambient"`
}

// Summary describes the configuration.
func (c *Config) Summary() Summary {
	return Summary{Light: c.Light.ID, Battery: c.Battery.ID, SOC: c.SOC, Ambient: c.Ambient}
}

// Config is the plant's configuration.
func (p *Plant) Config() *Config { return p.cfg }

// Now is the configuration that starts a plant like this one, cold: with the cell as it is and the
// room temperature and sensor error as they were set.
func (p *Plant) Now() Config {
	cfg := *p.cfg
	cfg.SOC, cfg.Ambient = p.st.soc, p.st.ambient
	return cfg
}

// Ambient is the current ambient temperature.
func (p *Plant) Ambient() float64 { return p.st.ambient }

// Boot returns the inputs the firmware boots with (the cell's voltage with
// the light off and the driver temperature) and every debug value, and
// records them as sent.
func (p *Plant) Boot() (inputs, debug []Value) {
	return p.values(true)
}

// Observe records an output change of the firmware at sim time t (at or
// after the last step); channels the light model does not read are
// ignored.
func (p *Plant) Observe(t int64, ch string, v float64) {
	if _, ok := p.regs[ch]; ok {
		p.pending = append(p.pending, change{max(t, p.t), ch, v})
	}
}

// ResetOutputs records that the firmware restarted at t: its outputs are
// back at their reset values.
func (p *Plant) ResetOutputs(t int64) {
	for _, ch := range slices.Sorted(maps.Keys(p.regs)) {
		p.Observe(t, ch, 0)
	}
}

// SetSensorOffset changes the error of the temperature sensor; the next Step reports it.
func (p *Plant) SetSensorOffset(c float64) {
	cfg := *p.cfg
	cfg.SensorOffset = c
	p.cfg = &cfg
}

// SetAmbient changes the ambient temperature at sim time t (at or after the
// last step).
func (p *Plant) SetAmbient(t int64, c float64) {
	p.advance(t)
	p.st.ambient = c
}

// SetCell puts in another cell with state of charge soc at sim time t (at or after the last
// step). The light keeps its heat. The configuration given to New is not changed.
func (p *Plant) SetCell(t int64, b Battery, soc float64) {
	p.advance(t)
	cfg := *p.cfg
	cfg.Battery, cfg.SOC = b, soc
	p.cfg = &cfg
	p.st.soc, p.st.vrc = soc, 0
}

// Step advances the plant to sim time t (design D2): it integrates over the
// segments between the recorded output changes, then returns the inputs
// and debug values at t whose rounded value changed since they were last
// sent.
func (p *Plant) Step(t int64) (inputs, debug []Value) {
	p.advance(t)
	return p.values(false)
}

// advance applies the recorded output changes up to t, integrating the
// segment before each, and integrates up to t.
func (p *Plant) advance(t int64) {
	n := 0
	for ; n < len(p.pending) && p.pending[n].t <= t; n++ {
		c := p.pending[n]
		p.integrate(c.t)
		p.regs[c.ch] = c.v
	}
	p.pending = p.pending[n:]
	p.integrate(t)
}

// integrate advances the state to t with the current registers.
func (p *Plant) integrate(t int64) {
	if t <= p.t {
		return
	}
	for p.t < t {
		seg := min(t-p.t, maxSegUs)
		op := operate(p.cfg, &p.st, p.regs)
		p.st.advance(p.cfg, op, float64(seg)/1e6)
		p.t += seg
	}
}

// values computes the operating point at the current time and returns the
// rounded inputs and debug values that changed (all with force).
func (p *Plant) values(force bool) (inputs, debug []Value) {
	op := operate(p.cfg, &p.st, p.regs)
	lumens := op.lumens
	if f := p.cfg.Light.OutputFactor; f != nil {
		lumens *= *f // after the heat has used op.lumens
	}
	pick := func(ch string, v float64) (Value, bool) {
		r := Round(ch, v)
		if old, ok := p.sent[ch]; ok && old == r && !force {
			return Value{}, false
		}
		p.sent[ch] = r
		return Value{ch, r}, true
	}
	if v, ok := pick(ChVBat, op.vbat); ok {
		inputs = append(inputs, v)
	}
	if v, ok := pick(ChTemp, p.st.sensed(&p.cfg.Light.Thermal)+p.cfg.SensorOffset); ok {
		inputs = append(inputs, v)
	}
	dbg := map[string]float64{
		ChILedCmd: op.iCmd * 1000, ChILed: op.iLed * 1000, ChLumens: lumens, ChPVBat: op.vbat,
		ChIBat: op.iBat * 1000, ChSOC: p.st.soc, ChTHead: p.st.tHead, ChTDriver: p.st.tDriver,
	}
	for _, ch := range DebugChannels {
		if v, ok := pick(ch, dbg[ch]); ok {
			debug = append(debug, v)
			p.last[ch] = v.V
		}
	}
	return inputs, debug
}

// Debug returns the last debug value sent on each channel.
func (p *Plant) Debug() map[string]float64 {
	out := make(map[string]float64, len(p.last))
	for k, v := range p.last {
		out[k] = v
	}
	return out
}
