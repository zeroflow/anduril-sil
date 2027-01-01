// SPDX-License-Identifier: GPL-3.0-or-later

//go:build cgo

package plant

import (
	"maps"
	"slices"
	"strconv"
)

// A resolved model goes to the plant's C++ code, here and in the browser, as two flat
// lists of numbers: the light with its LED, and the cell, which can be swapped. plant.cpp reads them
// in the same order. Registers are numbered as in Light.Outputs.

// wordsVersion is the first number of each list. It changes with the order or the meaning of the others.
const wordsVersion = 1

type words []float64

func (w *words) add(vs ...float64) { *w = append(*w, vs...) }

func (w *words) ints(vs ...int) {
	for _, v := range vs {
		*w = append(*w, float64(v))
	}
}

func (w *words) flag(b bool) {
	if b {
		w.add(1)
	} else {
		w.add(0)
	}
}

func (w *words) list(vs []float64) { w.ints(len(vs)); w.add(vs...) }

// driverWords is the part of the light's list that turns registers into commanded current.
func driverWords(l *Light, regs []string) words {
	w := words{wordsVersion}
	reg := func(ch string) { w.ints(slices.Index(regs, ch)) } // -1: none
	pin := func(p Pin) { reg(p.Ch); w.ints(int(p.Bit), p.Level) }
	w.flag(l.Driver == DriverLinearPWM)
	w.ints(len(regs))
	if l.Driver == DriverLinearPWM {
		w.ints(len(l.Channels))
		for _, c := range l.Channels {
			reg(c.DutyCh)
			reg(c.TopCh)
			w.add(c.FullScale, c.MaxA, float64(c.LEDs))
			w.flag(c.Switched)
			w.add(c.RiseShare, c.ROhm, c.RBodyShare, c.RTubeOhm)
			pin(c.Enable)
		}
		return w
	}
	d := &l.DAC
	reg(d.DataCh)
	reg(d.VrefCh)
	w.add(float64(d.Shift), float64(d.Bits), float64(d.VrefMask), d.Scale)
	var refs words
	for _, k := range slices.Sorted(maps.Keys(d.VrefV)) {
		// only a key in plain decimal is ever met
		if n, err := strconv.ParseUint(k, 10, 53); err == nil && strconv.FormatUint(n, 10) == k {
			refs.add(float64(n), d.VrefV[k])
		}
	}
	w.ints(len(refs) / 2)
	w.add(refs...)
	w.ints(len(l.Enable))
	for _, k := range slices.Sorted(maps.Keys(l.Enable)) {
		pin(l.Enable[k])
	}
	w.ints(len(l.Ranges))
	for _, r := range l.Ranges {
		w.flag(r.When != nil)
		if r.When != nil {
			pin(*r.When)
		}
		w.add(r.RsenseOhm)
	}
	return w
}

// lightWords is the light's list: driverWords, boost, heat and the LED.
func lightWords(l *Light, m *LED, regs []string) words {
	w := driverWords(l, regs)
	b, t := &l.Boost, &l.Thermal
	w.add(b.Efficiency, b.IInMaxA, b.VinMinV, b.VinHiccupV)
	w.ints(l.LED.Series, l.LED.strings())
	w.add(orElse(l.OutputFactor, 1))
	w.add(t.CHeadJPerK, t.CDriverJPerK, t.KHeadDriverWPerK, t.KDriverAmbientWPerK, t.SensorDelayS)
	w.flag(t.hasBody())
	w.add(orElse(t.CBodyJPerK, 0), orElse(t.KHeadBodyWPerK, 0))
	w.list(m.IA)
	w.list(m.VfV)
	w.list(m.FluxLm)
	w.add(m.LmPerW, orElse(m.FluxDropPerK, 0))
	return w
}

// cellWords is the cell's list. A single resistance is a table of one.
func cellWords(b *Battery) words {
	w := words{wordsVersion}
	w.list(b.SOC)
	w.list(b.OCVV)
	if b.RiOhm != nil {
		w.list([]float64{*b.RiOhm})
	} else {
		w.list(b.RiOhmSOC)
	}
	w.add(b.CapacityAh, b.RcROhm, b.RcTauS)
	return w
}

func orElse(p *float64, v float64) float64 {
	if p == nil {
		return v
	}
	return *p
}

// Numbers is the light with its LED as the C++ code takes it, for the browser core.
func (l *Light) Numbers(m *LED) []float64 { return lightWords(l, m, l.Outputs()) }

// Numbers is the cell as the C++ code takes it, for the browser core.
func (b *Battery) Numbers() []float64 { return cellWords(b) }

// ValueChannels are the channels of the plant's values as plant.h numbers them; the first ones are
// inputs of the firmware.
func ValueChannels() (chs []string, inputs int) { return valueChannels[:], nInputs }
