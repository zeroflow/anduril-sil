// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/compare"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
	"github.com/zeroflow/anduril-sil/internal/suite"
)

// The attiny1634 in both emulators (change p8-yasimavr-attiny1634): the test
// programs of backend/attiny1634/test. Every value comes from the datasheet
// (Atmel-8303H) or the AVR instruction set manual (DS40002198), and each
// emulator is checked against it, never against the other one. Chapters are
// those of the datasheet.

// d4ks is the D4K's image in simavr.
const d4ks = d4k + "@simavr"

// inBoth runs f once per emulator; prog runs a test program there.
func inBoth(t *testing.T, f func(t *testing.T, prog func(name string, endMs int64, opt scenario.Options) run)) {
	for _, e := range []struct{ name, prefix string }{{"simavr", "test/"}, {"yasimavr", "yasimavr-test/attiny1634/"}} {
		t.Run(e.name, func(t *testing.T) {
			f(t, func(name string, endMs int64, opt scenario.Options) run {
				t.Helper()
				sc := &scenario.Scenario{Initial: []scenario.Input{{Ch: "button", V: 0}}, EndMs: endMs}
				opt.Args = append(opt.Args, "--raw-pwm")
				return exe(t, fwtest.Firmware(t, e.prefix+name, false), sc, opt)
			})
		})
	}
}

// classicFw is the test program for the emulator of an inBoth subtest.
func classicFw(t *testing.T, name string) string {
	if strings.HasSuffix(t.Name(), "/yasimavr") {
		return "yasimavr-test/attiny1634/" + name
	}
	return "test/" + name
}

// gap reports a wrong value. simavr has some that are known and left as they
// are (README, "simavr gaps"): there the test fails when the gap is gone.
func gap(t *testing.T, wrong bool, format string, args ...any) {
	t.Helper()
	switch simavr := strings.HasSuffix(t.Name(), "/simavr"); {
	case simavr && wrong:
		t.Logf("known gap: "+format, args...)
	case simavr:
		t.Errorf("simavr no longer has this gap, remove it from the list: "+format, args...)
	case wrong:
		t.Errorf(format, args...)
	}
}

// classicResults returns the values that RESULT() of test.h reported.
func classicResults(r run) (vs []int) {
	ts, _ := times(r, "reg.portc")
	for _, at := range ts {
		vs = append(vs, int(r.state(at)["reg.ocr1a"]))
	}
	return vs
}

// "Cycle counts", "Interrupt entry" (instruction set manual, column AVRe;
// 4.7.1): cycles.c.
func TestAVRCycles(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		vs := classicResults(prog("cycles", 20, scenario.Options{}))
		want := []struct {
			name   string
			cycles int
		}{
			{"push", 2}, {"pop", 2}, {"st X", 2}, {"st Z+", 2}, {"std Z+q", 2}, {"ld X", 2}, {"ldd Z+q", 2},
			{"sts", 2}, {"lds", 2}, {"sbi", 2}, {"cbi", 2}, {"rcall", 3}, {"call", 4}, {"icall", 3},
			{"ret", 4}, {"reti", 4}, {"lpm", 3},
		}
		if len(vs) != len(want)+2 {
			t.Fatalf("cycles.c: %d results %v, want %d", len(vs), vs, len(want)+2)
		}
		for i, w := range want {
			if got := vs[i+1] - vs[0]; got != w.cycles {
				t.Errorf("cycles.c: %s takes %d cycles, want %d", w.name, got, w.cycles)
			}
		}
		// in 1, sei 1, the instruction after it 1, interrupt entry 4, jmp 3
		if got := vs[len(vs)-1]; got != 10 {
			t.Errorf("cycles.c: the handler starts %d cycles after the timer read, want 10", got)
		}
	})
}

// "Conversion rate", first conversion (19.5, table 19-1): 25 ADC clocks after
// switching on, then 13. The start waits for the next edge of the ADC clock,
// and the loop sees the end up to 10 cycles later. For free running the text
// of 19.5 says 13 and table 19-1 says 14: both emulators use 13, and only a
// real chip can tell.
func TestAVRFirstConversion(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		vs := classicResults(prog("adc1", 20, scenario.Options{}))
		t.Logf("cycles %v", vs)
		for i, clocks := range []int{25, 13} {
			if len(vs) != 2 || vs[i] < (clocks-1)*128 || vs[i] > (clocks+1)*128+20 {
				t.Fatalf("adc1.c: conversions take %v CPU cycles, want 25 and 13 times 128, within one ADC clock", vs)
			}
		}
	})
}

