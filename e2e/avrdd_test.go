// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"encoding/xml"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// The avr32dd20 in the yasimavr backend (change p7-yasimavr-avr32dd20): test
// programs, and the D3AA's unmodified AVR image. Chapters and tables are those
// of the AVR32DD20/14, AVR16DD20/14 datasheet.

const d3avr = target + "@avr"

// forkDir is the fork's checkout, as bin/build-fw.sh finds it.
func forkDir(t *testing.T) string {
	t.Helper()
	if d := os.Getenv("ANDURIL_DIR"); d != "" {
		return d
	}
	b, err := os.ReadFile(filepath.Join(fwtest.RepoRoot(t), "anduril.lock"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^repo\s*=\s*(\S+)`).FindSubmatch(b)
	if m == nil {
		t.Fatal("anduril.lock has no repo line")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Replace(string(m[1]), "~", home, 1)
}

// ddResults returns the values that RESULT() of test.h wrote, by number - 1.
func ddResults(r run) (vs []int) {
	ts, _ := times(r, phaseReg(dd))
	for _, at := range ts {
		s := r.state(at)
		vs = append(vs, int(s["reg.tca0_split_hcmp0"])<<8|int(s["reg.tca0_split_lcmp0"]))
	}
	return vs
}

// The description of the chip against the device pack.
func TestDDDescription(t *testing.T) {
	dir := filepath.Dir(fwtest.Firmware(t, "yasimavr-test/"+dd+"dd-clock", false))
	b, err := os.ReadFile(filepath.Join(forkDir(t), "arch", "dfp", "avrdd", "atdf", "AVR32DD20.atdf"))
	if err != nil {
		t.Fatalf("the device pack (./make dfp in the fork's checkout): %v", err)
	}
	var atdf struct {
		Segments []struct {
			Name  string `xml:"name,attr"`
			Start string `xml:"start,attr"`
			Size  string `xml:"size,attr"`
			Page  string `xml:"pagesize,attr"`
		} `xml:"devices>device>address-spaces>address-space>memory-segment"`
		Instances []struct {
			Name   string `xml:"name,attr"`
			Groups []struct {
				Offset string `xml:"offset,attr"`
			} `xml:"register-group"`
		} `xml:"devices>device>peripherals>module>instance"`
		Interrupts []struct {
			Index  int    `xml:"index,attr"`
			Name   string `xml:"name,attr"`
			Module string `xml:"module-instance,attr"`
		} `xml:"devices>device>interrupts>interrupt"`
		Properties []struct {
			Name  string `xml:"name,attr"`
			Value string `xml:"value,attr"`
		} `xml:"devices>device>property-groups>property-group>property"`
		Pins []struct {
			Pad string `xml:"pad,attr"`
		} `xml:"pinouts>pinout>pin"`
	}
	if err := xml.Unmarshal(b, &atdf); err != nil {
		t.Fatal(err)
	}
	num := func(s string) int64 { n, _ := strconv.ParseInt(s, 0, 64); return n }
	want := map[string]string{}
	for _, s := range atdf.Segments {
		switch s.Name {
		case "EEPROM", "INTERNAL_SRAM", "MAPPED_PROGMEM":
			want["mem "+s.Name] = strconv.FormatInt(num(s.Start), 10) + " " + strconv.FormatInt(num(s.Size), 10)
		case "PROGMEM":
			want["page"] = strconv.FormatInt(num(s.Page), 10)
		}
	}
	for _, i := range atdf.Instances {
		if len(i.Groups) > 0 {
			want["per "+i.Name] = strconv.FormatInt(num(i.Groups[0].Offset), 10)
		}
	}
	for _, i := range atdf.Interrupts {
		name := i.Name
		if i.Module != "" {
			name = i.Module + "_" + i.Name
		}
		want["int "+name] = strconv.Itoa(i.Index)
	}
	sig := ""
	for _, p := range atdf.Properties {
		if strings.HasPrefix(p.Name, "SIGNATURE") {
			sig += strconv.FormatInt(num(p.Value), 10) + " "
		}
	}
	want["signature"] = strings.TrimSpace(sig)
	for _, p := range atdf.Pins {
		if len(p.Pad) == 3 && p.Pad[0] == 'P' {
			want["pin "+p.Pad] = "1"
		}
	}

	script := filepath.Join(t.TempDir(), "describe.py")
	if err := os.WriteFile(script, []byte(`
from yasimavr.device_library.descriptors import DeviceDescriptor
d = DeviceDescriptor.create_from_model('avr32dd20')
for n, s in (('EEPROM', 'eeprom'), ('INTERNAL_SRAM', 'ram'), ('MAPPED_PROGMEM', 'flash')):
    a, b = d.mem.data_segments[s]
    print('mem %s=%d %d' % (n, a, b - a + 1))
print('page=%d' % d.mem.spaces['flash'].page_size)
print('signature=' + ' '.join(str(b) for b in d.device_signature))
for p in d.pins: print('pin %s=1' % p)
for n, p in d.peripherals.items():
    if n not in ('CPU', 'MISC'): print('per %s=%d' % (n, p.reg_base))
for i, v in enumerate(d.interrupt_map.vectors):
    if v not in ('RESET', 'RESERVED'): print('int %s=%d' % (v, i))
`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(filepath.Join(dir, "emulator", "bin", "python"), "-I", script).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	alias := map[string]string{ // the pack's names of vectors that yasimavr's classes name otherwise
		"int NMI": "int CRCSCAN_NMI", "int PORTA": "int PORTA_PORT", "int PORTC": "int PORTC_PORT",
		"int PORTD": "int PORTD_PORT", "int PORTF": "int PORTF_PORT", "int TCA0_OVF": "int TCA0_LUNF",
		"int TCA0_CMP0": "int TCA0_LCMP0", "int TCA0_CMP1": "int TCA0_LCMP1", "int TCA0_CMP2": "int TCA0_LCMP2",
		"int TCB0": "int TCB0_INT", "int TCB1": "int TCB1_INT", "int SPI0": "int SPI0_INT", "int AC0": "int AC0_AC",
		"int ZCD3": "int ZCD3_ZCD", "int NVMCTRL_EE": "int NVMCTRL_EEREADY",
	}
	n := map[string]int{}
	for _, l := range lines(strings.TrimSpace(string(out))) {
		k, v, _ := strings.Cut(l, "=")
		w, ok := want[k]
		if a := alias[k]; !ok && a != "" {
			w, ok = want[a]
		}
		if !ok || w != v {
			t.Errorf("%s is %s, the device pack says %q", k, v, w)
		}
		n[k[:3]]++
	}
	if n["int"] != 34 || n["per"] < 15 || n["mem"] != 3 || n["pin"] != 17 || n["sig"] != 1 {
		t.Errorf("compared %v", n)
	}
}

// "Clock selection" (12.3, 12.5).
func TestDDClock(t *testing.T) {
	ts, _ := times(xtProgram(t, dd+"dd-clock", 100, scenario.Options{}), "reg.porta_out")
	if len(ts) != 8 {
		t.Fatalf("PORTA changes at %v us, want 8", ts)
	}
	near(t, "12000 cycles after reset", ts[1]-ts[0], 3000, 2)
	near(t, "12000 cycles at 12 MHz", ts[3]-ts[2], 1000, 2)
	near(t, "12000 cycles at 12 MHz / 4", ts[5]-ts[4], 4000, 2)
	near(t, "120 cycles at 32.768 kHz", ts[7]-ts[6], 3662, 130)
}

// "Voltage measurement rate", "Temperature measurement rate", "Standby"
// (33.3.3.4): CPU cycles at 12 MHz.
func TestDDADC(t *testing.T) {
	r := xtProgram(t, dd+"dd-adc", 2000, scenario.Options{})
	at := phases(r, dd)
	ticks, _ := times(r, "reg.porta_out")
	if len(at) != 9 {
		t.Fatalf("phases %v, want 9", at)
	}
	for _, c := range []struct {
		phase  int
		name   string
		cycles float64 // 0: no result
	}{
		{1, "16 samples", 16 * (15.5*4 + 2)},
		{2, "sample length 32", 16 * (47.5*4 + 2)},
		{3, "sample delay 5", 16 * (20.5*4 + 2)},
		{4, "standby with RUNSTDBY", 1024},
		{5, "standby", 0},
		{6, "power-down", 0},
	} {
		in := between(ticks, at[c.phase]+1*ms, at[c.phase+1])
		if c.cycles == 0 {
			if len(in) > 9 {
				t.Errorf("%s: %d results, want at most one per wake-up", c.name, len(in))
			}
			continue
		}
		if len(in) < 100 {
			t.Errorf("%s: %d results", c.name, len(in))
			continue
		}
		got := float64(in[len(in)-1]-in[0]) / float64(len(in)-1) * 12
		t.Logf("%s: a result every %.2f CPU cycles, datasheet %.0f", c.name, got, c.cycles)
		if math.Abs(got-c.cycles) > 2 {
			t.Errorf("%s: a result every %.2f CPU cycles, want %.0f within 2", c.name, got, c.cycles)
		}
	}
	// a single conversion: 2 cycles to start, one sample, and up to 16 to write STCONV and see the flag
	for p, want := range map[int]int{7: 2 + 32*4 + 64, 8: 2 + 64, 9: 2 + 64} {
		s := r.state(at[p])
		got := int(s["reg.tca0_split_hcmp0"])<<8 | int(s["reg.tca0_split_lcmp0"])
		t.Logf("phase %d: %d cycles, datasheet %d", p, got, want)
		if got < want || got > want+16 {
			t.Errorf("phase %d: the first result after %d cycles, want %d to %d", p, got, want, want+16)
		}
	}
}

// "Result formats" (table 33-1), the DAC (34.3) and both references (21.5).
func TestDDAnalog(t *testing.T) {
	r := xtProgram(t, dd+"dd-analog", 20, scenario.Options{})
	got := ddResults(r)
	want := []struct {
		name string
		v    int
	}{
		{"half, 1 sample", 0x0800}, {"half, 16 samples", 0x8000}, {"half, 1 sample left-adjusted", 0x8000},
		{"half, 16 samples left-adjusted", 0x8000}, {"DAC 1/1024", 4}, {"DAC 1023/1024", 4092},
		{"DAC 1023/1024 of 1.024 V", 2046}, {"above the reference", 0x0fff}, {"above, 16 samples", 0xfff0},
	}
	if len(got) != len(want) {
		t.Fatalf("%d results %x, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		if got[i] != w.v {
			t.Errorf("%s: 0x%04x, want 0x%04x", w.name, got[i], w.v)
		}
	}
	// each value of the 16-bit register once
	if _, vs := times(r, "reg.dac0_data"); len(vs) != 3 || vs[0] != 512<<6 || vs[1] != 1<<6 || vs[2] != 1023<<6 {
		t.Errorf("reg.dac0_data %v, want 32768, 64, 65472", vs)
	}
}

// "Write time", "Load during a write" (11.3.2, table 38-8), and the EEPROM file.
func TestDDEEPROM(t *testing.T) {
	ee := filepath.Join(t.TempDir(), "ee")
	r := xtProgram(t, dd+"dd-eeprom", 400, scenario.Options{EEPROM: ee})
	at := phases(r, dd)
	if len(at) != 7 {
		t.Fatalf("phases %v, want 7 (3 is missing if a byte does not read back)", at)
	}
	near(t, "10 bytes written", at[2]-at[1], 100700, 200)
	near(t, "load during a write", at[5]-at[4], 10070, 20)
	irq, _ := times(r, "reg.porta_out")
	// the periodic interrupt is due 5.6 ms after the write began
	if in := between(irq, at[4], at[5]+1); len(in) != 1 || at[5]-in[0] > 5 {
		t.Errorf("the interrupt runs at %v us, want once and right before %d", in, at[5])
	}
	vs := ddResults(r)
	if vs[5] != 0x3c&0x0f || vs[6] != 0xff {
		t.Errorf("a write without erase gives 0x%02x, an erase 0x%02x; want 0x0c and 0xff", vs[5], vs[6])
	}
	b, err := os.ReadFile(ee)
	if err != nil || len(b) != 256 || b[20] != 1 || b[29] != 10 || b[40] != 0xff || b[19] != 0xff {
		t.Errorf("EEPROM file %v, %v", b, err)
	}
}

// "Features that are not modelled end the run".
func TestDDRefuses(t *testing.T) {
	fw := fwtest.Firmware(t, "yasimavr-test/"+dd+"dd-refuse", false)
	for n, c := range []struct{ what, msg string }{
		{"USART0", "0806"},
		{"a read of AC0", "0687"},
		{"differential conversion", "ADC.CTRLA"},
		{"an external clock", "CLKCTRL.MCLKCTRLA"},
		{"the PLL", "CLKCTRL.PLLCTRLA"},
		{"flash page erase", "NVMCTRL.CTRLA"},
		{"erase of 8 EEPROM bytes", "NVMCTRL.CTRLA"},
		{"EEPROM store without a command", "NVMCTRL.CTRLA"},
		{"no unlock", "CLKCTRL.OSCHFCTRLA"},
		{"unlock 5 instructions before", "CLKCTRL.OSCHFCTRLA"},
		{"unlock 4 instructions before", ""},
		{"the key of the I/O registers for NVMCTRL.CTRLA", "NVMCTRL.CTRLA"},
		{"reserved reference", "VREF.ADC0REF"},
		{"reserved ADC prescaler", "ADC.CTRLC"},
		{"window comparator", "ADC.CTRLE"},
		{"ADC input without a model", "ADC.MUXPOS"},
		{"reserved frequency", "CLKCTRL.OSCHFCTRLA"},
	} {
		ee := filepath.Join(t.TempDir(), "ee")
		if err := os.WriteFile(ee, []byte{byte(n)}, 0o644); err != nil {
			t.Fatal(err)
		}
		sc := &scenario.Scenario{Initial: []scenario.Input{{Ch: "button", V: 0}}, EndMs: 20}
		r := exe(t, fw, sc, scenario.Options{EEPROM: ee})
		went := len(phases(r, dd)) > 0
		if c.msg == "" {
			if !went || r.end.Reason == "crash" { // it ends in its last loop, with interrupts off
				t.Errorf("%s: end %+v, want no objection", c.what, r.end)
			}
			continue
		}
		if went || r.end.Reason != "crash" || r.end.Status != 6 || !strings.Contains(r.end.Stderr, c.msg) || !strings.Contains(r.end.Stderr, "pc 0x") {
			t.Errorf("%s: end %s, status %d, stderr %q; want a crash that names %s and the pc", c.what, r.end.Reason, r.end.Status, r.end.Stderr, c.msg)
		}
	}
}

// "Interrupt load of the D3AA": by the disassembly 84 cycles of code, 2 to
// store the program counter and 3 for the jmp in the vector table.
func TestD3AAInterruptCycles(t *testing.T) { interruptCycles(t, d3avr, 89) }

// "Same image for the D3AA".
func TestD3AAAVRImage(t *testing.T) { avrImage(t, target) }

// "D3AA in the emulator".
func TestD3AAAVRClick(t *testing.T) {
	avrClick(t, d3avr)
	refusesOptions(t, fwtest.Firmware(t, d3avr, false))
}
func TestD3AAAVREEPROM(t *testing.T) { avrEEPROM(t, d3avr) }
func TestD3AABackends(t *testing.T)  { backends(t, target) }

// "Both D3AA backends read the same".
func TestD3AAReadings(t *testing.T) {
	readings(t, target, "TCA0.SPLIT.CTRLD = 1; TCA0.SPLIT.LCMP0 = voltage; TCA0.SPLIT.HCMP0 = temperature;", func(s map[string]float64) (v, c float64) {
		return s["reg.tca0_split_lcmp0"], s["reg.tca0_split_hcmp0"]
	}, []float64{0.9, 1.2, 2.9, 3.3, 3.7, 4.2})
}
