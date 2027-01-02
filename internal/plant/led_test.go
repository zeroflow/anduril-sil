// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

const general519A = "nichia-519a-5000k-r9080"

func TestLEDFileErrors(t *testing.T) {
	for _, c := range []struct{ old, new, param string }{
		{`maker = "Test"`, ``, "maker"},
		{`type = "T"`, ``, "type"},
		{`voltage_v = 3`, ``, "voltage_v"},
		{`voltage_v = 3`, `voltage_v = 9`, "voltage_v"},
		{`flux_at = "led"`, ``, "flux_at"},
		{`flux_at = "led"`, `flux_at = "front"`, "only_for"},
		{`rated_a = 1.5`, `rated_a = 0`, "rated_a"},
		{`kind = "test"`, `kind = "rumour"`, "sources[1].kind"},
		{`document = "T"`, ``, "sources[1].document"},
		{`url = "https://example.com/t"`, ``, "sources[1].url"},
		{`kind = "datasheet"`, "kind = \"datasheet\"\ndestroyed = true", "sources[0].destroyed"},
		{"from_a = 1.0", "from_a = 1.2", "sources[1].from_a"},
		{"to_a = 2.0", "to_a = 1.8", "sources"},
		{"to_a = 2.0", "to_a = 1.0", "sources[1].to_a"},
		{`kind = "datasheet"`, `kind = "test"`, "rated_from"},
	} {
		if strings.Count(testLED, c.old) != 1 {
			t.Fatalf("%q is not in the test LED exactly once", c.old)
		}
		_, err := testRepo(t, map[string]string{"plant/leds/test-led.toml": strings.Replace(testLED, c.old, c.new, 1)}).LED("test-led")
		if code(err) != "invalid_model" || apperr.AsError(err).Detail["param"] != c.param {
			t.Errorf("%q instead of %q: %v, want an error at %s", c.new, c.old, err, c.param)
		}
	}
	if _, err := testRepo(t, map[string]string{"plant/leds/test-led.toml": strings.Split(testLED, "[[sources]]")[0]}).LED("test-led"); code(err) != "invalid_model" {
		t.Errorf("no sources: %v", err)
	}
}

func TestLightLEDErrors(t *testing.T) {
	for _, c := range []struct{ old, new, param string }{
		{"series = 3", "series = 3\nvoltage_v = 5", "led.voltage_v"},
		{`source = "test"`, "source = \"test\"\noptic = 1.2", "optic"},
	} {
		_, _, err := testRepo(t, map[string]string{"plant/lights/test-light.toml": strings.Replace(testLight, c.old, c.new, 1)}).Light("test/light")
		if code(err) != "invalid_model" || apperr.AsError(err).Detail["param"] != c.param {
			t.Errorf("%q: %v, want an error at %s", c.new, err, c.param)
		}
	}
}

// Which LED goes into which light, over all of both; a light with places for 6 V LEDs takes those only.
func TestLEDFits(t *testing.T) {
	lib := Library{Root: fwtest.RepoRoot(t)}
	lights, err := lib.Lights()
	if err != nil {
		t.Fatal(err)
	}
	leds, err := lib.LEDs()
	if err != nil {
		t.Fatal(err)
	}
	for i := range lights {
		l := &lights[i]
		for _, v := range []float64{3, 6, 12} {
			other := *l
			other.LED.VoltageV = &v
			for j := range leds {
				m := &leds[j]
				want := m.VoltageV == v && (len(m.OnlyFor) == 0 || slices.Contains(m.OnlyFor, l.ID))
				err := other.FitsLED(m)
				if (err == nil) != want || (err != nil && code(err) != "led_incompatible") {
					t.Errorf("%s with places for %g V takes %s: %v, want %v", l.ID, v, m.ID, err, want)
				}
			}
		}
		// to choose from: the own one first, each type once, and the own one exists
		choice, types := l.LEDsFor(leds, ""), map[string]bool{}
		for _, m := range choice {
			if types[m.Type] {
				t.Errorf("%s offers the type %s twice", l.ID, m.Type)
			}
			types[m.Type] = true
		}
		if len(choice) < 6 || choice[0].ID != l.LED.Model {
			t.Errorf("%s offers %d LEDs, %+v", l.ID, len(choice), types)
		}
		// one of the same type is there when it is the chosen one
		if types["519A"] && choice[0].Type == "519A" {
			if got := l.LEDsFor(leds, general519A); len(got) != len(choice)+1 {
				t.Errorf("%s with the general 519A offers %d LEDs, want %d", l.ID, len(got), len(choice)+1)
			}
		}
	}
	six := LED{ID: "x6", Maker: "Big", Type: "One", VoltageV: 6}
	for target, want := range map[string]string{
		"hank/emisar-d1v2/nofet":       "the Big One is a 6 V LED; the Emisar D1 (linear) feeds a 3 V LED straight from one cell",
		"fireflies/lume-x1/attiny1616": "the Big One is a 6 V LED; the board of the FireFlies X4 Stellar takes 3 V LEDs",
	} {
		l, _, err := lib.Light(target)
		if err != nil {
			t.Fatal(err)
		}
		if err := l.FitsLED(&six); err == nil || apperr.AsError(err).Message != want {
			t.Errorf("%s: %v\nwant %s", target, err, want)
		}
	}
}