// Timer 1 with the D4K's settings (12.8.4): 2 * ICR1 clocks per overflow.
func TestAVRPhaseCorrectPWM1(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		r := prog("pwm1", 100, scenario.Options{})
		overflowEvery(t, r, "pwm1.c")
	})
}

func overflowEvery(t *testing.T, r run, prog string) {
	t.Helper()
	ts, _ := times(r, "reg.porta")
	n := len(ts) - 1
	if n < 1000 {
		t.Fatalf("%s: %d overflows in 100 ms", prog, n)
	}
	if clk := float64(ts[n]-ts[1]) / float64(n-1) * 8; math.Abs(clk-510) > 0.1 {
		t.Errorf("%s: one overflow every %.2f timer clocks, want 510", prog, clk)
	}
}

// A write of 0 to TCNT0 in phase-correct PWM. OPEN: the datasheet calls BOTTOM
// the moment when the counter "becomes 0x00" (table 11-1) and sets TOV0 "each
// time the counter reaches BOTTOM" (11.7.4), but it names writes only for the
// compare match (11.5.2). Both emulators follow the wording (the user's
// decision), a flag with the next timer clock; nobody has measured it on a chip.
func TestAVRTCNT0Write(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		vs := classicResults(prog("tcnt0", 20, scenario.Options{}))
		if len(vs) != 9 {
			t.Fatalf("tcnt0.c: %d results %v, want 9", len(vs), vs)
		}
		for i, name := range []string{"0 while counting up", "0 while counting down", "100 while counting up"} {
			t.Logf("write of %s, at %d: TOV0 after %d clocks, the next one after %d more", name, vs[3*i], vs[3*i+1], vs[3*i+2])
			first := []int{16, 16, 510 - 100}[i] // the loop sees the flag up to 16 clocks late
			if d := vs[3*i+1] - first; d < -16 || d > 16 {
				t.Errorf("tcnt0.c: write of %s: TOV0 after %d clocks, want about %d", name, vs[3*i+1], first)
			}
			if d := vs[3*i+2] - 510; d < -8 || d > 8 {
				t.Errorf("tcnt0.c: write of %s: the next TOV0 after %d clocks, want 510", name, vs[3*i+2])
			}
		}
	})
}

// "Counter restarted": the same for TCNT1 with TOP in ICR1 (tables 12-1 and 12-5 mode 10, 12.8.4).
// OPEN in the same way: TOV1 is set "each time the counter reaches BOTTOM" (12.8.4),
// which does not name CPU writes. The 0273 writes there with its overflow interrupt on.
func TestAVRTCNT1Write(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		vs := classicResults(prog("tcnt1", 20, scenario.Options{}))
		if len(vs) != 9 {
			t.Fatalf("tcnt1.c: %d results %v, want 9", len(vs), vs)
		}
		for i, name := range []string{"0 while counting up", "0 while counting down", "100 while counting up"} {
			t.Logf("write of %s, at %d: TOV1 after %d clocks, the next one after %d more", name, vs[3*i], vs[3*i+1], vs[3*i+2])
			first := []int{16, 16, 510 - 100}[i] // as in TestAVRTCNT0Write
			if d := vs[3*i+1] - first; d < -16 || d > 16 {
				t.Errorf("tcnt1.c: write of %s: TOV1 after %d clocks, want about %d", name, vs[3*i+1], first)
			}
			if d := vs[3*i+2] - 510; d < -8 || d > 8 {
				t.Errorf("tcnt1.c: write of %s: the next TOV1 after %d clocks, want 510", name, vs[3*i+2])
			}
		}
	})
}

// "Awake tick", "Reset enable bit" (8.5.2, tables 8-2 and 8-3): wdt.c.
func TestAVRWatchdog(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		r := prog("wdt", 1000, scenario.Options{})
		ticks, _ := times(r, "reg.porta")
		both, _ := times(r, "reg.portc")
		if len(ticks) != 9 || len(both) != 1 {
			t.Fatalf("wdt.c: interrupts at %v us, phase 2 at %v us, want 9 interrupts", ticks, both)
		}
		for i := 1; i < 8; i++ {
			want := int64(16000)
			if i >= 5 {
				want = 128000
			}
			near(t, "wdt.c: watchdog period", ticks[i]-ticks[i-1], want, 20)
		}
		near(t, "wdt.c: interrupt with WDIE and WDE", ticks[8]-both[0], 16000, 20)
		if r.end.Reason != "reset" {
			t.Fatalf("wdt.c: end %+v, want a watchdog reset at the second time-out", r.end)
		}
		near(t, "wdt.c: reset with WDIE and WDE", r.end.T-both[0], 32000, 20)
	})
}

