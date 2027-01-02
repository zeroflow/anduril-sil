// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// Every light says what the web page needs: a name, its LEDs, its extra LED.
func TestLightsForDisplay(t *testing.T) {
	lights, err := Library{Root: fwtest.RepoRoot(t)}.Lights()
	if err != nil {
		t.Fatal(err)
	}
	type show struct {
		leds  int
		aux1  string
		place string
	}
	want := map[string]show{
		"emisar-d1v2-nofet":   {1, "button", "button"},
		"emisar-d3aa":         {3, "button", ""},
		"emisar-d4k-3ch":      {4, "button", ""},
		"emisar-d4s":          {4, "front", "none"},
		"emisar-d4v2":         {4, "button", ""},
		"noctigon-dm11-boost": {4, "button", ""},
		"x4-stellar":          {4, "button", ""},
	}
	if len(lights) != len(want) {
		t.Errorf("%d lights, want %d", len(lights), len(want))
	}
	for _, l := range lights {
		got := show{leds: l.LEDCount(), place: "none"}
		if l.Aux1 != nil {
			got.aux1 = l.Aux1.Place
		}
		if l.Aux != nil {
			got.place = l.Aux.Place
		}
		if l.Name == "" || got != want[l.ID] {
			t.Errorf("%s: name %q %+v, want %+v", l.ID, l.Name, got, want[l.ID])
		}
	}
}