// The one 6 V LED is there for a light to come; every light here says why it does not take it.
func TestSixVoltLEDIsRefused(t *testing.T) {
	lib := Library{Root: fwtest.RepoRoot(t)}
	lights, err := lib.Lights()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lights {
		ch := full()
		ch.LED = "cree-xhp70-3-hi-6v"
		if _, _, err := lib.Resolve(l.Target, ch); code(err) != "led_incompatible" || !strings.Contains(err.Error(), "is a 6 V LED") {
			t.Errorf("%s: %v", l.ID, err)
		}
	}
	m, err := lib.LED("ffl351a-3700k")
	if err != nil || m.RatedA != nil || m.DatasheetToA() != 0 {
		t.Errorf("the FFL351A has no datasheet: rated %v, datasheet to %g A, %v", m.RatedA, m.DatasheetToA(), err)
	}
}

func TestChoosingAnLED(t *testing.T) {
	lib := Library{Root: fwtest.RepoRoot(t)}
	with := func(target, id string) (*Config, error) {
		ch := full()
		ch.LED = id
		cfg, _, err := lib.Resolve(target, ch)
		return cfg, err
	}
	if _, err := with("hank/emisar-d4v2", "nope"); code(err) != "unknown_model" || !strings.Contains(err.Error(), general519A) || strings.Contains(err.Error(), "sm503") {
		t.Errorf("an unknown LED: %v; want the ones that fit named", err)
	}
	if _, err := with("hank/emisar-d4v2", "nichia-519a-sm503"); code(err) != "led_incompatible" {
		t.Errorf("an LED model fitted to another light: %v", err)
	}
	bare, err := lib.LED(general519A)
	if err != nil {
		t.Fatal(err)
	}
	own, err := with("hank/emisar-d4v2", "")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := with("hank/emisar-d4v2", general519A)
	if err != nil {
		t.Fatal(err)
	}
	if own.Light.OutputFactor == nil || cfg.Light.OutputFactor != nil {
		t.Error("the output factor belongs to the light with its own LED, and only to that")
	}
	if cfg.Light.LED.Model != own.LED.ID || cfg.Summary().LED != general519A || !strings.Contains(cfg.Light.LumensBasis, "Nichia STS-DA1-6102D to 2.4 A") || !strings.Contains(cfg.Light.LumensBasis, "was not measured with this LED") {
		t.Errorf("light %+v, basis %q", cfg.Light.LED, cfg.Light.LumensBasis)
	}
	for i := range bare.FluxLm {
		if cfg.LED.FluxLm[i] != bare.FluxLm[i]*DefaultOptic {
			t.Fatalf("point %d: %g lm of %g", i, cfg.LED.FluxLm[i], bare.FluxLm[i])
		}
	}
	// driver, wiring and heat stay
	a, b := own.Light, cfg.Light
	a.OutputFactor, a.LumensBasis, b.LumensBasis = nil, "", ""
	if x, y := lightWords(&a, &own.LED, a.Outputs()), lightWords(&b, &own.LED, b.Outputs()); !slices.Equal(x, y) {
		t.Error("more than the output factor differs")
	}
	// what the optic keeps is heat in the head, and the LED's voltage sets the current behind the FET
	turbo := map[string]float64{"reg.ddra": 255, "reg.ddrb": 255, "reg.ddrc": 255, "reg.porta": 255, "reg.portb": 255, "reg.portc": 255}
	for _, ch := range own.Light.Channels {
		turbo[ch.DutyCh] = ch.FullScale
		if ch.Enable.Level == 0 {
			t.Fatal("this test sets all pins high")
		}
	}
	current := func(c *Config) float64 {
		p := New(c)
		p.Boot()
		for ch, v := range turbo {
			p.Observe(0, ch, v)
		}
		_, debug := p.Step(10_000)
		for _, v := range debug {
			if v.Ch == ChILed {
				return v.V / 1000
			}
		}
		t.Fatal("no LED current")
		return 0
	}
	was, is := current(own), current(cfg)
	if was < 13 || is < was+1.5 || is > 20 {
		t.Errorf("turbo takes %g A with the own LED and %g A with the 519A, whose voltage is lower", was, is)
	}
	if over := cfg.LED.OverRated(is / 4); over == nil || !*over || cfg.LED.Range(is/4) != RangeTested {
		t.Errorf("%g A per LED: over the rated current %v, range %s", is/4, over, cfg.LED.Range(is/4))
	}
}