// The watchdog runs on its own oscillator (8.4), so its interrupts keep their
// 16 ms when the CPU clock changes in between.
func TestAVRTickAcrossClockChange(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		ts, _ := times(prog("clkwdt", 400, scenario.Options{}), "reg.porta")
		if len(ts) < 24 {
			t.Errorf("clkwdt.c: %d interrupts in 400 ms, want 24", len(ts))
		}
		for i := 2; i < len(ts); i++ {
			near(t, "clkwdt.c: interrupt after a clock change", ts[i]-ts[i-1], 16000, 20)
		}
	})
}

// Neither the watchdog (8.4) nor the ADC (19.5) loses time to the CPU: after 600
// periods of 16 ms with clock changes, and 1000 conversions of 1664 cycles, only
// the interrupt's own delay is left.
func TestAVRNoDrift(t *testing.T) {
	for _, c := range []struct {
		prog   string
		n      int
		period int64
		endMs  int64
	}{{"clkmany", 600, 16000, 10000}, {"adcrate", 10, 20800, 550}} {
		t.Run(c.prog, func(t *testing.T) {
			inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
				ts, _ := times(prog(c.prog, c.endMs, scenario.Options{}), "reg.porta")
				if len(ts) <= c.n {
					t.Fatalf("%s.c: %d interrupts", c.prog, len(ts))
				}
				took, want := ts[c.n]-ts[0], int64(c.n)*c.period
				if took < want-12 || took > want+12 {
					t.Errorf("%s.c: %d periods take %d us, want %d", c.prog, c.n, took, want)
				}
			})
		})
	}
}

// "Reference changed on the attiny1634" (19.13.1): adcref.c. One ADC clock is 16 us.
func TestAVRReferenceChange(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		ts, _ := times(prog("adcref", 10, scenario.Options{}), "reg.porta")
		if len(ts) < 30 {
			t.Fatalf("adcref.c: %d results", len(ts))
		}
		for i := 1; i < 30; i++ {
			// a change after result n takes effect in the conversion that ends with n + 2
			clocks := int64(13)
			switch i + 1 {
			case 12, 17, 22:
				clocks = 25
			}
			if d := (ts[i] - ts[i-1]) - clocks*16; d < -3 || d > 3 {
				t.Errorf("adcref.c: result %d comes %d us after the one before, want %d ADC clocks (%d us)", i+1, ts[i]-ts[i-1], clocks, clocks*16)
			}
		}
	})
}

// "Interrupt enabled with its flag set" (4.7): ovfflag.c.
func TestAVRPendingInterrupt(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		vs := classicResults(prog("ovfflag", 20, scenario.Options{}))
		if len(vs) != 4 {
			t.Fatalf("ovfflag.c: %d results %v, want 4", len(vs), vs)
		}
		if slices.Max(vs) > 40 {
			t.Errorf("ovfflag.c: the interrupt comes %v clocks after its enable bit, want at most 40", vs)
		}
	})
}

// "Write brings an interrupt forward": timerq.c.
func TestAVRTimerQueue(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		vs := classicResults(prog("timerq", 400, scenario.Options{}))
		if len(vs) != 20 {
			t.Fatalf("timerq.c: %d results %v, want 20", len(vs), vs)
		}
		if slices.Max(vs) > 30 {
			t.Errorf("timerq.c: the overflow interrupt comes %v clocks after the write, want at most 30", vs)
		}
	})
}

// "Pull-up register" (10.2.1 to 10.2.4): port.c.
func TestAVRPort(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		vs := classicResults(prog("port", 10, scenario.Options{}))
		if want := []int{1, 1, 0, 1, 0}; len(vs) != 5 || vs[0] != 1 || !slices.Equal(vs[2:], want[2:]) {
			t.Fatalf("port.c: switch, pull-up, low, toggled, toggled again: %v, want %v", vs, want)
		}
		gap(t, vs[1] != 1, "port.c: a pin with a pull-up that nothing drives reads %d", vs[1])
	})
}

