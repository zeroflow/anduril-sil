// SPDX-License-Identifier: GPL-3.0-or-later

//go:build cgo

// Package plant is the physical model of a light that closes the loop with
// the simulated firmware (change p2-plant-d3aa): the driver turns register
// outputs into an LED current, the LED gives light and heat, a boost
// converter draws the power from a battery with internal resistance and
// limited capacity, and two thermal nodes heat up. The battery voltage and
// the driver-board temperature go back to the firmware as its vbat and temp
// inputs.
//
// The models are data: TOML files under plant/ in the repo (model.go and
// load.go). The plant itself (plant.go, and physics.hpp in C++) is a pure function of
// its state, the output changes of one tick and the tick length.
package plant

import (
	"maps"
	"math"
	"slices"
)

// Schema is the schema value of every model file of this version.
const Schema = 1

// maxChannels is how many channels a light can have (max_channels in physics.hpp).
const maxChannels = 8

// Pin is a condition on one bit of an output channel.
type Pin struct {
	Ch    string `toml:"ch" json:"ch"`
	Bit   uint   `toml:"bit" json:"bit"`
	Level int    `toml:"level" json:"level"`
}

// DAC is the DAC part of a dac-ranges driver: the data register (a
// left-aligned value of Bits bits, Shift bits up), the reference register
// whose masked value selects a voltage, and the scale from DAC volts to
// sense volts.
type DAC struct {
	DataCh   string             `toml:"data_ch" json:"data_ch"`
	Shift    uint               `toml:"shift" json:"shift"`
	Bits     uint               `toml:"bits" json:"bits"`
	VrefCh   string             `toml:"vref_ch" json:"vref_ch"`
	VrefMask uint               `toml:"vref_mask" json:"vref_mask"`
	VrefV    map[string]float64 `toml:"vref_v" json:"vref_v"`
	Scale    float64            `toml:"scale" json:"scale"`
}

// Range is one current range: its sense resistor, selected when When holds
// (the first matching range wins; a range without When always matches).
type Range struct {
	When      *Pin    `toml:"when" json:"when,omitempty"`
	RsenseOhm float64 `toml:"rsense_ohm" json:"rsense_ohm"`
}

// Boost is the boost converter between battery and LED.
type Boost struct {
	Efficiency float64 `toml:"efficiency" json:"efficiency"`
	IInMaxA    float64 `toml:"i_in_max_a" json:"i_in_max_a"`
	VinMinV    float64 `toml:"vin_min_v" json:"vin_min_v"`
	// VinHiccupV is the average cell voltage while the boost hiccups at
	// its UVLO threshold: it cuts out only after the cell has collapsed
	// below VinMinV, so the average sits below the threshold.
	VinHiccupV float64 `toml:"vin_hiccup_v" json:"vin_hiccup_v"`
}

// PWMChannel is one channel of a linear-pwm driver: a constant-current sink
// whose current is MaxA times the duty (the value of DutyCh over FullScale)
// while its enable pin holds, and the LEDs it feeds in parallel. TopCh names
// the timer register that holds the period, for firmware that changes it: the
// duty is then relative to that value, and to FullScale until it is known.
//
// Switched is for a FET without a regulator: MaxA flows while it is on, and the
// duty is the share of time it is on. The LEDs then work at MaxA or at what the
// other channels give, not at the mean current, which matters because their light
// does not grow in proportion to the current. RiseShare is the time constant with
// which that current rises after the FET opens (inductance of the loop, slow gate),
// as a share of the PWM period; at full duty the FET stays open and nothing is lost.
// With ROhm, the resistance between cell and LEDs (FET, wires, springs), the current
// while on follows from the cell's voltage, and MaxA only limits it. RBodyShare is
// the part of ROhm outside the driver board (springs, wires, contacts of the tube):
// its heat goes to the body.
//
// RTubeOhm is for a channel with a regulator: the resistance between cell and LEDs
// outside the driver board. The regulator keeps the current only while the cell has the
// voltage for LEDs and resistance; below that the channel carries what the voltage allows.
// The resistance's heat goes to the body.
type PWMChannel struct {
	Name       string  `toml:"name" json:"name"`
	DutyCh     string  `toml:"duty_ch" json:"duty_ch"`
	FullScale  float64 `toml:"full_scale" json:"full_scale"`
	TopCh      string  `toml:"top_ch" json:"top_ch,omitempty"`
	MaxA       float64 `toml:"max_a" json:"max_a"`
	LEDs       int     `toml:"leds" json:"leds"`
	Switched   bool    `toml:"switched" json:"switched,omitempty"`
	RiseShare  float64 `toml:"rise_share" json:"rise_share,omitempty"`
	ROhm       float64 `toml:"r_ohm" json:"r_ohm,omitempty"`
	RBodyShare float64 `toml:"r_body_share" json:"r_body_share,omitempty"`
	RTubeOhm   float64 `toml:"r_tube_ohm" json:"r_tube_ohm,omitempty"`
	Enable     Pin     `toml:"enable" json:"enable"`
}

