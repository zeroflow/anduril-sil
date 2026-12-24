// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"strconv"
)

// Commanded is the LED current in A that the driver regulates to for the
// register values regs (design D5): the DAC voltage from data and
// reference, times the model's scale, over the sense resistor of the first
// range whose pin condition holds; 0 unless every enable pin holds. It is a
// pure function of the snapshot, so the invariants use it without a plant.
func Commanded(l *Light, regs map[string]float64) float64 {
	for _, p := range l.Enable {
		if !p.holds(regs[p.Ch]) {
			return 0
		}
	}
	d := &l.DAC
	code := (uint64(regs[d.DataCh]) >> d.Shift) & (1<<d.Bits - 1)
	vref, ok := d.VrefV[strconv.FormatUint(uint64(regs[d.VrefCh])&uint64(d.VrefMask), 10)]
	if !ok || code == 0 {
		return 0
	}
	vdac := float64(code) / float64(uint64(1)<<d.Bits) * vref
	for _, r := range l.Ranges {
		if r.When == nil || r.When.holds(regs[r.When.Ch]) {
			return vdac * d.Scale / r.RsenseOhm
		}
	}
	return 0
}

// vf is the forward voltage of one LED at current i (A).
func (m *LED) vf(i float64) float64 { return interp(m.IA, m.VfV, i, true) }

// flux is the luminous flux of one LED at current i (A).
func (m *LED) flux(i float64) float64 { return math.Max(0, interp(m.IA, m.FluxLm, i, true)) }

// ledPower is the electrical power of all LEDs at driver current i, which
// splits equally between the strings.
func ledPower(m *LED, r LEDRef, i float64) float64 {
	return m.vf(i/float64(r.strings())) * float64(r.Series) * i
}

// currentFor inverts ledPower on [0, hi] by bisection (the power is
// strictly increasing in the current).
func currentFor(m *LED, r LEDRef, p, hi float64) float64 {
	lo := 0.0
	for range 60 {
		mid := (lo + hi) / 2
		if ledPower(m, r, mid) < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// operating is the electrical and optical state for one commanded current
// at one battery state.
type operating struct {
	iCmd, iLed float64 // A
	iBat, vbat float64 // A, V
	pIn, pLed  float64 // W: from the battery, into the LEDs
	lumens     float64
	limited    bool // the boost input was limited
	uvlo       bool // the boost hiccups at its UVLO threshold (or is off)
}

// solve finds the operating point (design D6): the LEDs draw their power
// through the boost at its efficiency from a cell with internal resistance,
// as a constant-power load. When that needs more than the input current
// limit, the boost draws the limit. When the cell voltage would fall below
// the UVLO threshold, the boost hiccups: on average it holds the cell at the
// hiccup voltage (below the threshold) and draws what the cell gives there,
// at most the input limit. In both cases the LEDs get the power that is
// left.
func solve(c *Config, soc, vrc, iCmd float64) operating {
	b, l := &c.Battery, &c.Light
	e := b.OCV(soc) - vrc
	ri := b.Ri(soc)
	op := operating{iCmd: iCmd, vbat: e}
	if iCmd <= 0 {
		return op
	}
	vmin, imax := l.Boost.VinMinV, l.Boost.IInMaxA
	if e <= vmin || e <= 0 {
		op.uvlo = true
		return op
	}
	pLed := ledPower(&c.LED, l.LED, iCmd)
	pIn := pLed / l.Boost.Efficiency
	iBat := math.Inf(1)
	if ri == 0 {
		iBat = pIn / e
	} else if disc := e*e - 4*ri*pIn; disc >= 0 {
		iBat = 2 * pIn / (e + math.Sqrt(disc)) // the smaller root, without cancellation
	}
	if iBat > imax {
		op.limited, iBat = true, imax
	}
	vbat := e - iBat*ri
	if vbat < vmin {
		op.limited, op.uvlo = true, true
		iBat = math.Min(imax, (e-l.Boost.VinHiccupV)/ri)
		vbat = e - iBat*ri
	}
	op.iBat, op.vbat = iBat, vbat
	if op.limited {
		pIn = iBat * vbat
		pLed = pIn * l.Boost.Efficiency
		op.iLed = currentFor(&c.LED, l.LED, pLed, iCmd)
	} else {
		op.iLed = iCmd
	}
	op.pIn, op.pLed = pIn, pLed
	n := l.LED.strings()
	op.lumens = c.LED.flux(op.iLed/float64(n)) * float64(l.LED.Series*n)
	return op
}

// state is what carries over between segments: charge, the RC pair and the
// two temperatures.
type state struct {
	soc, vrc       float64
	tHead, tDriver float64
	ambient        float64
}

// advance integrates one segment of dt seconds with the operating point op
// held constant (design D7): coulomb counting clamped at 0, the exact step
// of the RC pair, forward Euler on the thermal nodes.
func (s *state) advance(c *Config, op operating, dt float64) {
	b, th := &c.Battery, &c.Light.Thermal
	s.soc = math.Max(0, s.soc-op.iBat*dt/(b.CapacityAh*3600))
	a := math.Exp(-dt / b.RcTauS)
	s.vrc = s.vrc*a + op.iBat*b.RcROhm*(1-a)
	pHead := math.Max(0, op.pLed-op.lumens/c.LED.LmPerW)
	pDriver := op.pIn - op.pLed
	qHD := th.KHeadDriverWPerK * (s.tHead - s.tDriver)
	qDA := th.KDriverAmbientWPerK * (s.tDriver - s.ambient)
	s.tHead += (pHead - qHD) / th.CHeadJPerK * dt
	s.tDriver += (pDriver + qHD - qDA) / th.CDriverJPerK * dt
}