// Wake-up from power-down by the switch, and the group's enable bit (7.1.3, 9.3.2).
func TestAVRPinChangeWake(t *testing.T) {
	inBoth(t, func(t *testing.T, _ func(string, int64, scenario.Options) run) {
		r := exe(t, fwtest.Firmware(t, classicFw(t, "wake"), false), presses(300, 20, 20, 60, 50, 50), scenario.Options{})
		on, _ := times(r, "reg.portc")
		ts, vs := times(r, "reg.portb")
		if len(on) != 1 || len(ts) != 4 || vs[1] != 9 || vs[3] != 0 {
			t.Fatalf("wake.c: GIMSK set at %v us, PORTB %v at %v us, want an interrupt and a wake-up at each of two changes after it; end %+v", on, vs, ts, r.end)
		}
		near(t, "wake.c: 5 watchdog periods", on[0], 80000, 50)
		near(t, "wake.c: press", ts[0], 100000, 20)
		near(t, "wake.c: release", ts[2], 150000, 20)
		// 7.1: the interrupt routine runs before the instruction after SLEEP
		gap(t, vs[0] != 1 || vs[2] != 8, "wake.c: the instruction after SLEEP runs before the interrupt: PORTB %v", vs)
	})
}

// A change while the interrupt is off leaves its flag set (9.3.3).
func TestAVRPinChangeFlag(t *testing.T) {
	inBoth(t, func(t *testing.T, _ func(string, int64, scenario.Options) run) {
		r := exe(t, fwtest.Firmware(t, classicFw(t, "flag"), false), presses(100, 20, 60), scenario.Options{})
		on, _ := times(r, "reg.portc")
		ts, _ := times(r, "reg.portb")
		if len(on) != 1 || len(ts) == 0 {
			t.Fatalf("GIMSK set at %v us, interrupts at %v us", on, ts)
		}
		if len(ts) == 1 || ts[0]-on[0] > 10 {
			t.Errorf("flag.c: a press while the interrupt is off gives no interrupt when it is enabled (at %v us)", ts)
		}
	})
}

// "EEPROM write" (5.3.1, table 5-1): 3.4 ms for erase and write, 1.8 ms for
// one of the two; and the file.
func TestAVREEPROM(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		ee := filepath.Join(t.TempDir(), "ee")
		vs := classicResults(prog("eeprom", 60, scenario.Options{EEPROM: ee}))
		want := []struct {
			name string
			us   int64
			v    int
		}{{"erase and write", 3400, 0x3c}, {"write only", 1800, 0x0c}, {"erase only", 1800, 0xff}, {"last byte", 3400, 0x5a}}
		if len(vs) != 2*len(want) {
			t.Fatalf("eeprom.c: results %v, want %d", vs, 2*len(want))
		}
		b, err := os.ReadFile(ee)
		if vs[1] != 0x3c || vs[7] != 0x5a || err != nil || len(b) != 256 || b[255] != 0x5a {
			t.Errorf("eeprom.c: read back 0x%02x and 0x%02x, want 0x3c and 0x5a; file %v, %v", vs[1], vs[7], b, err)
		}
		for i, w := range want {
			d := int64(vs[2*i]) - w.us
			if d < -20 || d > 20 {
				t.Errorf("eeprom.c: %s: busy for %d us, want %d", w.name, vs[2*i], w.us)
			}
			if vs[2*i+1] != w.v {
				t.Errorf("eeprom.c: %s: 0x%02x reads back, want 0x%02x", w.name, vs[2*i+1], w.v)
			}
		}
	})
}

// "Chip description": memories, signature, pins, vectors and every register
// of the model against avr-libc's iotn1634.h.
func TestAVRDescription(t *testing.T) {
	chipDescription(t, d4k, "attiny1634", 27+18+3+60, nil, "iotn1634.h")
}

