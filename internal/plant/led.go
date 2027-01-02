// SPDX-License-Identifier: GPL-3.0-or-later

//go:build cgo

package plant

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/zeroflow/anduril-sil/internal/apperr"
)

// FullName is what people call the light: brand and name; the id where the file has no name.
func (l *Light) FullName() string {
	if l.Name == "" {
		return l.ID
	}
	return strings.TrimSpace(l.Brand + " " + l.Name)
}

// Label is what people call the LED: maker and type.
func (m *LED) Label() string { return m.Maker + " " + m.Type }

// Name is the label with what tells this file from others of the same type.
func (m *LED) Name() string { return strings.TrimSpace(m.Label() + " " + m.Variant) }

// FitsLED says why the LED does not go into the light; nil: it does.
func (l *Light) FitsLED(m *LED) error {
	why := ""
	places := fmt.Sprintf("%g V LEDs", l.LED.voltage())
	if l.LEDCount() == 1 {
		places = fmt.Sprintf("a %g V LED", l.LED.voltage())
	}
	switch {
	case len(m.OnlyFor) > 0 && !slices.Contains(m.OnlyFor, l.ID):
		why = fmt.Sprintf("the LED model %s (%s) holds values fitted to another light (%s); it does not go with the %s", m.ID, m.Label(), strings.Join(m.OnlyFor, ", "), l.FullName())
	case m.VoltageV != l.LED.voltage() && l.Driver == DriverLinearPWM:
		why = fmt.Sprintf("the %s is a %g V LED; the %s feeds %s straight from one cell", m.Name(), m.VoltageV, l.FullName(), places)
	case m.VoltageV != l.LED.voltage():
		why = fmt.Sprintf("the %s is a %g V LED; the board of the %s takes %s", m.Name(), m.VoltageV, l.FullName(), places)
	default:
		return nil
	}
	return apperr.Failed("led_incompatible", why, map[string]any{"led": m.ID, "light": l.ID, "led_voltage_v": m.VoltageV, "light_voltage_v": l.LED.voltage()})
}