// LEDRef names the LED model, how many LEDs are in series, and how many
// equal strings are in parallel (1 when absent).
type LEDRef struct {
	Model    string `toml:"model" json:"model"`
	Series   int    `toml:"series" json:"series"`
	Parallel *int   `toml:"parallel" json:"parallel,omitempty"`
	// VoltageV is the nominal voltage of the LED that one place of the board takes (default 3).
	VoltageV *float64 `toml:"voltage_v" json:"voltage_v,omitempty"`
	// Count is the number of LEDs of a linear-pwm light whose channels do not all feed
	// the same LEDs. For display only.
	Count int `toml:"count" json:"count,omitempty"`
}

func (r LEDRef) voltage() float64 { return orElse(r.VoltageV, 3) }

// strings is the number of equal LED strings in parallel.
func (r LEDRef) strings() int {
	if r.Parallel == nil {
		return 1
	}
	return *r.Parallel
}

// Thermal holds the two lumped nodes: head (LEDs) and driver board (boost,
// MCU temperature sensor), and optionally a third one behind the head, the
// body with the cell, which exchanges heat with the head only.
//
// SensorDelayS is the time constant with which the MCU's temperature sensor follows the
// driver board, where the part that heats the board is not next to the MCU. Without it
// the sensor has the board's temperature.
type Thermal struct {
	CHeadJPerK          float64  `toml:"c_head_j_per_k" json:"c_head_j_per_k"`
	CDriverJPerK        float64  `toml:"c_driver_j_per_k" json:"c_driver_j_per_k"`
	KHeadDriverWPerK    float64  `toml:"k_head_driver_w_per_k" json:"k_head_driver_w_per_k"`
	KDriverAmbientWPerK float64  `toml:"k_driver_ambient_w_per_k" json:"k_driver_ambient_w_per_k"`
	CBodyJPerK          *float64 `toml:"c_body_j_per_k" json:"c_body_j_per_k,omitempty"`
	KHeadBodyWPerK      *float64 `toml:"k_head_body_w_per_k" json:"k_head_body_w_per_k,omitempty"`
	SensorDelayS        float64  `toml:"sensor_delay_s" json:"sensor_delay_s,omitempty"`
}

// hasBody reports whether the model has the body node.
func (t Thermal) hasBody() bool { return t.CBodyJPerK != nil && t.KHeadBodyWPerK != nil }

// minTau returns the smallest thermal time constant C/k of the nodes.
func (t Thermal) minTau() float64 {
	driver := t.CDriverJPerK / (t.KHeadDriverWPerK + t.KDriverAmbientWPerK)
	if !t.hasBody() {
		return math.Min(t.CHeadJPerK/t.KHeadDriverWPerK, driver)
	}
	head := t.CHeadJPerK / (t.KHeadDriverWPerK + *t.KHeadBodyWPerK)
	return min(head, driver, *t.CBodyJPerK / *t.KHeadBodyWPerK)
}