// other: names of the model that the headers do not have, with the header's
func chipDescription(t *testing.T, light, mcu string, atLeast int, other map[string]string, headers ...string) {
	dir := filepath.Dir(fwtest.Firmware(t, light, false))
	var b []byte
	for _, h := range headers {
		part, err := os.ReadFile(filepath.Join(dir, "avr", h))
		if err != nil {
			t.Fatal(err)
		}
		b = append(b, part...)
	}
	num := func(s string) int64 { n, _ := strconv.ParseInt(strings.Trim(s, "()"), 0, 64); return n }
	want := map[string]int64{}
	define := regexp.MustCompile(`(?m)^#define\s+(\w+)\s+(?:_SFR_(IO|MEM)(?:8|16) ?\()?(\(?0x[0-9A-Fa-f]+|\(?[0-9]+)\)?`)
	for _, m := range define.FindAllStringSubmatch(string(b), -1) {
		v := num(m[3])
		if m[2] == "MEM" {
			v -= 0x20 // counted from I/O register 0
		}
		want[m[1]] = v
	}
	script := filepath.Join(t.TempDir(), "describe.py")
	if err := os.WriteFile(script, []byte(`
import re
from yasimavr.device_library.descriptors import DeviceDescriptor
d = DeviceDescriptor.create_from_model('`+mcu+`')
s = d.mem.data_segments
print('RAMSTART', s['ram'].start); print('RAMEND', s['ram'].end)
for i, b in enumerate(d.device_signature): print('SIGNATURE_%d' % i, b)
for p in d.pins: print(p, p[2])
for i, v in enumerate(d.interrupt_map.vectors[1:], 1): print(v + '_vect_num', i)
for n, p in d.peripherals.items():
    for r in p.class_descriptor.registers:
        c = r
        if n[:4] == 'PORT' and r != 'MCUCR': c = r + n[4]
        elif n[:2] == 'TC' and r not in ('TIMSK', 'TIFR'): c = re.sub('^(TCCR|TCNT|OCR|ICR)', r'\g<1>' + n[2], r)
        print(c, p.reg_address(r))
`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(filepath.Join(dir, "emulator", "bin", "python"), "-I", script).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	n := 0
	for _, l := range lines(strings.TrimSpace(string(out))) {
		k, v, _ := strings.Cut(l, " ")
		if o := other[k]; o != "" {
			k = o
		}
		w, ok := want[k]
		if len(k) == 3 && k[0] == 'P' {
			if w, ok = want["PORT"+k[1:]]; !ok { // the bit of the pin
				w, ok = want[k]
			}
		}
		if !ok && k == "SP" {
			w, ok = 0x3d, true // in common.h
		} else if !ok && (k == "SPL" || k == "SPH" || k == "SREG") {
			w, ok = map[string]int64{"SPL": 0x3d, "SPH": 0x3e, "SREG": 0x3f}[k], true
		}
		if !ok || w != num(v) {
			t.Errorf("%s is %s in the model, %d (%v) in %v", k, v, w, ok, headers)
		}
		n++
	}
	if n < atLeast {
		t.Errorf("compared %d values", n)
	}
}

// "Same readings in both emulators": equal voltages, temperatures within 1 C.
func TestD4KSameReadings(t *testing.T) {
	read := func(fw string) (volts, temps []float64) {
		for _, v := range []float64{2.9, 3.3, 3.7, 4.2} {
			sc := presses(4000, 0)
			sc.Initial[0].V = v
			volts = append(volts, exe(t, fw, sc, scenario.Options{}).state(4000 * ms)["dbg.voltage"])
		}
		sc := presses(40000, 1500, 60) // lit at a low level
		sc.Events = append(sc.Events, scenario.Event{TMs: 20000, Ch: "temp", V: 60})
		r := exe(t, fw, sc, scenario.Options{})
		return volts, []float64{r.state(20000 * ms)["dbg.temperature"], r.state(40000 * ms)["dbg.temperature"]}
	}
	va, ta := read(fwtest.Firmware(t, d4ks, false))
	vb, tb := read(fwtest.Firmware(t, d4k, false))
	t.Logf("simavr %v %v, yasimavr %v %v", va, ta, vb, tb)
	if !slices.Equal(va, vb) || slices.Contains(va, 0) {
		t.Errorf("dbg.voltage %v in simavr, %v in yasimavr", va, vb)
	}
	for i := range ta {
		if math.Abs(ta[i]-tb[i]) > 1 {
			t.Errorf("dbg.temperature %v in simavr, %v in yasimavr", ta, tb)
		}
	}
}

// backend-comparison "D4K on the lock commit", and that the comparison finds a
// change on one side: the 16-bit canary, and an ADC interrupt that takes 200
// cycles longer. What it finds in the emulators themselves is in the README
// ("Comparing the two emulators of the D4K").
func TestD4KCompare(t *testing.T) { emulatorsCompare(t, d4k, 12) }

func emulatorsCompare(t *testing.T, light string, scenarios int) {
	root := fwtest.RepoRoot(t)
	sides := []string{"yasimavr", "simavr"}
	s, err := suite.Load(root, light, "yasimavr", sides)
	if err != nil {
		t.Fatal(err)
	}
	plain := map[string]string{"yasimavr": fwtest.Firmware(t, light, false), "simavr": fwtest.Firmware(t, light+"@simavr", false)}
	run := func(yasimavr, only string) *compare.Report {
		r, err := compare.Run(context.Background(), s, t.TempDir(), compare.Options{Backends: [2]string{"yasimavr", "simavr"},
			Firmware: map[string]string{"simavr": plain["simavr"], "yasimavr": yasimavr}, Library: plant.Library{Root: root}, Only: only})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := run(plain["yasimavr"], ""); len(r.Failures()) > 0 || len(r.Scenarios) != scenarios || len(s.Manifest.Compare.Differences) > 0 {
		t.Errorf("the lock commit fails the comparison:\n%s", compare.Summary(r))
	}

	patched := func(patch string) string {
		bin, se, err := buildFW(t, light, "--backend", "yasimavr", "--patch", patch)
		if err != nil {
			t.Fatalf("%v: %s", err, se)
		}
		return bin
	}
	slow := filepath.Join(t.TempDir(), "slow.patch")
	if err := os.WriteFile(slow, []byte("--- a/fsm/adc.c\n+++ b/fsm/adc.c\n@@ -42,1 +42,2 @@\n-ISR(ADC_vect) {\n+ISR(ADC_vect) {\n+    __builtin_avr_delay_cycles(200);\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	slowFw := patched(slow)
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(slowFw)) })
	for _, c := range []struct{ what, fw, scen string }{
		{"with the canary", patched(filepath.Join(root, "suite", "patches", "int16-canary.patch")), "ramp-stepped"},
		{"with a longer ADC interrupt", slowFw, "battcheck-3c"},
	} {
		r := run(c.fw, c.scen)
		if len(r.Failures()) == 0 {
			t.Errorf("%s %s passes the comparison", c.scen, c.what)
			continue
		}
		t.Logf("%s %s: %s", c.scen, c.what, r.Scenarios[0].Differences[0].Msg)
	}
}

// "Unmodelled features of the attiny1634": yasimavr only.
func TestAVRRefuses(t *testing.T) {
	fw := fwtest.Firmware(t, "yasimavr-test/attiny1634/refuse", false)
	refusals(t, fw, "reg.portc", []refusal{
		// I/O addresses, as the datasheet's register summary counts them
		{"USART1", "address: 0058"}, {"USART0", "address: 0020"}, {"TWI", "address: 005f"}, {"USI", "address: 002a"},
		{"CLKPR without unlock", "CLKPR"},
		{"CLKPR 5 instructions after the unlock", "CLKPR"},
		{"CLKPR 4 instructions after the unlock", ""},
		{"another clock source", "address: 0032"}, {"oscillator calibration", "address: 0043"},
		{"prescaler hold", "address: 0047"}, {"power reduction", "address: 0034"},
		{"self-programming", "SPMCSR"}, {"external clock of timer 0", "TCCR0B"}, {"external clock of timer 1", "TCCR1B"},
	})
}

type refusal struct{ what, msg string }

// refusals starts fw once per case, chosen by EEPROM byte 0; mark changes if
// the program ran on.
func refusals(t *testing.T, fw, mark string, cases []refusal) {
	for n, c := range cases {
		ee := filepath.Join(t.TempDir(), "ee")
		if err := os.WriteFile(ee, []byte{byte(n)}, 0o644); err != nil {
			t.Fatal(err)
		}
		sc := &scenario.Scenario{Initial: []scenario.Input{{Ch: "button", V: 0}}, EndMs: 20}
		r := exe(t, fw, sc, scenario.Options{EEPROM: ee})
		went := len(series(r.lines, mark)) > 0
		if c.msg == "" {
			if !went || r.end.Reason == "crash" {
				t.Errorf("%s: end %+v, want no objection", c.what, r.end)
			}
			continue
		}
		if went || r.end.Reason != "crash" || r.end.Status != 6 || !strings.Contains(r.end.Stderr, c.msg) || !strings.Contains(r.end.Stderr, "pc 0x") {
			t.Errorf("%s: end %s, status %d, stderr %q; want a crash that names %s and the pc", c.what, r.end.Reason, r.end.Status, r.end.Stderr, c.msg)
		}
	}
}