func TestLEDRanges(t *testing.T) {
	m, err := testRepo(t, nil).LED("test-led")
	if err != nil {
		t.Fatal(err)
	}
	for a, want := range map[float64]string{0: RangeDatasheet, 1: RangeDatasheet, 1.005: RangeDatasheet, 1.1: RangeTested, 2.01: RangeTested, 2.1: RangeBeyond} {
		if got := m.Range(a); got != want {
			t.Errorf("%g A is %s, want %s", a, got, want)
		}
	}
	if *m.OverRated(1.5) || !*m.OverRated(1.6) {
		t.Error("rated at 1.5 A")
	}
	m.RatedA = nil
	if m.OverRated(99) != nil {
		t.Error("over a rated current that is not known")
	}
	m.Sources[0].Kind = SourceTest
	if m.DatasheetToA() != 0 || m.Range(0) != RangeTested {
		t.Errorf("without a datasheet 0 A is %s", m.Range(0))
	}
}

func TestPerLED(t *testing.T) {
	lib := Library{Root: fwtest.RepoRoot(t)}
	light := func(target string) *Light {
		l, _, err := lib.Light(target)
		if err != nil {
			t.Fatal(err)
		}
		return &l
	}
	for _, c := range []struct {
		target   string
		total    float64
		channels map[string]float64
		want     float64
	}{
		{"fireflies/lume-x1/attiny1616", 5.5, map[string]float64{MainChannel: 5.5}, 2.75}, // 2S2P
		{"hank/noctigon-dm11/boost", 2, map[string]float64{MainChannel: 2}, 2},            // 4S
		{"hank/emisar-d4v2", 14, map[string]float64{"linear": 2, "fet": 20}, 3.5},         // both feed all four
		{"hank/emisar-d4k-3ch", 8, map[string]float64{"main2": 4, "led3": 2, "led4": 2}, 2},
		{"hank/emisar-d4k-3ch", 2, map[string]float64{"main2": 0, "led3": 2, "led4": 0}, 2}, // one LED carries it all
		{"hank/emisar-d4k-3ch", 0, map[string]float64{}, 0},
	} {
		if got := light(c.target).PerLED(c.total, c.channels); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s with %g A, %v: %g A per LED, want %g", c.target, c.total, c.channels, got, c.want)
		}
	}
}

// What people read: the maker first, from its own field, and the brand in front of each light.
func TestNames(t *testing.T) {
	lib := Library{Root: fwtest.RepoRoot(t)}
	leds, err := lib.LEDs()
	if err != nil {
		t.Fatal(err)
	}
	house := []string{}
	labels := map[string]string{}
	for i := range leds {
		m := &leds[i]
		labels[m.ID] = m.Label()
		if m.HouseBrand {
			house = append(house, m.ID)
		}
		if strings.Contains(m.Type+m.Variant, m.Maker) || !strings.HasPrefix(m.Name(), m.Maker+" "+m.Type) {
			t.Errorf("%s: maker %q, type %q, name %q", m.ID, m.Maker, m.Type, m.Name())
		}
	}
	for id, want := range map[string]string{"luminus-sft40-6500k": "Luminus SFT-40", "nichia-519a-sm503": "Nichia 519A", "osram-cslnm1": "ams Osram W1 (CSLNM1.TG)",
		"cree-xhp70-3-hi-6v": "Cree XHP70.3 HI", "ffl351a": "FireFlies FFL351A"} {
		if labels[id] != want {
			t.Errorf("%s is called %q, want %q", id, labels[id], want)
		}
	}
	if !slices.Equal(house, []string{"ffl351a", "ffl351a-3700k"}) {
		t.Errorf("house brands: %v", house)
	}
	lights, err := lib.Lights()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lights {
		if (l.Brand != "Emisar" && l.Brand != "FireFlies") || strings.Contains(l.Name, l.Brand) || l.FullName() != l.Brand+" "+l.Name {
			t.Errorf("%s: brand %q, name %q", l.ID, l.Brand, l.Name)
		}
	}
}