func TestDisplayValidation(t *testing.T) {
	const aux1 = "\n[aux1]\nplace = \"front\"\npin = { ch = \"reg.ddrb\", out = \"reg.portb\", pull = \"reg.portb\", bit = 4 }\n"
	const pwm = "\n[aux_pwm]\nrun_ch = \"a\"\nr_ch = \"b\"\ng_ch = \"c\"\nb_ch = \"d\"\nfull_scale = 255\n"
	load := func(add string) error {
		_, _, err := testRepo(t, map[string]string{"plant/lights/test-light.toml": testLight + add}).Light("test/light")
		return err
	}
	for _, ok := range []string{aux1, pwm} {
		if err := load(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for add, param := range map[string]string{
		strings.Replace(aux1, "front", "back", 1):                        "aux1.place",
		strings.Replace(aux1, `pull = "reg.portb"`, `pull = "reg.x"`, 1): "aux1.pin.pull",
		strings.Replace(aux1, "bit = 4", "bit = 9", 1):                   "aux1.pin.bit",
		strings.Replace(pwm, "255", "0", 1):                              "aux_pwm.full_scale",
		strings.Replace(pwm, `run_ch = "a"`, "", 1):                      "aux_pwm.run_ch",
	} {
		if err := load(add); code(err) != "invalid_model" || !strings.Contains(err.Error(), param) {
			t.Errorf("%s: %v, want invalid_model on %s", add, err, param)
		}
	}
}

// The attiny85 sets a pull-up with the output bit of an input (arch/attiny85.c).
func TestAuxLevelWithoutPullRegister(t *testing.T) {
	p := AuxPin{Ch: "reg.ddrb", Out: "reg.portb", Pull: "reg.portb", Bit: 4}
	for _, c := range []struct {
		ddr, port float64
		want      int
	}{{0, 0, AuxOff}, {0, 16, AuxLow}, {16, 16, AuxHigh}, {16, 0, AuxOff}} {
		if got := p.Level(map[string]float64{"reg.ddrb": c.ddr, "reg.portb": c.port}); got != c.want {
			t.Errorf("%+v: level %d", c, got)
		}
	}
}

func TestAuxPWMDuties(t *testing.T) {
	p := &AuxPWM{RunCh: "run", RCh: "r", GCh: "g", BCh: "b", FullScale: 255}
	if _, ok := p.Duties(map[string]float64{"r": 255}); ok {
		t.Error("duties while the timer is off")
	}
	if got, ok := p.Duties(map[string]float64{"run": 1, "r": 255, "g": 51}); !ok || got != [3]float64{1, 0.2, 0} {
		t.Errorf("duties %v %v", got, ok)
	}
}

func TestChannelCurrents(t *testing.T) {
	l := &Light{Driver: DriverLinearPWM, Channels: []PWMChannel{
		{Name: "a", DutyCh: "da", FullScale: 100, MaxA: 2, Enable: Pin{Ch: "en", Bit: 0, Level: 1}},
		{Name: "b", DutyCh: "db", FullScale: 100, MaxA: 4, Enable: Pin{Ch: "en", Bit: 1, Level: 1}}}}
	got := ChannelCurrents(l, map[string]float64{"da": 50, "db": 50, "en": 1})
	if !reflect.DeepEqual(got, map[string]float64{"a": 1, "b": 0}) {
		t.Errorf("channel currents %v", got)
	}
}

// A new cell: its voltage and charge at once, the heat of the light as it was, and the
// configuration of the caller untouched.
func TestSetCell(t *testing.T) {
	lib := Library{Root: fwtest.RepoRoot(t)}
	cfg, _, err := lib.Resolve("hank/emisar-d1v2/nofet", Choice{SOC: 1, Ambient: 25})
	if err != nil {
		t.Fatal(err)
	}
	p := New(cfg)
	p.Boot()
	for ch, v := range map[string]float64{"reg.ocr1a": 255, "reg.icr1": 255, "reg.portb": 1} {
		p.Observe(0, ch, v)
	}
	p.Step(60_000_000)
	hot := p.Debug()
	if hot[ChTHead] < 40 || hot[ChSOC] >= 1 {
		t.Fatalf("after a minute at full power: %v", hot)
	}
	p.ResetOutputs(60_000_000)
	cell, err := lib.Cell(&cfg.Light, "sony-vtc6")
	if err != nil {
		t.Fatal(err)
	}
	p.SetCell(60_000_000, cell, 0.5)
	p.Step(60_000_000)
	now := p.Debug()
	if now[ChSOC] != 0.5 || now[ChPVBat] != Round(ChPVBat, cell.OCV(0.5)) || now[ChTHead] != hot[ChTHead] || now[ChLumens] != 0 {
		t.Errorf("after the swap: %v, want soc 0.5, %g V and a head of %g C", now, cell.OCV(0.5), hot[ChTHead])
	}
	if cfg.SOC != 1 {
		t.Error("SetCell changed the caller's configuration")
	}
	if _, err := lib.Cell(&cfg.Light, "nimh-aa"); code(err) != "battery_incompatible" {
		t.Errorf("an AA cell in a D1: %v", err)
	}
}

// What the lights say about the UI they start in and about the one light that was measured.
func TestMeasuredAndUI(t *testing.T) {
	lights, err := Library{Root: fwtest.RepoRoot(t)}.Lights()
	if err != nil {
		t.Fatal(err)
	}
	offsets := map[string]float64{"emisar-d1v2-nofet": -8.1, "emisar-d4v2": -5.1, "noctigon-dm11-boost": -6.5}
	for _, l := range lights {
		if l.SimpleUI == nil || *l.SimpleUI != (SimpleUI{EEPROM: 12, Default: true}) {
			t.Errorf("%s: simple_ui %+v", l.ID, l.SimpleUI)
		}
		want, measured := offsets[l.ID]
		if (l.Measured != nil) != measured || (measured && l.Measured.SensorOffset != want) {
			t.Errorf("%s: measured %+v, want %g", l.ID, l.Measured, want)
		}
	}
}

func TestSimpleUIActive(t *testing.T) {
	ui := SimpleUI{EEPROM: 3, Default: true}
	for _, c := range []struct {
		eeprom []byte
		want   bool
	}{
		{nil, true},
		{[]byte{0xff, 0xff, 0xff, 0xff}, true}, // blank
		{[]byte{0xa5, 0, 0}, true},             // cut short
		{[]byte{0xa5, 0, 0, 1}, true},
		{[]byte{0xa5, 9, 9, 0}, false},
	} {
		if got := ui.Active(c.eeprom); got != c.want {
			t.Errorf("% x: %v", c.eeprom, got)
		}
	}
}

// Every light says what its lumens rest on, three correct them, and the 0273 is shown as the D4v2
// that it is in.
func TestLumensBasis(t *testing.T) {
	lights, err := Library{Root: fwtest.RepoRoot(t)}.Lights()
	if err != nil {
		t.Fatal(err)
	}
	factors := map[string]float64{"emisar-d1v2-nofet": 1.08, "x4-stellar": 1.20, "emisar-d4v2": 0.92}
	for _, l := range lights {
		if l.LumensBasis == "" {
			t.Errorf("%s: no lumens_basis", l.ID)
		}
		want, has := factors[l.ID]
		if (l.OutputFactor != nil) != has || (has && *l.OutputFactor != want) {
			t.Errorf("%s: output_factor %v, want %g", l.ID, l.OutputFactor, want)
		}
		if l.ID == "noctigon-dm11-boost" && l.FullName() != "Emisar D4v2 (boost)" {
			t.Errorf("the 0273 is called %q", l.Name)
		}
	}
}

// The output factor scales the reported lumens and nothing else: every input of the firmware and
// every other debug value is the same with and without it, through heating up and cooling down.
func TestOutputFactor(t *testing.T) {
	for target, level := range map[string]map[string]float64{
		"hank/emisar-d1v2/nofet": {"reg.portb": 1, "reg.icr1": 255, "reg.ocr1a": 255},
		"hank/emisar-d4v2":       {"reg.icr1": 255, "reg.ocr1a": 255, "reg.ocr1b": 255, "reg.ddrb": 1 << 3, "reg.ddra": 1 << 6},
		x4Target:                 x4Regs(150, 255, "V25"),
	} {
		t.Run(target, func(t *testing.T) {
			cfg, found, err := Library{Root: fwtest.RepoRoot(t)}.Resolve(target, Choice{SOC: 1, Ambient: 25, SensorOffset: -3})
			if err != nil || !found {
				t.Fatal(found, err)
			}
			if cfg.Light.OutputFactor == nil {
				t.Fatal("no output factor")
			}
			f := *cfg.Light.OutputFactor
			plain := *cfg
			plain.Light.OutputFactor = nil
			with, without := New(cfg), New(&plain)
			lit := 0
			compare := func(at int64, a, b []Value) {
				t.Helper()
				va, vb := map[string]float64{}, map[string]float64{}
				for _, v := range a {
					va[v.Ch] = v.V
				}
				for _, v := range b {
					vb[v.Ch] = v.V
				}
				delete(va, ChLumens)
				delete(vb, ChLumens)
				if !reflect.DeepEqual(va, vb) {
					t.Fatalf("at %d: %v with the factor, %v without", at, va, vb)
				}
			}
			i1, d1 := with.Boot()
			i2, d2 := without.Boot()
			compare(0, i1, i2)
			compare(0, d1, d2)
			for at := int64(TickUs); at <= 120_000_000; at += TickUs {
				for ch, v := range level {
					switch at {
					case TickUs:
						with.Observe(at-1, ch, v)
						without.Observe(at-1, ch, v)
					case 90_000_000: // off
						with.Observe(at-1, ch, 0)
						without.Observe(at-1, ch, 0)
					}
				}
				i1, d1 = with.Step(at)
				i2, d2 = without.Step(at)
				compare(at, i1, i2)
				compare(at, d1, d2)
				a, b := with.Debug()[ChLumens], without.Debug()[ChLumens]
				if math.Abs(a-f*b) > 0.11 {
					t.Fatalf("at %d: %g lm, want %g times %g", at, a, f, b)
				}
				if b > 0 {
					lit++
				}
			}
			if lit < 8000 || with.Debug()[ChTHead] < 30 {
				t.Errorf("lit for %d ticks, head %g C: the light did not run", lit, with.Debug()[ChTHead])
			}
		})
	}
}

func TestOutputFactorRange(t *testing.T) {
	for v, ok := range map[string]bool{"0.5": true, "2": true, "0.4": false, "2.1": false, "nan": false} {
		light := strings.Replace(testLight, "schema = 1\n", "schema = 1\noutput_factor = "+v+"\n", 1)
		_, _, err := testRepo(t, map[string]string{"plant/lights/test-light.toml": light}).Light("test/light")
		if ok != (err == nil) || (!ok && (code(err) != "invalid_model" || !strings.Contains(err.Error(), "output_factor"))) {
			t.Errorf("output_factor = %s: %v", v, err)
		}
	}
}
