// SPDX-License-Identifier: GPL-3.0-or-later

//go:build cgo

package plant

// The plainest x86-64 is named because some compilers start from a newer one: the g++ that Ubuntu ships
// for amd64v3 fuses multiply-adds by default, which exp.hpp refuses.

// #cgo CXXFLAGS: -std=c++20 -O2
// #cgo amd64 CXXFLAGS: -march=x86-64
// #cgo LDFLAGS: -static-libstdc++ -static-libgcc
// #include "plant.h"
import "C"

import (
	"fmt"
	"runtime"
)

// This file is the way to the plant's C++ code (physics.hpp, behind plant.h). Nothing else calls it.

const tickUs = C.PLANT_TICK_US

// The plant's values by their number in C++.
const (
	nValues = C.PLANT_VALUES
	nInputs = C.PLANT_INPUTS
)

// valueChannels are the channels of the plant's values.
var valueChannels = [nValues]string{
	C.PLANT_VBAT: ChVBat, C.PLANT_TEMP: ChTemp, C.PLANT_I_LED_CMD: ChILedCmd, C.PLANT_I_LED: ChILed, C.PLANT_LUMENS: ChLumens,
	C.PLANT_CELL_V: ChPVBat, C.PLANT_I_BAT: ChIBat, C.PLANT_SOC: ChSOC, C.PLANT_T_HEAD: ChTHead, C.PLANT_T_DRIVER: ChTDriver,
}

func (w words) ptr() (*C.double, C.int) { return doubles(w), C.int(len(w)) }

func doubles(v []float64) *C.double {
	if len(v) == 0 {
		return nil
	}
	return (*C.double)(&v[0])
}

// state is what carries over between steps: charge, the voltage of the cell's RC pair and the
// temperatures (tBody only counts with a body in the model).
type state struct {
	soc, vrc       float64
	tHead, tDriver float64
	tBody          float64
	tSensor        float64 // follows tDriver; only with SensorDelayS
	ambient        float64
}

// core is one plant in C++. It is freed when it is no longer reachable.
type core struct {
	p    *C.plant
	view C.plant_view // as of the last call
}

func newCore(cfg *Config, regs []string) *core {
	c := newCoreOf(lightWords(&cfg.Light, &cfg.LED, regs), cellWords(&cfg.Battery), cfg.SOC, cfg.Ambient, cfg.SensorOffset)
	if c == nil {
		// the loader has checked the model, so words.go and plant.cpp disagree
		panic(fmt.Sprintf("plant: the C++ code refuses the model of %s with %s", cfg.Light.Target, cfg.Battery.ID))
	}
	return c
}

// newCoreOf is nil when a list is malformed.
func newCoreOf(light, cell words, soc, ambient, sensorOffset float64) *core {
	l, ln := light.ptr()
	b, bn := cell.ptr()
	c := &core{p: C.plant_new(l, ln, b, bn, C.double(soc), C.double(ambient), C.double(sensorOffset))}
	if c.p == nil {
		return nil
	}
	runtime.AddCleanup(c, func(p *C.plant) { C.plant_free(p) }, c.p)
	return c
}

func (c *core) time() int64 { return int64(c.view.t) }

func (c *core) state() state {
	v := &c.view
	return state{
		soc: float64(v.soc), vrc: float64(v.vrc), tHead: float64(v.t_head), tDriver: float64(v.t_driver),
		tBody: float64(v.t_body), tSensor: float64(v.t_sensor), ambient: float64(v.ambient),
	}
}

// value is value i as it was last sent, and whether the last boot or step changed it.
func (c *core) value(i int) (v float64, changed bool) {
	return float64(c.view.value[i]), c.view.changed>>i&1 != 0
}

func (c *core) boot() {
	C.plant_boot(c.p, &c.view)
	runtime.KeepAlive(c)
}

func (c *core) step(t int64) {
	C.plant_step(c.p, C.int64_t(t), &c.view)
	runtime.KeepAlive(c)
}

func (c *core) observe(t int64, reg int, v float64) {
	C.plant_observe(c.p, C.int64_t(t), C.int(reg), C.double(v))
	runtime.KeepAlive(c)
}

func (c *core) restart(t int64) {
	C.plant_restart(c.p, C.int64_t(t))
	runtime.KeepAlive(c)
}

func (c *core) ambient(t int64, v float64) {
	C.plant_ambient(c.p, C.int64_t(t), C.double(v), &c.view)
	runtime.KeepAlive(c)
}

func (c *core) sensorOffset(v float64) {
	C.plant_sensor_offset(c.p, C.double(v))
	runtime.KeepAlive(c)
}

func (c *core) cell(t int64, b *Battery, soc float64) {
	if !c.cellOf(t, cellWords(b), soc) {
		panic("plant: the C++ code refuses the cell " + b.ID)
	}
}

func (c *core) cellOf(t int64, cell words, soc float64) bool {
	w, n := cell.ptr()
	defer runtime.KeepAlive(c)
	return C.plant_cell(c.p, C.int64_t(t), w, n, C.double(soc), &c.view) != 0
}

// commanded is the current of each channel for the register values regs, and their sum.
func commanded(l *Light, regs map[string]float64) (each [maxChannels]float64, sum float64) {
	names := l.Outputs()
	w, n := driverWords(l, names).ptr()
	if sum = float64(C.plant_commanded(w, n, doubles(registers(names, regs)), doubles(each[:]))); sum < 0 {
		panic("plant: the C++ code refuses the driver of " + l.Target)
	}
	return each, sum
}

func registers(names []string, regs map[string]float64) []float64 {
	v := make([]float64, len(names))
	for i, ch := range names {
		v[i] = regs[ch]
	}
	return v
}

func (b *Battery) at(soc float64) (ocv, ri float64) {
	w, n := cellWords(b).ptr()
	var v, r C.double
	if C.plant_cell_at(w, n, C.double(soc), &v, &r) == 0 {
		panic("plant: the C++ code refuses the cell " + b.ID)
	}
	return float64(v), float64(r)
}

func roundValue(i int, v float64) float64 { return float64(C.plant_round(C.int(i), C.double(v))) }
