// SPDX-License-Identifier: GPL-3.0-or-later

//go:build cgo

package plant

// #include "plant.h"
import "C"

import (
	"math"
	"runtime"
	"slices"
)

// Single steps of the physics, for this package's tests, which cannot use cgo themselves. Each call hands
// the model over anew, so a test may change it in between.

// operating is the electrical and optical state for one commanded current at one state of the cell.
type operating struct {
	iCmd, iLed float64 // A
	iBat, vbat float64 // A, V
	pIn, pLed  float64 // W: from the battery, into the LEDs
	pBody      float64 // W: the part of pIn-pLed that heats the body, not the driver
	lumens     float64
	limited    bool // the cell cannot give what was commanded
	uvlo       bool // the boost hiccups at its UVLO threshold (or is off)
}

func (o *operating) from(p *C.plant_point) operating {
	*o = operating{
		iCmd: float64(p.i_cmd), iLed: float64(p.i_led), iBat: float64(p.i_bat), vbat: float64(p.vbat), pIn: float64(p.p_in),
		pLed: float64(p.p_led), pBody: float64(p.p_body), lumens: float64(p.lumens), limited: p.limited != 0, uvlo: p.uvlo != 0,
	}
	return *o
}

func (o operating) c() C.plant_point {
	flag := map[bool]C.int{true: 1}
	return C.plant_point{
		i_cmd: C.double(o.iCmd), i_led: C.double(o.iLed), i_bat: C.double(o.iBat), vbat: C.double(o.vbat), p_in: C.double(o.pIn),
		p_led: C.double(o.pLed), p_body: C.double(o.pBody), lumens: C.double(o.lumens), limited: flag[o.limited], uvlo: flag[o.uvlo],
	}
}

// point is the operating point of the plant as it is.
func (c *core) point() (o operating) {
	var p C.plant_point
	C.plant_operate(c.p, &p)
	runtime.KeepAlive(c)
	return o.from(&p)
}

// coreAt is a plant in state s with the registers regs.
func coreAt(cfg *Config, s state, regs map[string]float64) *core {
	names := cfg.Light.Outputs()
	c := newCore(cfg, names)
	v := C.plant_view{soc: C.double(s.soc), vrc: C.double(s.vrc), t_head: C.double(s.tHead), t_driver: C.double(s.tDriver),
		t_body: C.double(s.tBody), t_sensor: C.double(s.tSensor), ambient: C.double(s.ambient)}
	C.plant_set(c.p, &v, doubles(registers(names, regs)))
	runtime.KeepAlive(c)
	return c
}

// operate finds the operating point for the register values regs in state s.
func operate(cfg *Config, s *state, regs map[string]float64) operating {
	return coreAt(cfg, *s, regs).point()
}

// operateCold is the operating point with the head at 25 C.
func operateCold(cfg *Config, soc, vrc float64, regs map[string]float64) operating {
	return operate(cfg, &state{soc: soc, vrc: vrc, tHead: 25}, regs)
}

// solve is the operating point of a dac-ranges driver for a commanded current.
func solve(cfg *Config, soc, vrc, iCmd float64) (o operating) {
	c := coreAt(cfg, state{soc: soc, vrc: vrc, tHead: 25}, nil)
	var p C.plant_point
	C.plant_boost(c.p, C.double(iCmd), &p)
	runtime.KeepAlive(c)
	return o.from(&p)
}

// advance integrates one segment of dt seconds with the operating point op held constant.
func (s *state) advance(cfg *Config, op operating, dt float64) {
	c := coreAt(cfg, *s, nil)
	p := op.c()
	C.plant_advance(c.p, &p, C.double(dt), &c.view)
	runtime.KeepAlive(c)
	*s = c.state()
}

// sensed is the temperature at the MCU's sensor, without the sensor's own error.
func (s *state) sensed(th *Thermal) float64 {
	cfg := ledOnly(&LED{IA: []float64{0}, VfV: []float64{0}, FluxLm: []float64{0}, LmPerW: 1}, LEDRef{Series: 1})
	cfg.Light.Thermal = *th
	c := coreAt(cfg, *s, nil)
	defer runtime.KeepAlive(c)
	return float64(C.plant_sensed(c.p))
}

// commanded is the mean current in A that one channel of a linear-pwm driver regulates to.
func (ch *PWMChannel) commanded(regs map[string]float64) float64 {
	return Commanded(&Light{Driver: DriverLinearPWM, Channels: []PWMChannel{*ch}}, regs)
}

// onCurrent is the current of a switched channel of cfg while it is on.
func (ch *PWMChannel) onCurrent(cfg *Config, soc, vrc float64) float64 {
	k := slices.IndexFunc(cfg.Light.Channels, func(c PWMChannel) bool { return c == *ch })
	c := coreAt(cfg, state{soc: soc, vrc: vrc}, nil)
	defer runtime.KeepAlive(c)
	return float64(C.plant_on_current(c.p, C.int(k)))
}

// ledOnly is a light of which only the LEDs count.
func ledOnly(m *LED, r LEDRef) *Config {
	zero := 0.0
	return &Config{
		Light:   Light{Driver: DriverLinearPWM, LED: r},
		LED:     *m,
		Battery: Battery{SOC: []float64{0}, OCVV: []float64{0}, RiOhm: &zero, CapacityAh: 1, RcTauS: 1},
	}
}

func (m *LED) one(f func(*C.plant) C.double) float64 {
	c := newCore(ledOnly(m, LEDRef{Series: 1}), nil)
	defer runtime.KeepAlive(c)
	return float64(f(c.p))
}

// vf and flux are the forward voltage and the luminous flux of one LED at current i (A).
func (m *LED) vf(i float64) float64 {
	return m.one(func(p *C.plant) C.double { return C.plant_led_vf(p, C.double(i)) })
}

func (m *LED) flux(i float64) float64 {
	return m.one(func(p *C.plant) C.double { return C.plant_led_flux(p, C.double(i)) })
}

// fluxFactor is the flux at head temperature tHead over that at 25 C.
func (m *LED) fluxFactor(tHead float64) float64 {
	return m.one(func(p *C.plant) C.double { return C.plant_led_flux_factor(p, C.double(tHead)) })
}

// ledPower is the electrical power of the LEDs r at driver current i.
func ledPower(m *LED, r LEDRef, i float64) float64 {
	c := newCore(ledOnly(m, r), nil)
	defer runtime.KeepAlive(c)
	return float64(C.plant_led_power(c.p, C.double(i)))
}

// currentFor is the driver current at which the LEDs r draw the power p, at most hi.
func currentFor(m *LED, r LEDRef, p, hi float64) float64 {
	c := newCore(ledOnly(m, r), nil)
	defer runtime.KeepAlive(c)
	return float64(C.plant_led_current_for(c.p, C.double(p), C.double(hi)))
}

// numbers is everything the plant knows, in the order of the check files (testdata/checks).
func (p *Plant) numbers() []uint64 {
	s, o := p.st, p.core.point()
	flag := map[bool]float64{true: 1}
	v := []float64{s.soc, s.vrc, s.tHead, s.tDriver, s.tBody, s.tSensor, s.ambient,
		o.iCmd, o.iLed, o.iBat, o.vbat, o.pIn, o.pLed, o.pBody, o.lumens, flag[o.limited], flag[o.uvlo]}
	for i := range nValues {
		x, _ := p.core.value(i)
		v = append(v, x)
	}
	bits := make([]uint64, len(v))
	for i, x := range v {
		bits[i] = math.Float64bits(x)
	}
	return bits
}
