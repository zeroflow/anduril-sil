// SPDX-License-Identifier: GPL-3.0-or-later

package supervisor

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/events"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// How the firmware reads the button (fsm/events.h: HOLD_TIMEOUT 24 and RELEASE_TIMEOUT 18
// ticks of 16 ms).
const (
	holdUs    = 384_000
	releaseUs = 288_000
)

const (
	keepSamples = control.HistoryUs / control.SampleUs
	keepMarks   = 200
	liveMarks   = 20
	liveClicks  = 10
	// skips closer together than this are one mark
	skipMergeUs = 5_000_000
)

// recorder follows the driver's events for the web page: the button sequences, the scope's
// samples and the marks. Only an instance with --web has one. The driver calls it under its
// status lock.
type recorder struct {
	light *plant.Light // nil without a light model

	now       int64
	version   uint64 // counts changes, for the stream
	powered   bool
	fwState   string
	peak      float64
	buttonT   int64
	button    bool
	rate      *float64
	rateWall  time.Duration
	rateSim   int64
	rateValid bool

	ring  []control.Sample // ring[i%keepSamples] is sample i
	next  int64            // number of samples so far
	nextT int64            // sim time of the next sample

	clicks  []control.Click
	clickN  int64
	count   int   // presses in the open sequence
	downT   int64 // start of the current press
	upT     int64 // last release
	marks   []control.Mark
	markN   int64
	skipSum int64
}

func newRecorder(light *plant.Light) *recorder { return &recorder{light: light} }

// event folds ev in. st is the status before it.
func (r *recorder) event(ev events.Event, st *control.Status) {
	r.version++
	r.samples(ev.T-1, st) // the rows before ev
	r.advance(ev.T)
	switch ev.K {
	case "in":
		if ev.Ch == "button" && (ev.V == 1) != r.button {
			r.press(ev.T, ev.V == 1)
		}
	case "out":
		switch {
		case ev.Ch == "dbg.state":
			r.fwState = ev.S
		case ev.Ch == plant.ChLumens:
			r.peak = max(r.peak, ev.V)
		}
	case "boot":
		r.powered = true
		if r.button { // the firmware sees a held button as pressed from now on
			r.openClick(ev.T)
		}
		r.mark(ev.T, "boot", fmt.Sprintf("boot %d", ev.Boots))
	case "end":
		r.powered, r.fwState = false, ""
		r.closeClick(ev.T)
		if ev.Reason != control.EndPowerCut {
			r.mark(ev.T, "end", "end: "+ev.Reason)
		}
	}
}

// reach records that sim time got to t.
func (r *recorder) reach(t int64, st *control.Status) {
	if t == r.now && r.nextT > t {
		return
	}
	r.version++
	r.samples(t, st)
	r.advance(t)
}

// samples writes the rows up to t from the state st.
func (r *recorder) samples(t int64, st *control.Status) {
	if r.nextT > t {
		return
	}
	nan := float32(math.NaN())
	val := func(ch string, div float64) float32 {
		if v, ok := st.Outputs[ch]; ok && r.light != nil {
			return float32(v / div)
		}
		return nan
	}
	s := control.Sample{V: [control.NCols]float32{
		control.ColLumens: val(plant.ChLumens, 1), control.ColHead: val(plant.ChTHead, 1), control.ColDriver: val(plant.ChTDriver, 1),
		control.ColCellV: val(plant.ChPVBat, 1), control.ColCellA: val(plant.ChIBat, 1000), control.ColLedA: val(plant.ChILed, 1000),
		control.ColLevel: nan,
	}}
	if r.powered {
		s.V[control.ColLevel] = float32(st.Outputs["dbg.level"])
	}
	if r.button {
		s.V[control.ColButton] = 1
	}
	if skip := (t-r.nextT)/control.SampleUs + 1 - keepSamples; skip > 0 {
		r.nextT += skip * control.SampleUs // older than the ring is long
	}
	for ; r.nextT <= t; r.nextT += control.SampleUs {
		s.T = r.nextT
		if len(r.ring) < keepSamples {
			r.ring = append(r.ring, s)
		} else {
			r.ring[r.next%keepSamples] = s
		}
		r.next++
	}
}

// since returns the samples from number from on, and the number after the last.
func (r *recorder) since(from int64) ([]control.Sample, int64) {
	from = max(from, r.next-int64(len(r.ring)))
	out := make([]control.Sample, 0, max(0, r.next-from))
	for ; from < r.next; from++ {
		out = append(out, r.ring[from%keepSamples])
	}
	return out, r.next
}