// BatterySlot is what cells a light takes and which one it ships with.
type BatterySlot struct {
	Default     string   `toml:"default" json:"default"`
	FormFactors []string `toml:"form_factors" json:"form_factors"`
}

// Light is a light model (plant/lights/ID.toml).
type Light struct {
	ID     string `toml:"-" json:"id"`
	Schema int    `toml:"schema" json:"-"`
	// Brand and Name are what people call the light. For display only.
	Brand  string `toml:"brand" json:"brand,omitempty"`
	Name   string `toml:"name" json:"name,omitempty"`
	Target string `toml:"target" json:"target"`
	// Tier says how far the model with its own LED was checked: TierMeasured, TierDerived or TierEstimated. TierSource
	// is the hardware check behind the first. With another LED: TierWith.
	Tier       string         `toml:"tier" json:"tier,omitempty"`
	TierSource string         `toml:"tier_source" json:"tier_source,omitempty"`
	Driver     string         `toml:"driver" json:"driver"`
	Source     string         `toml:"source" json:"source"`
	DAC        DAC            `toml:"dac" json:"dac"`
	Enable     map[string]Pin `toml:"enable" json:"enable"`
	Ranges     []Range        `toml:"ranges" json:"ranges"`
	Boost      Boost          `toml:"boost" json:"boost"`
	// Channels are the channels of a linear-pwm driver, which has no DAC,
	// enable, ranges or boost.
	Channels []PWMChannel `toml:"channels" json:"channels,omitempty"`
	LED      LEDRef       `toml:"led" json:"led"`
	Thermal  Thermal      `toml:"thermal" json:"thermal"`
	Battery  BatterySlot  `toml:"battery" json:"battery"`
	// Aux, when present, are the passive aux RGB pins (sil-invariants).
	Aux *Aux `toml:"aux" json:"aux,omitempty"`
	// AuxPWM, when present, is the timer that can drive the aux RGB pins instead.
	AuxPWM *AuxPWM `toml:"aux_pwm" json:"aux_pwm,omitempty"`
	// Aux1, when present, is the light's single extra LED (the firmware's AUX1_LED), in
	// most lights in the button.
	Aux1 *Aux1 `toml:"aux1" json:"aux1,omitempty"`
	// Clamp, when present, is the pin that forces the LED output to zero.
	Clamp *Clamp `toml:"clamp" json:"clamp,omitempty"`
	// OutputFactor, when present, corrects the reported lumens of this light: optic, flux bin and
	// the scale of the sources differ per light. Nothing else uses it, above all not the heat.
	OutputFactor *float64 `toml:"output_factor" json:"output_factor,omitempty"`
	// LumensBasis says in a few words what the absolute light rests on. For display only.
	LumensBasis string `toml:"lumens_basis" json:"lumens_basis,omitempty"`
	// Optic is the share of a bare LED's light that leaves the light (default DefaultOptic). Only an LED that is
	// not the light's own needs it: the file of the own one has the loss in its flux.
	Optic *float64 `toml:"optic" json:"optic,omitempty"`
	// Measured, when present, is what the recordings say about the one light they were taken from.
	// The simulation does not use it: it is for people who want to compare with that light.
	Measured *Measured `toml:"measured" json:"measured,omitempty"`
	// SimpleUI is where the firmware keeps whether its simple UI is on.
	SimpleUI *SimpleUI `toml:"simple_ui" json:"simple_ui,omitempty"`
	// Anduril and Dither are for the browser core only, which needs the first of every light and the
	// second where the plant reads a level.
	Anduril *Anduril `toml:"anduril" json:"-"`
	Dither  *Dither  `toml:"dither" json:"-"`
}

// Anduril names the firmware of the light as an image shows it: the model number in its version
// string, and the chip that it is for.
type Anduril struct {
	Model string `toml:"model" json:"model_number"`
	MCU   string `toml:"mcu" json:"mcu"`
}

