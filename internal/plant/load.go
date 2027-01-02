// SPDX-License-Identifier: GPL-3.0-or-later

//go:build cgo

package plant

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/zeroflow/anduril-sil/internal/apperr"
)

// Directories of the model kinds, relative to the repo root.
const (
	DirLights    = "plant/lights"
	DirLEDs      = "plant/leds"
	DirBatteries = "plant/batteries"
)

// Ranges of the plant's start values (asil-instance "Plant boot inputs").
const (
	MinSOC, MaxSOC         = 0.0, 1.0
	MinAmbient, MaxAmbient = -40.0, 60.0
	MaxSensorOffset        = 10.0 // either way, C
	DefaultSOC             = 1.0
	DefaultAmbient         = 25.0
)

// Library reads the model files of one repo checkout.
type Library struct {
	Root string
}

var modelRE = regexp.MustCompile(`^[0-9a-f]{4,8}$`)

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// invalid is the invalid_model error for one parameter of one file.
func invalid(file, param, why string) error {
	msg := fmt.Sprintf("model file %s: %s", file, why)
	if param != "" {
		msg = fmt.Sprintf("model file %s: %s: %s", file, param, why)
	}
	return apperr.Failed("invalid_model", msg, map[string]any{"file": file, "param": param})
}

// ids lists the model ids of a kind (file names without .toml), sorted.
func (l Library) ids(dir string) []string {
	ents, _ := os.ReadDir(filepath.Join(l.Root, dir))
	out := []string{}
	for _, e := range ents {
		if n, ok := strings.CutSuffix(e.Name(), ".toml"); ok && !e.IsDir() {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// decode reads dir/id.toml strictly into v, or answers unknown_model.
func (l Library) decode(dir, kind, id string, v any) (string, error) {
	rel := filepath.Join(dir, id+".toml")
	var data []byte
	err := os.ErrNotExist
	if idRE.MatchString(id) {
		data, err = os.ReadFile(filepath.Join(l.Root, rel))
	}
	if errors.Is(err, os.ErrNotExist) {
		known := l.ids(dir)
		return rel, apperr.Failed("unknown_model", fmt.Sprintf("unknown %s model %q; known: %s", kind, id, strings.Join(known, ", ")),
			map[string]any{"kind": kind, "id": id, "candidates": known})
	}
	if err != nil {
		return rel, invalid(rel, "", err.Error())
	}
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var sm *toml.StrictMissingError
		var de *toml.DecodeError
		switch {
		case errors.As(err, &sm) && len(sm.Errors) > 0:
			key := strings.Join(sm.Errors[0].Key(), ".")
			return rel, invalid(rel, key, "unknown parameter")
		case errors.As(err, &de):
			line, _ := de.Position()
			return rel, invalid(rel, strings.Join(de.Key(), "."), fmt.Sprintf("line %d: %s", line, strings.TrimPrefix(de.Error(), "toml: ")))
		}
		return rel, invalid(rel, "", err.Error())
	}
	return rel, nil
}

// checker collects the first validation failure of one file.
type checker struct {
	file string
	err  error
}

func (c *checker) fail(param, format string, args ...any) {
	if c.err == nil {
		c.err = invalid(c.file, param, fmt.Sprintf(format, args...))
	}
}

func (c *checker) schema(v int) {
	if v != Schema {
		c.fail("schema", "must be %d, got %d", Schema, v)
	}
}

func (c *checker) str(param, v string) {
	if v == "" {
		c.fail(param, "missing")
	}
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// positive: > 0.
func (c *checker) positive(param string, v float64) {
	if !finite(v) || v <= 0 {
		c.fail(param, "must be greater than 0, got %g", v)
	}
}

// nonNegative: >= 0.
func (c *checker) nonNegative(param string, v float64) {
	if !finite(v) || v < 0 {
		c.fail(param, "must not be negative, got %g", v)
	}
}

// axis: at least two points, strictly increasing.
func (c *checker) axis(param string, xs []float64) {
	if len(xs) < 2 {
		c.fail(param, "needs at least 2 points")
		return
	}
	for i := 1; i < len(xs); i++ {
		if !finite(xs[i]) || !finite(xs[i-1]) || xs[i] <= xs[i-1] {
			c.fail(param, "points must be increasing (point %d: %g after %g)", i, xs[i], xs[i-1])
			return
		}
	}
}

// curve: the same length as its axis, finite, not negative and, with
// monotone, never decreasing.
func (c *checker) curve(param string, ys []float64, n int, monotone bool) {
	if len(ys) != n {
		c.fail(param, "has %d points, its axis has %d", len(ys), n)
		return
	}
	for i, y := range ys {
		if !finite(y) || y < 0 {
			c.fail(param, "point %d must not be negative, got %g", i, y)
			return
		}
		if monotone && i > 0 && y < ys[i-1] {
			c.fail(param, "must not decrease (point %d: %g after %g)", i, y, ys[i-1])
			return
		}
	}
}

func (c *checker) pin(param string, p Pin) {
	c.str(param+".ch", p.Ch)
	if p.Bit > 15 {
		c.fail(param+".bit", "must be 0 to 15, got %d", p.Bit)
	}
	if p.Level != 0 && p.Level != 1 {
		c.fail(param+".level", "must be 0 or 1, got %d", p.Level)
	}
}

// Port register channels, which aux pins live on: reg.porta_dir and
// reg.porta_out on the AVR-1/2 series, reg.ddra and reg.porta on classic AVR.
var (
	portDirRE = regexp.MustCompile(`^reg\.(?:port([a-z])_dir|ddr([a-z]))$`)
	portOutRE = regexp.MustCompile(`^reg\.(?:port([a-z])_out|port([a-z]))$`)
)

func (c *checker) auxPin(param string, p AuxPin) {
	d, o := portDirRE.FindStringSubmatch(p.Ch), portOutRE.FindStringSubmatch(p.Out)
	switch {
	case d == nil:
		c.fail(param+".ch", "must be a port direction channel (reg.port<x>_dir or reg.ddr<x>), got %q", p.Ch)
	case o == nil:
		c.fail(param+".out", "must be a port output channel (reg.port<x>_out or reg.port<x>), got %q", p.Out)
	case d[1] != o[1] || d[2] != o[2]:
		c.fail(param+".out", "%s and %s are different ports", p.Ch, p.Out)
	case d[2] != "" && p.Pull != "reg.pue"+d[2]:
		c.fail(param+".pull", "must be reg.pue%s, the pull-up register of %s, got %q", d[2], p.Ch, p.Pull)
	case d[2] == "" && p.Pull != "":
		c.fail(param+".pull", "%s has its pull-ups in the pin control registers", p.Ch)
	case p.Bit > 7:
		c.fail(param+".bit", "must be 0 to 7, got %d", p.Bit)
	}
}

func (c *checker) place(param, v string) {
	if v != PlaceFront && v != PlaceButton {
		c.fail(param, "must be %s or %s, got %q", PlaceFront, PlaceButton, v)
	}
}

// Lights loads every light model, sorted by id.
func (l Library) Lights() ([]Light, error) {
	out := []Light{}
	for _, id := range l.ids(DirLights) {
		var m Light
		rel, err := l.decode(DirLights, "light", id, &m)
		if err != nil {
			return nil, err
		}
		m.ID = id
		if err := validateLight(rel, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// Batteries loads every battery model, sorted by id.
func (l Library) Batteries() ([]Battery, error) {
	out := []Battery{}
	for _, id := range l.ids(DirBatteries) {
		b, err := l.Battery(id)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// Takes reports whether cell b fits into the light.
func (l *Light) Takes(b *Battery) bool { return slices.Contains(l.Battery.FormFactors, b.FormFactor) }

// Cell loads the battery model id and checks that light takes it.
func (l Library) Cell(light *Light, id string) (Battery, error) {
	bat, err := l.Battery(id)
	if err != nil {
		return Battery{}, err
	}
	if !light.Takes(&bat) {
		return Battery{}, apperr.Failed("battery_incompatible",
			fmt.Sprintf("battery %s is a %s cell; light %s takes %s", bat.ID, bat.FormFactor, light.ID, strings.Join(light.Battery.FormFactors, ", ")),
			map[string]any{"battery": bat.ID, "form_factor": bat.FormFactor, "light": light.ID, "accepted": light.Battery.FormFactors})
	}
	return bat, nil
}

// Light loads the light model whose target is target. found is false when
// no model names it.
func (l Library) Light(target string) (light Light, found bool, err error) {
	var hits []Light
	for _, id := range l.ids(DirLights) {
		var m Light
		rel, err := l.decode(DirLights, "light", id, &m)
		if err != nil {
			return Light{}, false, err
		}
		m.ID = id
		if err := validateLight(rel, &m); err != nil {
			return Light{}, false, err
		}
		if m.Target == target {
			hits = append(hits, m)
		}
	}
	switch len(hits) {
	case 0:
		return Light{}, false, nil
	case 1:
		return hits[0], true, nil
	}
	return Light{}, false, invalid(DirLights, "target", fmt.Sprintf("light models %s and %s both name target %s", hits[0].ID, hits[1].ID, target))
}

// LED loads the LED model id.
func (l Library) LED(id string) (LED, error) {
	var m LED
	rel, err := l.decode(DirLEDs, "LED", id, &m)
	if err != nil {
		return LED{}, err
	}
	m.ID = id
	return m, validateLED(rel, &m)
}

// Battery loads the battery model id.
func (l Library) Battery(id string) (Battery, error) {
	var m Battery
	rel, err := l.decode(DirBatteries, "battery", id, &m)
	if err != nil {
		return Battery{}, err
	}
	m.ID = id
	return m, validateBattery(rel, &m)
}

// BatteryIDs lists the battery model ids.
func (l Library) BatteryIDs() []string { return l.ids(DirBatteries) }

// dacRanges checks the parameters of a dac-ranges driver.
func (c *checker) dacRanges(m *Light) {
	if len(m.Channels) > 0 {
		c.fail("channels", "belongs to driver %s, not %s", DriverLinearPWM, m.Driver)
	}
	d := m.DAC
	c.str("dac.data_ch", d.DataCh)
	c.str("dac.vref_ch", d.VrefCh)
	if d.Bits < 1 || d.Bits > 16 {
		c.fail("dac.bits", "must be 1 to 16, got %d", d.Bits)
	}
	if d.Shift > 15 {
		c.fail("dac.shift", "must be 0 to 15, got %d", d.Shift)
	}
	c.positive("dac.scale", d.Scale)
	if len(d.VrefV) == 0 {
		c.fail("dac.vref_v", "missing")
	}
	for k, v := range d.VrefV {
		if _, err := strconv.ParseUint(k, 0, 16); err != nil {
			c.fail("dac.vref_v", "key %q is not a register value", k)
		}
		c.positive("dac.vref_v."+k, v)
	}
	for name, p := range m.Enable {
		c.pin("enable."+name, p)
	}
	if len(m.Ranges) == 0 {
		c.fail("ranges", "missing")
	}
	for i, r := range m.Ranges {
		p := fmt.Sprintf("ranges[%d]", i)
		if r.When != nil {
			c.pin(p+".when", *r.When)
		}
		c.positive(p+".rsense_ohm", r.RsenseOhm)
	}
	if e := m.Boost.Efficiency; !finite(e) || e <= 0 || e > 1 {
		c.fail("boost.efficiency", "must be in (0, 1], got %g", e)
	}
	c.positive("boost.i_in_max_a", m.Boost.IInMaxA)
	c.nonNegative("boost.vin_min_v", m.Boost.VinMinV)
	if h := m.Boost.VinHiccupV; h < 0 || h > m.Boost.VinMinV {
		c.fail("boost.vin_hiccup_v", "must be in [0, vin_min_v], got %g", h)
	}
}

// linearPWM checks the parameters of a linear-pwm driver.
func (c *checker) linearPWM(m *Light) {
	d := m.DAC
	for _, x := range []struct {
		key string
		set bool
	}{
		{"boost", m.Boost != Boost{}},
		{"dac", d.DataCh != "" || d.VrefCh != "" || d.Bits != 0 || d.Shift != 0 || d.VrefMask != 0 || d.VrefV != nil || d.Scale != 0},
		{"enable", len(m.Enable) > 0},
		{"ranges", len(m.Ranges) > 0},
	} {
		if x.set {
			c.fail(x.key, "belongs to driver %s, not %s", DriverDACRanges, m.Driver)
		}
	}
	if len(m.Channels) == 0 {
		c.fail("channels", "missing")
	}
	if len(m.Channels) > maxChannels {
		c.fail("channels", "at most %d, got %d", maxChannels, len(m.Channels))
	}
	switched := false
	for i, ch := range m.Channels {
		p := fmt.Sprintf("channels[%d]", i)
		c.str(p+".name", ch.Name)
		c.str(p+".duty_ch", ch.DutyCh)
		c.positive(p+".full_scale", ch.FullScale)
		if ch.TopCh != "" && ch.TopCh == ch.DutyCh {
			c.fail(p+".top_ch", "is the duty channel %s itself", ch.DutyCh)
		}
		c.positive(p+".max_a", ch.MaxA)
		if ch.LEDs < 1 {
			c.fail(p+".leds", "must be at least 1, got %d", ch.LEDs)
		}
		if ch.Switched && switched {
			c.fail(p+".switched", "only one channel can be switched")
		}
		switched = switched || ch.Switched
		if !finite(ch.RiseShare) || ch.RiseShare < 0 || ch.RiseShare >= 0.5 || (ch.RiseShare > 0 && !ch.Switched) {
			c.fail(p+".rise_share", "must be in [0, 0.5) and needs switched")
		}
		if !finite(ch.ROhm) || ch.ROhm < 0 || (ch.ROhm > 0 && !ch.Switched) {
			c.fail(p+".r_ohm", "must not be negative and needs switched")
		}
		if s := ch.RBodyShare; !finite(s) || s < 0 || s > 1 || (s > 0 && (ch.ROhm == 0 || !m.Thermal.hasBody())) {
			c.fail(p+".r_body_share", "must be in [0, 1] and needs r_ohm and the thermal body")
		}
		if r := ch.RTubeOhm; !finite(r) || r < 0 || (r > 0 && (ch.Switched || !m.Thermal.hasBody())) {
			c.fail(p+".r_tube_ohm", "must not be negative, needs the thermal body and does not go with switched")
		}
		c.pin(p+".enable", ch.Enable)
	}
	if m.LED.Series != 1 {
		c.fail("led.series", "must be 1 with driver %s, got %d", m.Driver, m.LED.Series)
	}
	if m.LED.Parallel != nil {
		c.fail("led.parallel", "give the channels' leds with driver %s", m.Driver)
	}
}

func validateLight(file string, m *Light) error {
	c := &checker{file: file}
	c.schema(m.Schema)
	if m.Name != "" || m.Brand != "" {
		c.str("brand", m.Brand)
		c.str("name", m.Name)
	}
	c.str("target", m.Target)
	switch m.Tier {
	case TierMeasured:
		if !strings.HasPrefix(m.TierSource, DirHardwareChecks+"/") {
			c.fail("tier_source", "%s needs its report in %s, got %q", TierMeasured, DirHardwareChecks, m.TierSource)
		}
	case TierDerived, TierEstimated:
		if m.TierSource != "" {
			c.fail("tier_source", "only a measured light has one")
		}
	default:
		c.fail("tier", "must be %s, %s or %s, got %q", TierMeasured, TierDerived, TierEstimated, m.Tier)
	}
	c.str("source", m.Source)
	switch m.Driver {
	case DriverDACRanges:
		c.dacRanges(m)
	case DriverLinearPWM:
		c.linearPWM(m)
	default:
		c.fail("driver", "unknown driver kind %q (known: %s, %s)", m.Driver, DriverDACRanges, DriverLinearPWM)
	}
	c.str("led.model", m.LED.Model)
	if m.LED.Series < 1 {
		c.fail("led.series", "must be at least 1, got %d", m.LED.Series)
	}
	if m.LED.Count < 0 || (m.LED.Count > 0 && m.Driver != DriverLinearPWM) {
		c.fail("led.count", "must be positive and needs driver %s", DriverLinearPWM)
	}
	if v := m.LED.VoltageV; v != nil {
		c.ledVoltage("led.voltage_v", *v)
	}
	if o := m.Optic; o != nil && !(*o >= 0.3 && *o <= 1) {
		c.fail("optic", "must be 0.3 to 1, got %g", *o)
	}
	if p := m.LED.Parallel; p != nil && *p < 1 {
		c.fail("led.parallel", "must be at least 1, got %d", *p)
	}
	if f := m.OutputFactor; f != nil && !(*f >= 0.5 && *f <= 2) {
		c.fail("output_factor", "must be 0.5 to 2, got %g", *f)
	}
	if s := m.Measured; s != nil {
		c.str("measured.source", s.Source)
		if !finite(s.SensorOffset) || math.Abs(s.SensorOffset) > MaxSensorOffset {
			c.fail("measured.sensor_offset", "must be within %g to %g, got %g", -MaxSensorOffset, MaxSensorOffset, s.SensorOffset)
		}
	}
	if s := m.SimpleUI; s != nil && (s.EEPROM < 1 || s.EEPROM > 255) {
		c.fail("simple_ui.eeprom", "must be 1 to 255, got %d", s.EEPROM)
	}
	t := m.Thermal
	c.positive("thermal.c_head_j_per_k", t.CHeadJPerK)
	c.positive("thermal.c_driver_j_per_k", t.CDriverJPerK)
	c.positive("thermal.k_head_driver_w_per_k", t.KHeadDriverWPerK)
	c.positive("thermal.k_driver_ambient_w_per_k", t.KDriverAmbientWPerK)
	switch {
	case t.CBodyJPerK == nil && t.KHeadBodyWPerK != nil:
		c.fail("thermal.c_body_j_per_k", "missing (k_head_body_w_per_k needs it)")
	case t.CBodyJPerK != nil && t.KHeadBodyWPerK == nil:
		c.fail("thermal.k_head_body_w_per_k", "missing (c_body_j_per_k needs it)")
	case t.hasBody():
		c.positive("thermal.c_body_j_per_k", *t.CBodyJPerK)
		c.positive("thermal.k_head_body_w_per_k", *t.KHeadBodyWPerK)
	}
	c.nonNegative("thermal.sensor_delay_s", t.SensorDelayS)
	if c.err == nil && t.minTau() < 0.1 {
		c.fail("thermal", "the smallest time constant C/k is %.3g s, below 0.1 s (the 10 ms plant tick would be unstable)", t.minTau())
	}
	if a := m.Aux; a != nil {
		for _, x := range []struct {
			name string
			p    AuxPin
		}{{"aux.r", a.R}, {"aux.g", a.G}, {"aux.b", a.B}} {
			c.auxPin(x.name, x.p)
		}
		if a.Place != "" {
			c.place("aux.place", a.Place)
		}
	}
	if p := m.AuxPWM; p != nil {
		for _, x := range [][2]string{{"run_ch", p.RunCh}, {"r_ch", p.RCh}, {"g_ch", p.GCh}, {"b_ch", p.BCh}} {
			c.str("aux_pwm."+x[0], x[1])
		}
		c.positive("aux_pwm.full_scale", p.FullScale)
	}
	if a := m.Aux1; a != nil {
		p := a.Pin
		if p.Pull != "" && p.Pull == p.Out {
			// the attiny85 has no pull-up register: an input's output bit is its pull-up
			p.Pull = "reg.pue" + strings.TrimPrefix(p.Ch, "reg.ddr")
		}
		c.auxPin("aux1.pin", p)
		c.place("aux1.place", a.Place)
	}
	if m.Clamp != nil {
		c.pin("clamp.pin", m.Clamp.Pin)
	}
	if a := m.Anduril; a != nil {
		if !modelRE.MatchString(a.Model) {
			c.fail("anduril.model", "must be the digits of the model number, got %q", a.Model)
		}
		c.str("anduril.mcu", a.MCU)
	}
	if d := m.Dither; d != nil {
		c.positive("dither.steps", float64(d.Steps))
		c.positive("dither.period_cycles", float64(d.PeriodCycles))
		for _, ch := range m.Outputs() {
			if strings.HasPrefix(ch, "pwm.") && d.Registers[ch] == "" {
				c.fail("dither.registers", "%s has no PWM register", ch)
			}
		}
	}
	c.str("battery.default", m.Battery.Default)
	if len(m.Battery.FormFactors) == 0 {
		c.fail("battery.form_factors", "missing")
	}
	return c.err
}

func (c *checker) ledVoltage(param string, v float64) {
	if v != 3 && v != 6 && v != 12 {
		c.fail(param, "must be 3, 6 or 12, got %g", v)
	}
}

// ledSources: in order, without a gap, from 0 to the end of the table.
func (c *checker) ledSources(m *LED) {
	if len(m.Sources) == 0 {
		c.fail("sources", "missing")
		return
	}
	at, last := 0.0, m.IA[len(m.IA)-1]
	for i, s := range m.Sources {
		p := fmt.Sprintf("sources[%d]", i)
		if !slices.Contains([]string{SourceDatasheet, SourceTest, SourceRecording, SourceEstimate}, s.Kind) {
			c.fail(p+".kind", "must be %s, %s, %s or %s, got %q", SourceDatasheet, SourceTest, SourceRecording, SourceEstimate, s.Kind)
		}
		c.str(p+".document", s.Document)
		if s.Kind == SourceDatasheet || s.Kind == SourceTest {
			c.str(p+".url", s.URL)
		}
		if s.Destroyed != nil && s.Kind != SourceTest {
			c.fail(p+".destroyed", "belongs to a %s", SourceTest)
		}
		if s.FromA != at {
			c.fail(p+".from_a", "no source, or two, for %g to %g A", min(at, s.FromA), max(at, s.FromA))
		}
		if !finite(s.ToA) || s.ToA <= s.FromA {
			c.fail(p+".to_a", "must be above from_a, got %g", s.ToA)
		}
		at = s.ToA
	}
	if at != last {
		c.fail("sources", "no source for %g to %g A", min(at, last), max(at, last))
	}
}

func validateLED(file string, m *LED) error {
	c := &checker{file: file}
	c.schema(m.Schema)
	c.str("maker", m.Maker)
	c.str("type", m.Type)
	c.ledVoltage("voltage_v", m.VoltageV)
	if m.HouseBrand && m.DatasheetToA() > 0 {
		c.fail("house_brand", "a house brand has no datasheet, but a source is one")
	}
	switch {
	case m.FluxAt != FluxAtLED && m.FluxAt != FluxAtFront:
		c.fail("flux_at", "must be %s or %s, got %q", FluxAtLED, FluxAtFront, m.FluxAt)
	case m.FluxAt == FluxAtFront && len(m.OnlyFor) == 0:
		c.fail("only_for", "missing: light in front of a light belongs to that light")
	}
	c.str("source", m.Source)
	c.axis("i_a", m.IA)
	if c.err == nil && m.IA[0] != 0 {
		c.fail("i_a", "must start at 0, got %g", m.IA[0])
	}
	c.curve("vf_v", m.VfV, len(m.IA), true)
	if c.err == nil && m.VfV[0] <= 0 {
		c.fail("vf_v", "must be greater than 0, got %g at 0 A", m.VfV[0])
	}
	c.curve("flux_lm", m.FluxLm, len(m.IA), true)
	c.positive("lm_per_w", m.LmPerW)
	if m.FluxDropPerK != nil {
		c.nonNegative("flux_drop_per_k", *m.FluxDropPerK)
	}
	if c.err == nil {
		c.ledSources(m)
	}
	if m.RatedA != nil {
		c.positive("rated_a", *m.RatedA)
		if c.err == nil && !slices.ContainsFunc(m.Sources, func(s LEDSource) bool { return s.Kind == SourceDatasheet }) && m.RatedFrom == "" {
			c.fail("rated_from", "missing: no source is a datasheet")
		}
	}
	return c.err
}

func validateBattery(file string, m *Battery) error {
	c := &checker{file: file}
	c.schema(m.Schema)
	c.str("source", m.Source)
	c.str("form_factor", m.FormFactor)
	c.positive("capacity_ah", m.CapacityAh)
	c.axis("soc", m.SOC)
	if c.err == nil && (m.SOC[0] != 0 || m.SOC[len(m.SOC)-1] != 1) {
		c.fail("soc", "must run from 0 to 1, got %g to %g", m.SOC[0], m.SOC[len(m.SOC)-1])
	}
	c.curve("ocv_v", m.OCVV, len(m.SOC), true)
	switch {
	case m.RiOhm != nil && m.RiOhmSOC != nil:
		c.fail("ri_ohm", "give ri_ohm or ri_ohm_soc, not both")
	case m.RiOhm != nil:
		c.nonNegative("ri_ohm", *m.RiOhm)
	case m.RiOhmSOC != nil:
		c.curve("ri_ohm_soc", m.RiOhmSOC, len(m.SOC), false)
	default:
		c.fail("ri_ohm", "missing (or ri_ohm_soc)")
	}
	c.nonNegative("rc_r_ohm", m.RcROhm)
	c.positive("rc_tau_s", m.RcTauS)
	return c.err
}

// Choice is what `up` or a scenario asks of the plant: a battery id (""
// for the light's default), the state of charge and the ambient
// temperature.
type Choice struct {
	Battery string
	LED     string // "" for the light's own
	SOC     float64
	Ambient float64
	// SensorOffset is the error of the MCU's temperature sensor in one light,
	// known from its own readout; 0 is an exact sensor.
	SensorOffset float64
}

// CheckRanges answers value_out_of_range for the state of charge or the
// ambient temperature.
func (ch Choice) CheckRanges() error {
	if !finite(ch.SOC) || ch.SOC < MinSOC || ch.SOC > MaxSOC {
		return apperr.Failed("value_out_of_range", fmt.Sprintf("soc=%g is out of range (%g to %g)", ch.SOC, MinSOC, MaxSOC),
			map[string]any{"ch": "soc", "v": ch.SOC, "min": MinSOC, "max": MaxSOC})
	}
	if !finite(ch.Ambient) || ch.Ambient < MinAmbient || ch.Ambient > MaxAmbient {
		return apperr.Failed("value_out_of_range", fmt.Sprintf("ambient=%g is out of range (%g to %g)", ch.Ambient, MinAmbient, MaxAmbient),
			map[string]any{"ch": "ambient", "v": ch.Ambient, "min": MinAmbient, "max": MaxAmbient})
	}
	if !finite(ch.SensorOffset) || math.Abs(ch.SensorOffset) > MaxSensorOffset {
		return apperr.Failed("value_out_of_range", fmt.Sprintf("sensor_offset=%g is out of range (%g to %g)", ch.SensorOffset, -MaxSensorOffset, MaxSensorOffset),
			map[string]any{"ch": "sensor_offset", "v": ch.SensorOffset, "min": -MaxSensorOffset, "max": MaxSensorOffset})
	}
	return nil
}

// Resolve loads the plant for target: its light model, the LED and the
// battery, checked against each other. found is false when no light model
// names the target (the caller decides whether that is an error).
func (l Library) Resolve(target string, ch Choice) (cfg *Config, found bool, err error) {
	if err := ch.CheckRanges(); err != nil {
		return nil, false, err
	}
	light, found, err := l.Light(target)
	if err != nil || !found {
		return nil, found, err
	}
	light, led, err := l.chooseLED(light, ch.LED)
	if err != nil {
		return nil, true, err
	}
	id := ch.Battery
	if id == "" {
		id = light.Battery.Default
	}
	bat, err := l.Cell(&light, id)
	if err != nil {
		return nil, true, err
	}
	return &Config{Light: light, LED: led, Battery: bat, SOC: ch.SOC, Ambient: ch.Ambient, SensorOffset: ch.SensorOffset}, true, nil
}

// NoLightModel is the no_light_model error for target.
func NoLightModel(target string) error {
	return apperr.Failed("no_light_model", fmt.Sprintf("no light model in %s names target %s; the plant cannot run for it (--plant none)", DirLights, target),
		map[string]any{"target": target})
}