// ---------------------------------------------------------------- clicks

func (r *recorder) openClick(t int64) {
	r.count, r.downT = 1, t
	r.clickN++
	r.clicks = append(r.clicks, control.Click{N: r.clickN, Seq: "1C", T: t, EndT: t, Open: true, Powered: r.powered})
	if len(r.clicks) > liveClicks {
		r.clicks = r.clicks[1:]
	}
}

// open is the sequence that can still grow, or nil.
func (r *recorder) open() *control.Click {
	if n := len(r.clicks); n > 0 && r.clicks[n-1].Open {
		return &r.clicks[n-1]
	}
	return nil
}

func (r *recorder) closeClick(t int64) {
	if c := r.open(); c != nil {
		if r.button {
			c.EndT = t
		}
		c.Open = false
	}
}

func (r *recorder) press(t int64, down bool) {
	r.button, r.buttonT = down, t
	c := r.open()
	switch {
	case down && c == nil:
		r.openClick(t)
	case down:
		r.count++
		r.downT = t
		c.Seq = fmt.Sprintf("%dC", r.count)
	case c == nil: // the sequence ended with the power
	case t == r.downT: // no time passed: the firmware saw nothing
		if r.count--; r.count == 0 {
			r.clicks = r.clicks[:len(r.clicks)-1]
			return
		}
		c.Seq = fmt.Sprintf("%dC", r.count)
	default:
		c.EndT = t
		r.upT = t
		if t-r.downT >= holdUs {
			c.Open = false
		}
	}
}

// advance moves the open sequence on to t.
func (r *recorder) advance(t int64) {
	r.now = max(r.now, t)
	c := r.open()
	switch {
	case c == nil:
	case r.button:
		c.EndT = t
		if t-r.downT >= holdUs {
			c.Seq = fmt.Sprintf("%dH", r.count)
		}
	case t-r.upT >= releaseUs:
		c.Open = false
	}
}

// ---------------------------------------------------------------- marks

func (r *recorder) mark(t int64, kind, text string) {
	r.version++
	r.markN++
	r.marks = append(r.marks, control.Mark{N: r.markN, T: t, K: kind, Text: text})
	if len(r.marks) > keepMarks {
		r.marks = r.marks[1:]
	}
}

// skip marks sim time that was given up; a backend that is too slow does it all the time.
func (r *recorder) skip(t, us int64) {
	if n := len(r.marks); n > 0 && r.marks[n-1].K == "skip" && t-r.marks[n-1].T < skipMergeUs {
		r.version++
		r.skipSum += us
		r.marks[n-1].Text = skipText(r.skipSum)
		return
	}
	r.skipSum = us
	r.mark(t, "skip", skipText(us))
}

func skipText(us int64) string { return fmt.Sprintf("skipped %.1f s", float64(us)/1e6) }

// pace measures the real-time factor over about a second of wall time.
func (r *recorder) pace(wall time.Duration, now int64) {
	if !r.rateValid {
		r.rateWall, r.rateSim, r.rateValid = wall, now, true
		return
	}
	if d := wall - r.rateWall; d >= time.Second {
		v := math.Round(float64(now-r.rateSim)/float64(d.Microseconds())*1000) / 1000
		r.rate = &v
		r.rateWall, r.rateSim = wall, now
	}
}

// repace forgets the measured factor: time runs differently from now on.
func (r *recorder) repace() { r.rate, r.rateValid = nil, false }

// ---------------------------------------------------------------- state

var auxNames = [...]string{plant.AuxOff: "off", plant.AuxLow: "low", plant.AuxHigh: "high"}