// LEDs loads every LED model, sorted by id.
func (l Library) LEDs() ([]LED, error) {
	out := []LED{}
	for _, id := range l.ids(DirLEDs) {
		m, err := l.LED(id)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// LEDsFor are the LEDs to choose from for the light: its own one first, then those that fit. A model of the same
// type as the own one is left out unless it is the chosen one, so that each type is there once.
func (l *Light) LEDsFor(all []LED, chosen string) []LED {
	out := []LED{}
	own := ""
	for i := range all {
		if all[i].ID == l.LED.Model {
			own = all[i].Label()
			out = append(out, all[i])
		}
	}
	for i := range all {
		if m := &all[i]; m.ID != l.LED.Model && l.FitsLED(m) == nil && (m.Label() != own || m.ID == chosen) {
			out = append(out, *m)
		}
	}
	return out
}

// chooseLED is the light with the LED id and that LED. With the own LED (also for "") both are as in their files.
func (l Library) chooseLED(light Light, id string) (Light, LED, error) {
	if id == "" {
		id = light.LED.Model
	}
	m, err := l.LED(id)
	if err != nil {
		var ae *apperr.Error
		if all, lerr := l.LEDs(); errors.As(err, &ae) && ae.Code == "unknown_model" && lerr == nil {
			fit, named := []string{}, []string{}
			for _, x := range light.LEDsFor(all, "") {
				fit = append(fit, x.ID)
				named = append(named, x.ID+" ("+x.Label()+")")
			}
			err = apperr.Failed("unknown_model", fmt.Sprintf("unknown LED model %q; the %s takes: %s", id, light.FullName(), strings.Join(named, ", ")),
				map[string]any{"kind": "LED", "id": id, "candidates": fit})
		}
		return light, LED{}, err
	}
	if err := light.FitsLED(&m); err != nil {
		return light, LED{}, err
	}
	if id == light.LED.Model {
		return light, m, nil
	}
	return light.withLED(&m), light.behindOptic(m), nil
}

// withLED is the light without what holds for its own LED only. Driver, wiring and heat stay; they were fitted
// together with the own LED, so they are less certain now.
func (l Light) withLED(m *LED) Light {
	l.OutputFactor = nil // it corrects the file and the flux bin of the own LED
	l.LumensBasis = m.basis(l.optic())
	return l
}

// behindOptic is the LED with the light that leaves the front of this light. What stays inside is heat in the head.
func (l *Light) behindOptic(m LED) LED {
	if m.FluxAt != FluxAtLED {
		return m
	}
	lm := make([]float64, len(m.FluxLm))
	for i, v := range m.FluxLm {
		lm[i] = v * l.optic()
	}
	m.FluxLm = lm
	return m
}

func (l *Light) optic() float64 { return orElse(l.Optic, DefaultOptic) }

// DefaultOptic is the share of the light that optic, glass and bezel let out, where the light's file has no value:
// an estimate, as noted in the files of the measured lights.
const DefaultOptic = 0.80

// basis says what the lumens with this LED rest on.
func (m *LED) basis(optic float64) string {
	parts := []string{}
	for _, s := range m.Sources {
		parts = append(parts, fmt.Sprintf("%s %s to %g A", s.Kind, s.Document, s.ToA))
	}
	return fmt.Sprintf("%s: %s; less %.0f %% for optic and glass (estimate). This light was not measured with this LED", m.Name(), strings.Join(parts, ", then "), 100*(1-optic))
}

// DatasheetToA is the current up to which the table comes from the datasheet; 0: none does.
func (m *LED) DatasheetToA() float64 {
	to := 0.0
	for _, s := range m.Sources {
		if s.Kind == SourceDatasheet {
			to = s.ToA
		}
	}
	return to
}

// TestedToA is the highest current at which somebody measured the LED, the maker included.
func (m *LED) TestedToA() float64 {
	to := 0.0
	for _, s := range m.Sources {
		if s.Kind != SourceEstimate {
			to = s.ToA
		}
	}
	return to
}

// Ranges of a current, by what is known of the LED there.
const (
	RangeDatasheet = "datasheet"
	RangeTested    = "tested" // above the datasheet, or without one
	RangeBeyond    = "beyond" // the table goes on in a straight line
)

// slack is how far a current may be above a limit and still count as at it: no table is more exact.
const slack = 1.01

// OverRated reports whether the current a of one LED is above its rated one; nil: none is known.
func (m *LED) OverRated(a float64) *bool {
	if m.RatedA == nil {
		return nil
	}
	over := a > *m.RatedA*slack
	return &over
}

// Range is where the current a of one LED lies.
func (m *LED) Range(a float64) string {
	switch to := m.DatasheetToA(); {
	case to > 0 && a <= to*slack:
		return RangeDatasheet
	case a <= m.TestedToA()*slack:
		return RangeTested
	}
	return RangeBeyond
}

// Strings is the number of equal strings of LEDs on a boost driver, which share its current; 0 for a driver whose
// channels feed LEDs in parallel.
func (l *Light) Strings() int {
	if l.Driver == DriverLinearPWM {
		return 0
	}
	return l.LED.strings()
}

// PerLED is the largest mean current in A through one LED of the light, from the total and what each channel
// regulates to (ChannelCurrents). Where a channel feeds all LEDs, it is shared by all of them.
func (l *Light) PerLED(total float64, channels map[string]float64) float64 {
	n := l.LEDCount()
	if s := l.Strings(); s > 0 {
		return total / float64(s)
	}
	sum, all, own := 0.0, 0.0, 0.0
	for _, c := range l.Channels {
		sum += channels[c.Name]
	}
	if sum <= 0 {
		return total / float64(n)
	}
	for _, c := range l.Channels {
		if a := total * (channels[c.Name] / sum); c.LEDs == n {
			all += a / float64(n)
		} else {
			own = max(own, a/float64(c.LEDs))
		}
	}
	return all + own
}