// Dither says how to find a level (a channel pwm.*) without the firmware's variable, for an image without symbols:
// an interrupt dithers the PWM register to it. Registers has the register of each level. The mean of one over
// Steps periods of PeriodCycles CPU cycles, times Steps, is the level.
type Dither struct {
	Steps        int               `toml:"steps" json:"steps"`
	PeriodCycles int               `toml:"period_cycles" json:"period_cycles"`
	Registers    map[string]string `toml:"registers" json:"registers"`
}

// Measured are the traits of one real light that do not belong to its type.
type Measured struct {
	SensorOffset float64 `toml:"sensor_offset" json:"sensor_offset"` // as Config.SensorOffset
	Source       string  `toml:"source" json:"source"`
}

// SimpleUI locates the firmware's simple_ui_active in the EEPROM.
type SimpleUI struct {
	EEPROM  int  `toml:"eeprom" json:"eeprom"`   // address of the byte
	Default bool `toml:"default" json:"default"` // while the EEPROM is blank (SIMPLE_UI_ACTIVE)
}

// eepromMarker says that the firmware has saved its settings (fsm/eeprom.h: EEP_MARKER, at 0).
const eepromMarker = 0xa5

// Active reads the EEPROM content.
func (s *SimpleUI) Active(eeprom []byte) bool {
	if len(eeprom) <= s.EEPROM || eeprom[0] != eepromMarker {
		return s.Default
	}
	return eeprom[s.EEPROM] != 0
}

// Outputs are the output channels that decide the LED current, each once, always in the same order.
func (l *Light) Outputs() []string {
	var chs []string
	add := func(ch string) {
		if ch != "" && !slices.Contains(chs, ch) {
			chs = append(chs, ch)
		}
	}
	add(l.DAC.DataCh)
	add(l.DAC.VrefCh)
	for _, k := range slices.Sorted(maps.Keys(l.Enable)) {
		add(l.Enable[k].Ch)
	}
	for _, r := range l.Ranges {
		if r.When != nil {
			add(r.When.Ch)
		}
	}
	for _, c := range l.Channels {
		add(c.DutyCh)
		add(c.TopCh)
		add(c.Enable.Ch)
	}
	return chs
}

// AuxPin is one passive aux LED pin: the port's direction and output
// registers and the bit. Off is an output low, low an input with pull-up,
// high an output high.
type AuxPin struct {
	Ch  string `toml:"ch" json:"ch"`   // direction register, e.g. reg.porta_dir or reg.ddra
	Out string `toml:"out" json:"out"` // output register, e.g. reg.porta_out or reg.porta
	Bit uint   `toml:"bit" json:"bit"`
	// Pull is the pull-up register (reg.pue<x>) of a chip that has one:
	// an input is then low only with its pull-up on, else off.
	Pull string `toml:"pull" json:"pull,omitempty"`
}

// Levels of an aux pin.
const (
	AuxOff  = 0 // output low, or a floating input
	AuxLow  = 1 // input with pull-up
	AuxHigh = 2 // output high
)

// Level decodes the pin's level from the output channels.
func (p AuxPin) Level(v map[string]float64) int {
	m := uint64(1) << p.Bit
	if uint64(v[p.Ch])&m == 0 {
		if p.Pull != "" && uint64(v[p.Pull])&m == 0 {
			return AuxOff // floating
		}
		return AuxLow
	}
	if uint64(v[p.Out])&m != 0 {
		return AuxHigh
	}
	return AuxOff
}

// Aux are the red, green and blue aux pins.
type Aux struct {
	R AuxPin `toml:"r" json:"r"`
	G AuxPin `toml:"g" json:"g"`
	B AuxPin `toml:"b" json:"b"`
	// Place is where the LEDs sit, front (the default) or button. For display only.
	Place string `toml:"place" json:"place,omitempty"`
}