// live is the state object of docs/web-api.md. Session, Instance and the like come from st.
func (r *recorder) live(st *control.Status, session string) control.Live {
	l := control.Live{
		Session: session, Instance: st.Instance, Target: st.Target, Backend: st.Backend, Commit: st.Commit,
		T: st.T, Phase: st.Phase, Mode: st.Mode, Paused: st.Paused, Speed: st.Speed, Rate: r.rate,
		LagUs: st.LagUs, SkippedUs: st.SkippedUs, Boots: st.Boots, Tailcap: control.TailcapClosed,
		Button: control.LiveButton{Down: r.button, SinceT: r.buttonT},
		Clicks: slices.Clone(r.clicks),
		Marks:  slices.Clone(r.marks[max(0, len(r.marks)-liveMarks):]),
	}
	if l.Clicks == nil {
		l.Clicks = []control.Click{}
	}
	if l.Marks == nil {
		l.Marks = []control.Mark{}
	}
	if st.LastEnd != nil {
		e := *st.LastEnd
		l.LastEnd = &e
	}
	if st.Tailcap != "" {
		l.Tailcap = st.Tailcap
	}
	if st.Paused {
		zero := 0.0
		l.Rate = &zero
	}
	get := func(m map[string]float64, ch string, div float64) *float64 {
		v, ok := m[ch]
		if !ok {
			return nil
		}
		v = math.Round(v/div*1e4) / 1e4
		return &v
	}
	out := st.Outputs
	if r.powered {
		if r.fwState != "" {
			s := r.fwState
			l.Firmware.State = &s
		}
		// the firmware's variables and the chip start at 0; measured values come later
		level, sleep := out["dbg.level"], out["sleep"]
		l.Firmware.Level, l.Firmware.Sleep = &level, &sleep
		l.Firmware.VoltV = get(out, "dbg.voltage", 50) // steps of 20 mV (fsm/adc.h)
		l.Firmware.TempC = get(out, "dbg.temperature", 1)
	}
	l.Heat = control.LiveHeat{
		HeadC: get(out, plant.ChTHead, 1), DriverC: get(out, plant.ChTDriver, 1),
		SensorC: get(st.Inputs, plant.ChTemp, 1), AmbientC: get(st.Inputs, plant.ChAmbient, 1),
	}
	if r.light == nil {
		return l
	}
	l.Light = control.LiveLight{
		Lumens: get(out, plant.ChLumens, 1), ILedA: get(out, plant.ChILed, 1000), ILedCmdA: get(out, plant.ChILedCmd, 1000),
		Channels: plant.ChannelCurrents(r.light, out),
	}
	for name, a := range l.Light.Channels {
		l.Light.Channels[name] = math.Round(a*1e4) / 1e4
	}
	if r.peak > 0 {
		p := r.peak
		l.Light.LumensPeak = &p
	}
	if st.Plant != nil {
		l.Cell = &control.LiveCell{ID: st.Plant.Battery, SOC: get(out, plant.ChSOC, 1), VoltV: get(out, plant.ChPVBat, 1), IA: get(out, plant.ChIBat, 1000)}
	}
	level := func(p plant.AuxPin) string {
		if !r.powered {
			return auxNames[plant.AuxOff]
		}
		return auxNames[p.Level(out)]
	}
	if a := r.light.Aux; a != nil {
		l.Aux = &control.LiveAux{R: level(a.R), G: level(a.G), B: level(a.B)}
		if p := r.light.AuxPWM; p != nil && r.powered {
			if d, ok := p.Duties(out); ok {
				for i := range d {
					d[i] = math.Round(d[i]*1e3) / 1e3
				}
				l.Aux.PWM = &d
			}
		}
	}
	if a := r.light.Aux1; a != nil {
		s := level(a.Pin)
		l.Aux1 = &s
	}
	return l
}

// thin reduces rows to at most n real rows, in order: the first, the last and, per group,
// the ones with the least and the most light, so that flashes survive.
func thin(rows []control.Sample, n int) []control.Sample {
	if len(rows) <= n {
		return rows
	}
	out := make([]control.Sample, 0, n)
	out = append(out, rows[0])
	inner := rows[1 : len(rows)-1]
	groups := (n - 2) / 2
	for g := range groups {
		part := inner[g*len(inner)/groups : (g+1)*len(inner)/groups]
		if len(part) == 0 {
			continue
		}
		lo, hi := 0, 0
		for i := range part {
			v := brightness(part[i])
			if v < brightness(part[lo]) {
				lo = i
			}
			if v > brightness(part[hi]) {
				hi = i
			}
		}
		if lo == hi { // all the same
			hi = len(part) - 1
		}
		if lo > hi {
			lo, hi = hi, lo
		}
		out = append(out, part[lo])
		if hi != lo {
			out = append(out, part[hi])
		}
	}
	return append(out, rows[len(rows)-1])
}

// brightness orders rows: by light, without a plant by level.
func brightness(s control.Sample) float32 {
	for _, v := range []float32{s.V[control.ColLumens], s.V[control.ColLevel]} {
		if v == v {
			return v
		}
	}
	return 0
}
