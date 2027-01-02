// SPDX-License-Identifier: GPL-3.0-or-later

//go:build cgo

package plant

import "slices"

// TickUs is the plant tick in µs of sim time (design D1): the plant steps
// at sim times that are multiples of it.
const TickUs = tickUs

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
var DebugChannels = valueChannels[nInputs:]

// Round rounds v of channel ch to the channel's resolution, half away from
// zero.
func Round(ch string, v float64) float64 { return roundValue(slices.Index(valueChannels[:], ch), v) }

// Value is one channel value.
type Value struct {
	Ch string
	V  float64
}

// Plant is one running plant. It is not safe for concurrent use: its owner
// (the supervisor's driver or the scenario driver) calls it from one
// goroutine. Different plants do not know of each other.
type Plant struct {
	cfg  *Config
	regs []string // the output channels the light model reads, as the C++ code numbers them
	core *core
	t    int64 // sim time (µs) the state has reached
	st   state
	sent bool // Boot or Step has sent the values
}

// New returns the plant at sim time 0, with the firmware's outputs at
// their reset values (0).
func New(cfg *Config) *Plant {
	regs := cfg.Light.Outputs()
	return &Plant{
		cfg: cfg, regs: regs, core: newCore(cfg, regs),
		st: state{soc: cfg.SOC, tHead: cfg.Ambient, tDriver: cfg.Ambient, tBody: cfg.Ambient, tSensor: cfg.Ambient, ambient: cfg.Ambient},
	}
}

// read takes over where the plant is after a call.
func (p *Plant) read() { p.t, p.st = p.core.time(), p.core.state() }

// Summary is what up, run.json and status report about a plant.
type Summary struct {
	Light     string  `json:"light"`
	LightName string  `json:"light_name"`
	LED       string  `json:"led"`
	LEDName   string  `json:"led_name"`
	Tier      string  `json:"tier"` // of the light with this LED
	Battery   string  `json:"battery"`
	SOC       float64 `json:"soc"`
	Ambient   float64 `json:"ambient"`
}

// Summary describes the configuration.
func (c *Config) Summary() Summary {
	// The own LED keeps its id in Light.LED.Model, whatever was chosen.
	tier, _ := c.Light.TierWith(c.LED.ID)
	return Summary{Tier: tier, Light: c.Light.ID, LightName: c.Light.FullName(), LED: c.LED.ID, LEDName: c.LED.Name(), Battery: c.Battery.ID, SOC: c.SOC, Ambient: c.Ambient}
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
	p.core.boot()
	return p.values()
}

// Observe records an output change of the firmware at sim time t (at or
// after the last step); channels the light model does not read are
// ignored.
func (p *Plant) Observe(t int64, ch string, v float64) {
	if i := slices.Index(p.regs, ch); i >= 0 {
		p.core.observe(t, i, v)
	}
}

// ResetOutputs records that the firmware restarted at t: its outputs are
// back at their reset values.
func (p *Plant) ResetOutputs(t int64) { p.core.restart(t) }

// SetSensorOffset changes the error of the temperature sensor; the next Step reports it.
func (p *Plant) SetSensorOffset(c float64) {
	cfg := *p.cfg
	cfg.SensorOffset = c
	p.cfg = &cfg
	p.core.sensorOffset(c)
}

// SetAmbient changes the ambient temperature at sim time t (at or after the
// last step).
func (p *Plant) SetAmbient(t int64, c float64) {
	p.core.ambient(t, c)
	p.read()
}

// SetCell puts in another cell with state of charge soc at sim time t (at or after the last
// step). The light keeps its heat. The configuration given to New is not changed.
func (p *Plant) SetCell(t int64, b Battery, soc float64) {
	cfg := *p.cfg
	cfg.Battery, cfg.SOC = b, soc
	p.cfg = &cfg
	p.core.cell(t, &b, soc)
	p.read()
}

// Step advances the plant to sim time t (design D2): it integrates over the
// segments between the recorded output changes, then returns the inputs
// and debug values at t whose rounded value changed since they were last
// sent.
func (p *Plant) Step(t int64) (inputs, debug []Value) {
	p.core.step(t)
	return p.values()
}

// values are the rounded inputs and debug values that the last boot or step changed.
func (p *Plant) values() (inputs, debug []Value) {
	p.read()
	p.sent = true
	for i, ch := range valueChannels {
		v, changed := p.core.value(i)
		switch {
		case !changed:
		case i < nInputs:
			inputs = append(inputs, Value{ch, v})
		default:
			debug = append(debug, Value{ch, v})
		}
	}
	return inputs, debug
}

// Debug returns the last debug value sent on each channel.
func (p *Plant) Debug() map[string]float64 {
	out := map[string]float64{}
	for i := nInputs; p.sent && i < nValues; i++ {
		out[valueChannels[i]], _ = p.core.value(i)
	}
	return out
}

// Commanded is the LED current in A that the driver regulates to for the
// register values regs: 0 unless the driver is enabled, and with a linear-pwm
// driver the sum over the channels. It is a pure function of the snapshot, so
// the invariants use it without a plant.
func Commanded(l *Light, regs map[string]float64) float64 {
	_, sum := commanded(l, regs)
	return sum
}