// AuxPWM is the timer that drives the aux RGB pins while RunCh, its register of enabled
// outputs, is not 0. A duty is the value of its channel over FullScale.
type AuxPWM struct {
	RunCh     string  `toml:"run_ch" json:"run_ch"`
	RCh       string  `toml:"r_ch" json:"r_ch"`
	GCh       string  `toml:"g_ch" json:"g_ch"`
	BCh       string  `toml:"b_ch" json:"b_ch"`
	FullScale float64 `toml:"full_scale" json:"full_scale"`
}

// Duties are the duties of red, green and blue, 0 to 1; ok is false while the timer does
// not drive the pins.
func (p *AuxPWM) Duties(v map[string]float64) (rgb [3]float64, ok bool) {
	if v[p.RunCh] == 0 {
		return rgb, false
	}
	for i, ch := range []string{p.RCh, p.GCh, p.BCh} {
		rgb[i] = math.Min(1, v[ch]/p.FullScale)
	}
	return rgb, true
}

// Aux1 is a single extra LED: its pin and where it sits, front or button.
type Aux1 struct {
	Pin   AuxPin `toml:"pin" json:"pin"`
	Place string `toml:"place" json:"place"`
}

// Places of aux LEDs.
const (
	PlaceFront  = "front"
	PlaceButton = "button"
)

// LEDCount is the number of LEDs of the light.
func (l *Light) LEDCount() int {
	if l.LED.Count > 0 {
		return l.LED.Count
	}
	if l.Driver != DriverLinearPWM {
		return l.LED.Series * l.LED.strings()
	}
	n := 0
	for _, c := range l.Channels {
		n = max(n, c.LEDs)
	}
	return n
}

// MainChannel is the name of the one channel of a dac-ranges driver.
const MainChannel = "main"

// ChannelCurrents is the current in A that each channel regulates to, by its name.
func ChannelCurrents(l *Light, regs map[string]float64) map[string]float64 {
	if l.Driver != DriverLinearPWM {
		return map[string]float64{MainChannel: Commanded(l, regs)}
	}
	each, _ := commanded(l, regs)
	out := make(map[string]float64, len(l.Channels))
	for i := range l.Channels {
		out[l.Channels[i].Name] = each[i]
	}
	return out
}

// Clamp is the pin and level at which the driver forces the LED output to
// zero (the D3AA's IN- NFET).
type Clamp struct {
	Pin Pin `toml:"pin" json:"pin"`
}

// The driver kinds. dac-ranges: a DAC sets the sense voltage, pins select one
// of several sense resistors, and a boost converter feeds the LEDs.
// linear-pwm: current sinks between battery and LEDs, set by PWM.
const (
	DriverDACRanges = "dac-ranges"
	DriverLinearPWM = "linear-pwm"
)

// LED is an LED model (plant/leds/ID.toml): forward voltage and luminous
// flux of one LED over its current, and the luminous efficacy of its
// radiation (lm per optical W) to turn flux into optical power.
type LED struct {
	ID     string `toml:"-" json:"id"`
	Schema int    `toml:"schema" json:"-"`
	// Maker is who makes the LED, or sells it under this name. Nothing else spells it.
	Maker string `toml:"maker" json:"maker"`
	// HouseBrand says that Maker only sells the LED under its own brand: who makes it is not known, and there is no datasheet.
	HouseBrand bool `toml:"house_brand" json:"house_brand,omitempty"`
	// Type is the LED as people order it; several files can have the same one.
	Type string `toml:"type" json:"type"`
	// Variant is the rest of the name: colour, bin, and for a fitted file the light.
	Variant string `toml:"variant" json:"variant,omitempty"`
	// VoltageV is the nominal voltage of one LED: 3, 6 or 12.
	VoltageV float64 `toml:"voltage_v" json:"voltage_v"`
	// FluxAt says whether FluxLm is the light of the bare LED or that in front of a light.
	FluxAt string `toml:"flux_at" json:"flux_at"`
	// RatedA is the highest continuous current of the datasheet; nil: none is known.
	RatedA *float64 `toml:"rated_a" json:"rated_a,omitempty"`
	// RatedFrom is the document of RatedA where no part of the table comes from it.
	RatedFrom string `toml:"rated_from" json:"rated_from,omitempty"`
	// OnlyFor are the lights (ids) whose fitted values the file belongs to; empty: for all.
	OnlyFor []string    `toml:"only_for" json:"only_for,omitempty"`
	Sources []LEDSource `toml:"sources" json:"sources"`
	Source  string      `toml:"source" json:"source"`

	IA     []float64 `toml:"i_a" json:"i_a"`
	VfV    []float64 `toml:"vf_v" json:"vf_v"`
	FluxLm []float64 `toml:"flux_lm" json:"flux_lm"`
	LmPerW float64   `toml:"lm_per_w" json:"lm_per_w"`
	// FluxDropPerK, when present, is the share of the flux at 25 C that is
	// lost per kelvin of the head above 25 C.
	FluxDropPerK *float64 `toml:"flux_drop_per_k" json:"flux_drop_per_k,omitempty"`
}

