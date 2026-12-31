// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"slices"
	"strconv"
)

// Commanded is the LED current in A that the driver regulates to for the
// register values regs (design D5): the DAC voltage from data and
// reference, times the model's scale, over the sense resistor of the first
// range whose pin condition holds; 0 unless every enable pin holds. It is a
// pure function of the snapshot, so the invariants use it without a plant.
//
// With a linear-pwm driver it is the sum over the channels.
func Commanded(l *Light, regs map[string]float64) float64 {
	if l.Driver == DriverLinearPWM {
		sum := 0.0
		for i := range l.Channels {
			sum += l.Channels[i].commanded(regs)
		}
		return sum
	}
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

// commanded is the mean current in A that one linear channel regulates to.
func (c *PWMChannel) commanded(regs map[string]float64) float64 { return c.MaxA * c.duty(regs) }

// duty is the duty of a linear channel, less what the rise of the current costs;
// 0 while the channel is not enabled.
func (c *PWMChannel) duty(regs map[string]float64) float64 {
	if !c.Enable.holds(regs[c.Enable.Ch]) {
		return 0
	}
	top := c.FullScale
	if v := regs[c.TopCh]; c.TopCh != "" && v > 0 {
		top = v
	}
	d := math.Min(1, math.Max(0, regs[c.DutyCh]/top))
	if c.RiseShare > 0 && d < 1 {
		d -= c.RiseShare * (1 - math.Exp(-d/c.RiseShare))
	}
	return d
}

// vf is the forward voltage of one LED at current i (A).
func (m *LED) vf(i float64) float64 { return interp(m.IA, m.VfV, i, true) }

// flux is the luminous flux of one LED at current i (A).
func (m *LED) flux(i float64) float64 { return math.Max(0, interp(m.IA, m.FluxLm, i, true)) }

// fluxFactor is the flux at head temperature tHead over that at 25 C.
func (m *LED) fluxFactor(tHead float64) float64 {
	if m.FluxDropPerK == nil {
		return 1
	}
	return math.Max(0, 1-*m.FluxDropPerK*(tHead-25))
}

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
	pBody      float64 // W: the part of pIn-pLed that heats the body, not the driver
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

// operate finds the operating point for the register values regs in state s.
func operate(c *Config, s *state, regs map[string]float64) operating {
	op := operateCold(c, s.soc, s.vrc, regs)
	op.lumens *= c.LED.fluxFactor(s.tHead)
	return op
}

// operateCold is the operating point with the head at 25 C.
func operateCold(c *Config, soc, vrc float64, regs map[string]float64) operating {
	if c.Light.Driver == DriverLinearPWM {
		cmd := make([]float64, len(c.Light.Channels))
		for i := range cmd {
			cmd[i] = c.Light.Channels[i].commanded(regs)
		}
		for i := range c.Light.Channels {
			if ch := &c.Light.Channels[i]; ch.Switched {
				return solveSwitched(c, soc, vrc, cmd, i, ch.duty(regs))
			}
		}
		return solveLinear(c, soc, vrc, cmd)
	}
	return solve(c, soc, vrc, Commanded(&c.Light, regs))
}

// bodyHeat is what the resistances outside the driver board turn into heat at i.
func (ch *PWMChannel) bodyHeat(i float64) float64 { return ch.RBodyShare * ch.ROhm * i * i }

// onCurrent is the current of a switched channel while it is on: MaxA, or less where
// the resistances of the light and the cell leave the LEDs less voltage.
func (ch *PWMChannel) onCurrent(c *Config, soc, vrc float64) float64 {
	if ch.ROhm == 0 {
		return ch.MaxA
	}
	e, r, n := c.Battery.OCV(soc)-vrc, c.Battery.Ri(soc)+ch.ROhm, float64(ch.LEDs)
	left := func(i float64) float64 { return e - r*i - c.LED.vf(i/n) }
	if left(0) <= 0 {
		return 0
	}
	lo, hi := 0.0, ch.MaxA
	if left(hi) >= 0 {
		return hi
	}
	for range 50 {
		if m := (lo + hi) / 2; left(m) > 0 {
			lo = m
		} else {
			hi = m
		}
	}
	return lo
}

// solveSwitched is the mean of two operating points: channel k on for the share duty
// of the time, and off for the rest. While it is on, cell and wires set the current:
// its MaxA is then the current of all channels together. The PWM is far faster than
// the cell's RC pair and the heat.
func solveSwitched(c *Config, soc, vrc float64, cmd []float64, k int, duty float64) operating {
	alone := make([]float64, len(cmd))
	alone[k] = c.Light.Channels[k].onCurrent(c, soc, vrc)
	others := slices.Clone(cmd)
	others[k] = 0
	switch duty {
	case 0:
		return solveLinear(c, soc, vrc, others)
	case 1:
		op := solveLinear(c, soc, vrc, alone)
		op.pBody = c.Light.Channels[k].bodyHeat(op.iLed)
		return op
	}
	on, off := solveLinear(c, soc, vrc, alone), solveLinear(c, soc, vrc, others)
	on.pBody = c.Light.Channels[k].bodyHeat(on.iLed)
	mean := func(a, b float64) float64 { return duty*a + (1-duty)*b }
	return operating{
		iCmd: mean(on.iCmd, off.iCmd), iLed: mean(on.iLed, off.iLed),
		iBat: mean(on.iBat, off.iBat), vbat: mean(on.vbat, off.vbat),
		pIn: mean(on.pIn, off.pIn), pLed: mean(on.pLed, off.pLed), pBody: mean(on.pBody, off.pBody),
		lumens:  mean(on.lumens, off.lumens),
		limited: on.limited || off.limited, uvlo: on.uvlo || off.uvlo,
	}
}

// solveLinear finds the operating point of a linear driver for the commanded
// current of each channel (design D7 of p5-simavr-attiny1634). The battery
// gives the same current as the LEDs carry, and what is left of its voltage
// becomes heat in the driver. A channel whose LEDs need more voltage than
// the cell has under load, with the drop over RTubeOhm, carries the current at
// which the two are equal.
func solveLinear(c *Config, soc, vrc float64, cmd []float64) operating {
	b, l := &c.Battery, &c.Light
	e, ri := b.OCV(soc)-vrc, b.Ri(soc)
	op := operating{vbat: e}
	for _, i := range cmd {
		op.iCmd += i
	}
	if op.iCmd <= 0 || e <= 0 {
		return op
	}
	// at a cell voltage v
	currents := func(v float64) (is []float64, sum float64) {
		is = make([]float64, len(cmd))
		for k, i := range cmd {
			is[k] = c.LED.currentAt(v, i, l.Channels[k].LEDs, l.Channels[k].RTubeOhm)
			sum += is[k]
		}
		return is, sum
	}
	v := e - ri*op.iCmd
	is, sum := currents(v)
	if sum < op.iCmd {
		// more voltage, more current, less voltage: one crossing in [v, e]
		op.limited = true
		lo, hi := v, e
		for range 50 {
			v = (lo + hi) / 2
			if _, s := currents(v); e-ri*s > v {
				lo = v
			} else {
				hi = v
			}
		}
		is, sum = currents(v)
		v = e - ri*sum
	}
	op.iLed, op.iBat, op.vbat = sum, sum, v
	op.pIn = v * sum
	for k, i := range is {
		n := float64(l.Channels[k].LEDs)
		op.pLed += c.LED.vf(i/n) * i
		op.pBody += l.Channels[k].RTubeOhm * i * i
		op.lumens += c.LED.flux(i/n) * n
	}
	return op
}

// currentAt is the current of n LEDs in parallel, behind the resistance r, at voltage v,
// at most i.
func (m *LED) currentAt(v, i float64, n int, r float64) float64 {
	switch {
	case i <= 0 || v <= m.vf(0):
		return 0
	case m.vf(i/float64(n))+r*i <= v:
		return i
	}
	lo, hi := 0.0, i
	for range 50 {
		mid := (lo + hi) / 2
		if m.vf(mid/float64(n))+r*mid <= v {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

// state is what carries over between segments: charge, the RC pair and the
// temperatures (tBody only counts with a body in the model).
type state struct {
	soc, vrc       float64
	tHead, tDriver float64
	tBody          float64
	tSensor        float64 // follows tDriver; only with SensorDelayS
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
	pDriver := op.pIn - op.pLed - op.pBody
	qHD := th.KHeadDriverWPerK * (s.tHead - s.tDriver)
	qDA := th.KDriverAmbientWPerK * (s.tDriver - s.ambient)
	if th.hasBody() {
		qHB := *th.KHeadBodyWPerK * (s.tHead - s.tBody)
		pHead -= qHB
		s.tBody += (qHB + op.pBody) / *th.CBodyJPerK * dt
	}
	s.tHead += (pHead - qHD) / th.CHeadJPerK * dt
	s.tDriver += (pDriver + qHD - qDA) / th.CDriverJPerK * dt
	if th.SensorDelayS > 0 {
		s.tSensor += (s.tDriver - s.tSensor) * (1 - math.Exp(-dt/th.SensorDelayS))
	}
}

// sensed is the temperature at the MCU's sensor, without the sensor's own error.
func (s *state) sensed(th *Thermal) float64 {
	if th.SensorDelayS > 0 {
		return s.tSensor
	}
	return s.tDriver
}