// LEDSource is where the table comes from between two currents.
type LEDSource struct {
	Kind       string  `toml:"kind" json:"kind"`
	Document   string  `toml:"document" json:"document"`
	Revision   string  `toml:"revision" json:"revision,omitempty"`
	URL        string  `toml:"url" json:"url,omitempty"`
	Date       string  `toml:"date" json:"date,omitempty"`
	FromA      float64 `toml:"from_a" json:"from_a"`
	ToA        float64 `toml:"to_a" json:"to_a"`
	Conditions string  `toml:"conditions" json:"conditions,omitempty"`
	Bin        string  `toml:"bin" json:"bin,omitempty"`
	// Destroyed says for a test whether it damaged the LED; nil: the source does not say.
	Destroyed *bool `toml:"destroyed" json:"destroyed,omitempty"`
}

// Kinds of a source, and where a flux was measured.
const (
	SourceDatasheet = "datasheet"
	SourceTest      = "test"      // by a third party
	SourceRecording = "recording" // of one of the real lights
	SourceEstimate  = "estimate"

	FluxAtLED   = "led"
	FluxAtFront = "front"
)

// Battery is a cell model (plant/batteries/ID.toml): open-circuit voltage
// over state of charge, internal resistance (a scalar or a table over the
// same axis), one RC pair and the capacity.
type Battery struct {
	ID         string    `toml:"-" json:"id"`
	Schema     int       `toml:"schema" json:"-"`
	Source     string    `toml:"source" json:"source"`
	FormFactor string    `toml:"form_factor" json:"form_factor"`
	CapacityAh float64   `toml:"capacity_ah" json:"capacity_ah"`
	SOC        []float64 `toml:"soc" json:"soc"`
	OCVV       []float64 `toml:"ocv_v" json:"ocv_v"`
	RiOhm      *float64  `toml:"ri_ohm" json:"ri_ohm,omitempty"`
	RiOhmSOC   []float64 `toml:"ri_ohm_soc" json:"ri_ohm_soc,omitempty"`
	RcROhm     float64   `toml:"rc_r_ohm" json:"rc_r_ohm"`
	RcTauS     float64   `toml:"rc_tau_s" json:"rc_tau_s"`
}

// OCV is the open-circuit voltage at state of charge soc (clamped to the
// curve's ends).
func (b *Battery) OCV(soc float64) float64 { v, _ := b.at(soc); return v }

// Ri is the internal resistance at state of charge soc.
func (b *Battery) Ri(soc float64) float64 { _, r := b.at(soc); return r }

// Config is a resolved plant: the light, its LED and the chosen battery,
// with the start state. It is self-contained (spec.json carries it), so a
// running instance does not change when a model file is edited.
type Config struct {
	Light   Light   `json:"light"`
	LED     LED     `json:"led"`
	Battery Battery `json:"battery"`
	SOC     float64 `json:"soc"`
	Ambient float64 `json:"ambient"`
	// SensorOffset is the error of the MCU's temperature sensor in this very light, C.
	SensorOffset float64 `json:"sensor_offset,omitempty"`
}
