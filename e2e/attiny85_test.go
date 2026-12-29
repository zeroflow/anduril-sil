// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// The attiny85 in both emulators (change p8b-yasimavr-attiny85): the test
// programs of backend/attiny85/test. Every value comes from the datasheet
// (Atmel 2586Q), chapters are its own, and each emulator is checked against it,
// never against the other one. gap() marks what simavr is known to do wrong.

// on85 runs f once per emulator; prog runs a test program there.
func on85(t *testing.T, f func(t *testing.T, prog func(name string, sc *scenario.Scenario, opt scenario.Options) run)) {
	for _, e := range []struct{ name, prefix string }{{"simavr", "test/attiny85/"}, {"yasimavr", "yasimavr-test/attiny85/"}} {
		t.Run(e.name, func(t *testing.T) {
			f(t, func(name string, sc *scenario.Scenario, opt scenario.Options) run {
				t.Helper()
				return exe(t, fwtest.Firmware(t, e.prefix+name, false), sc, opt)
			})
		})
	}
}

// edges are the changes of one bit of a register after the start.
func edges(r run, ch string, n uint) (ts []int64, up []bool) {
	last := false
	for _, l := range series(r.lines, ch) {
		if b := bit(l.V, n); b != last {
			ts, up, last = append(ts, l.T), append(up, b), b
		}
	}
	return ts, up
}

// results85 are the values that RESULT() of test.h reported.
func results85(r run) (vs []int) {
	ts, _ := times(r, "dbg.voltage")
	for _, at := range ts {
		vs = append(vs, int(r.state(at + 10)["dbg.temperature"]))
	}
	return vs
}

// widths are the lengths of the pulses of a bit.
func widths(t *testing.T, r run, n uint) (ws []int64) {
	t.Helper()
	ts, _ := edges(r, "reg.portb", n)
	for i := 1; i < len(ts); i += 2 {
		ws = append(ws, ts[i]-ts[i-1])
	}
	return ws
}

// "Shorter period", "Period patch missing" (8.4.1, 8.5.2, tables 8-2 and 8-3).
func TestTiny85Watchdog(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		r := prog("wdt", presses(1000, 0), scenario.Options{})
		starts, _ := edges(r, "reg.portb", 2)
		ticks, _ := edges(r, "reg.portb", 4)
		if len(starts) != 5 || len(ticks) != 12 {
			t.Fatalf("wdt.c: phases at %v us, interrupts at %v us, want 5 and 12; end %+v", starts, ticks, r.end)
		}
		i := 0
		for n, p := range []struct {
			what   string
			ticks  int
			period int64
		}{{"period bits 0", 3, 16000}, {"longer, bits 3", 2, 128000}, {"shorter, bits 0", 3, 16000}, {"written without unlock", 3, 16000}, {"WDIE and WDE", 1, 16000}} {
			last := starts[n]
			for range p.ticks {
				near(t, "wdt.c: "+p.what, ticks[i]-last, p.period, 20)
				last = ticks[i]
				i++
			}
		}
		if r.end.Reason != "reset" {
			t.Fatalf("wdt.c: end %+v, want a watchdog reset at the second time-out", r.end)
		}
		near(t, "wdt.c: reset with WDIE and WDE", r.end.T-starts[4], 32000, 20)
	})
}

// The unlock write sets WDCE, for 4 cycles, and WDE (8.4.1.1, 8.5.2).
func TestTiny85WatchdogUnlock(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		vs := results85(prog("wde", presses(10, 0), scenario.Options{}))
		if want := []int{0x18, 0x08, 0}; !slices.Equal(vs, want) {
			t.Errorf("wde.c: WDTCR is %#x after the unlock write, 5 cycles later and after switching off, want %#x", vs, want)
		}
	})
}

// "Unlock write", and writes that must not count (6.5.2).
func TestTiny85Clock(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		opt, want := scenario.Options{}, []int64{1000, 4000, 2000, 2000, 2000, 2000}
		if filepath.Base(t.Name()) == "yasimavr" { // there a wrong write ends the run: TestTiny85Refuses
			opt.EEPROM, want = filepath.Join(t.TempDir(), "ee"), want[:4]
			if err := os.WriteFile(opt.EEPROM, []byte{0}, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		r := prog("clock", presses(30, 0), opt)
		ws := widths(t, r, 2)
		if len(ws) != len(want) {
			t.Fatalf("clock.c: delays %v us, want %v; end %+v", ws, want, r.end)
		}
		for i := range want {
			near(t, "clock.c: 8000 cycles", ws[i], want[i], 3)
		}
		if _, vs := times(r, "reg.clkpr"); !slices.Equal(vs, []float64{2, 1}) {
			t.Errorf("clock.c: reg.clkpr %v, want 2 and 1 only", vs)
		}
	})
}

// The watchdog has its own oscillator (8.4).
func TestTiny85TickAcrossClockChange(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		ts, _ := edges(prog("clkwdt", presses(400, 0), scenario.Options{}), "reg.portb", 4)
		if len(ts) < 24 {
			t.Errorf("clkwdt.c: %d interrupts in 400 ms, want 24", len(ts))
		}
		for i := 2; i < len(ts); i++ {
			near(t, "clkwdt.c: interrupt after a clock change", ts[i]-ts[i-1], 16000, 20)
		}
	})
}

// Neither the watchdog (6.2.4, 8.4) nor the ADC (17.5) loses time to the CPU:
// after 30 periods of 16 ms with clock changes, and 1000 conversions of 1664
// cycles, only the interrupt's own delay is left.
func TestTiny85NoDrift(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		for _, c := range []struct {
			prog   string
			n      int
			period int64
		}{{"clkmany", 30, 16000}, {"adcrate", 10, 20800}} {
			ts, _ := edges(prog(c.prog, presses(550, 0), scenario.Options{}), "reg.portb", 4)
			if len(ts) <= c.n {
				t.Fatalf("%s.c: %d interrupts", c.prog, len(ts))
			}
			near(t, c.prog+".c", ts[c.n]-ts[0], int64(c.n)*c.period, 12)
		}
	})
}

// "Conversion rate", "Reference changed", "Channel changed" (17.5, table 17-1,
// 17.13.1). One ADC clock is 16 us. Table 17-1 gives 13.5 clocks for auto
// triggered conversions, the text of 17.5 gives 13: both emulators use 13, and
// only a real chip can tell.
func TestTiny85ADC(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		r := prog("adc", presses(10, 0), scenario.Options{})
		on, _ := edges(r, "reg.portb", 2)
		ts, _ := edges(r, "reg.portb", 4)
		if len(on) != 1 || len(ts) < 30 {
			t.Fatalf("adc.c: started at %v us, results at %v us", on, ts)
		}
		near(t, "adc.c: first conversion", ts[0]-on[0], 25*16, 17)
		for i := 1; i < 30; i++ {
			// a change after result n takes effect in the conversion that ends with n + 2
			clocks := int64(13)
			switch i + 1 {
			case 12, 17, 22:
				clocks = 25
			}
			if d := (ts[i] - ts[i-1]) - clocks*16; d < -3 || d > 3 {
				t.Errorf("adc.c: result %d comes %d us after the one before, want %d ADC clocks (%d us)", i+1, ts[i]-ts[i-1], clocks, clocks*16)
			}
		}
	})
}

// Codes: 1.1 V * 1024 / VCC with VCC 0.20 V below the battery, and one step
// per kelvin (17.11.1, 17.12).
func TestTiny85ADCValues(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		for _, c := range []struct {
			vbat, temp float64
			want       []int
		}{{3.7, 25, []int{321, 321, 298, 298}}, {3.2, 60, []int{375, 375, 333, 333}}, {4.2, -10, []int{281, 281, 263, 263}}} {
			sc := presses(20, 0)
			sc.Initial[0].V, sc.Initial[1].V = c.vbat, c.temp
			if vs := results85(prog("adcval", sc, scenario.Options{})); !slices.Equal(vs, c.want) {
				t.Errorf("adcval.c at %v V and %v C: codes %v, want %v", c.vbat, c.temp, vs, c.want)
			}
		}
	})
}

// "Upper half of the EEPROM" (5.3, table 5-1, 5.5.1).
func TestTiny85EEPROM(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		ee := filepath.Join(t.TempDir(), "ee")
		b := slices.Repeat([]byte{0xff}, 512)
		b[1], b[257] = 0x11, 0x22
		if err := os.WriteFile(ee, b, 0o644); err != nil {
			t.Fatal(err)
		}
		r := prog("eeprom", presses(60, 0), scenario.Options{EEPROM: ee})
		if vs, want := results85(r), []int{0x11, 0x22, 0x3c, 0x5a, 0x0c, 0xff}; !slices.Equal(vs, want) {
			t.Errorf("eeprom.c: reads %#x, want %#x", vs, want)
		}
		ws, want := widths(t, r, 2), []int64{3400, 3400, 1800, 1800, 1800}
		if len(ws) != len(want) {
			t.Fatalf("eeprom.c: busy for %v us, want %v", ws, want)
		}
		for i := range want {
			near(t, "eeprom.c: busy", ws[i], want[i], 20)
		}
		if vs := results85(prog("eeprom", presses(60, 0), scenario.Options{EEPROM: ee})); len(vs) < 2 || vs[0] != 0x3c || vs[1] != 0x5a {
			t.Errorf("eeprom.c: a second run reads %#x first, want 0x3c and 0x5a", vs)
		}
		if b, _ := os.ReadFile(ee); len(b) != 512 || b[1] != 0x3c || b[257] != 0x5a {
			t.Errorf("eeprom.c: the file has %d bytes, or not the values written", len(b))
		}
	})
}

// "Release while PWM runs" (9.2, 10.2.4).
func TestTiny85PinWithPWM(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		// holds and pauses of 1 to 7 ms fall on many phases of the 63.75 us period
		var hp []int64
		for i := range int64(60) {
			hp = append(hp, 1+i*5%7)
		}
		sc := presses(400, 10, hp...)
		ts, up := edges(prog("pwmpin", sc, scenario.Options{}), "reg.portb", 4)
		// PORTB4 is low at the start, though the pin is high: the first press changes nothing
		want := sc.Events[1:]
		if len(ts) != len(want) {
			t.Fatalf("pwmpin.c: the pin change interrupt saw %d changes, want %d", len(ts), len(want))
		}
		for i, e := range want {
			near(t, "pwmpin.c: pin change", ts[i], e.TMs*ms, 40)
			if up[i] != (e.V == 0) {
				t.Errorf("pwmpin.c: at %d us the pin reads %v, want %v", ts[i], up[i], e.V == 0)
			}
		}
	})
}

// Wake-up from power-down by the switch, and the enable bit (7.1.3, 9.3.2).
func TestTiny85PinChangeWake(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		r := prog("wake", presses(300, 20, 20, 60, 50, 50), scenario.Options{})
		on, _ := times(r, "dbg.voltage")
		irq, _ := edges(r, "reg.portb", 4)
		woke, _ := edges(r, "reg.portb", 2)
		if len(on) != 1 || len(irq) != 2 || len(woke) != 2 {
			t.Fatalf("wake.c: GIMSK set at %v us, interrupts at %v, wake-ups at %v, want one, two and two; end %+v", on, irq, woke, r.end)
		}
		near(t, "wake.c: 5 watchdog periods", on[0], 80000, 50)
		near(t, "wake.c: press", irq[0], 100000, 20)
		near(t, "wake.c: release", irq[1], 150000, 20)
		// 7.1: the interrupt routine runs before the instruction after SLEEP
		gap(t, irq[0] > woke[0] || irq[1] > woke[1], "wake.c: the instruction after SLEEP runs before the interrupt: %v, %v", irq, woke)
	})
}

// The sleep modes of the firmware (table 7-1, 7.5.1).
func TestTiny85Sleep(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		r := prog("sleep", presses(150, 0), scenario.Options{})
		starts, _ := edges(r, "reg.portb", 2)
		wakes, _ := edges(r, "reg.portb", 4)
		if len(starts) != 4 {
			t.Fatalf("sleep.c: phases at %v us, want 4; end %+v", starts, r.end)
		}
		// 32 ms of timer 0 every 2.048 ms, of the ADC every 208 us, of the watchdog alone
		for i, want := range []struct {
			mode   string
			lo, hi int
		}{{"idle", 16, 18}, {"ADC noise reduction", 145, 156}, {"power-down", 2, 2}} {
			n := len(between(wakes, starts[i], starts[i+1]))
			if n < want.lo || n > want.hi {
				t.Errorf("sleep.c: %d wake-ups in %s, want %d to %d", n, want.mode, want.lo, want.hi)
			}
		}
		for _, l := range series(r.lines, "sleep") {
			if (l.V == 3) != (l.T >= starts[2]) && l.V != 0 {
				t.Errorf("sleep.c: sleep %v at %d us, want 3 in the last phase only", l.V, l.T)
			}
		}
	})
}

// Timer 0 as the firmware sets it: 510 clocks per period (11.7.4).
func TestTiny85PWM(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		ts, _ := edges(prog("pwm", presses(100, 0), scenario.Options{}), "reg.portb", 4)
		n := len(ts) - 1
		if n < 1000 {
			t.Fatalf("pwm.c: %d overflows in 100 ms", n)
		}
		if clk := float64(ts[n]-ts[1]) / float64(n-1) * 8; clk < 509.9 || clk > 510.1 {
			t.Errorf("pwm.c: one overflow every %.2f timer clocks, want 510", clk)
		}
	})
}

// Interrupt entry with the vectors of one word (4.7.1): cycles.c.
func TestTiny85Cycles(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		vs := results85(prog("cycles", presses(10, 0), scenario.Options{}))
		if len(vs) != 4 || vs[1]-vs[0] != 2 || vs[2]-vs[0] != 3 || vs[3] != 9 {
			t.Errorf("cycles.c: %v, want a base, 2 more for push, 3 more for rcall, and 9 to the handler's first instruction", vs)
		}
	})
}

// "Firmware reboots", and the ends of crashed and stuck code.
func TestTiny85RunEnds(t *testing.T) {
	on85(t, func(t *testing.T, prog func(string, *scenario.Scenario, scenario.Options) run) {
		for _, c := range []struct {
			prog, reason, msg string
			status            int
			t                 int64
		}{
			{"reset", "reset", "watchdog reset", 5, 32000}, // the first time-out interrupts, as WDIE is set too
			{"crash", "crash", "pc 0x1c00", 6, 1000},
			{"deadsleep", "dead_sleep", "at pc 0x", 7, 1000},
		} {
			r := prog(c.prog, presses(100, 0), scenario.Options{})
			if r.end.Reason != c.reason || r.end.Status != c.status || !strings.Contains(r.end.Stderr, c.msg) {
				t.Errorf("%s: end %+v; want %s, %d, %q", c.prog, r.end, c.reason, c.status, c.msg)
			}
			near(t, c.prog+" end", r.end.T, c.t, 20)
		}
	})
}

// "Timer 1", "Clock change without unlock on the attiny85".
func TestTiny85Refuses(t *testing.T) {
	refusals(t, fwtest.Firmware(t, "yasimavr-test/attiny85/refuse", false), "reg.portb", []refusal{
		// I/O addresses, as the datasheet's register summary counts them
		{"timer 1", "address: 0030"}, {"timer 1, general", "address: 002c"}, {"PLL", "address: 0027"}, {"USI", "address: 000d"},
		{"CLKPR without unlock", "CLKPR"},
		{"CLKPR 6 cycles after the unlock", "CLKPR"},
		{"CLKPR in the cycle after the unlock", ""},
		{"oscillator calibration", "address: 0031"}, {"power reduction", "address: 0020"}, {"self-programming", "SPMCSR"},
		{"external clock of timer 0", "TCCR0B"}, {"analog comparator", "address: 0008"}, {"interrupt of timer 1", "TIMSK"},
		{"reference of 2.56 V", "ADMUX"}, {"differential channel", "Invalid channel"},
		{"trigger of the ADC", "ADCSRB"}, {"pull-ups off", "PUD"},
	})
}

// "Chip description" of the attiny85.
func TestTiny85Description(t *testing.T) {
	chipDescription(t, d4s, "attiny85", 14+6+3+30, map[string]string{"WDTCSR": "WDTCR"}, "iotn85.h", "iotnx5.h")
}

// The D4S's unmodified image, with the D4K's tests.
const d4s = "hank/emisar-d4s"

// "One image for the D4S", and "Name that other lights share": ./make knows
// four lights whose names contain this one's.
func TestD4SImage(t *testing.T) {
	emulatedImage(t, d4s)
	dir := filepath.Dir(fwtest.Firmware(t, d4s, false))
	log, _ := os.ReadFile(filepath.Join(dir, "avr-build.log"))
	if !strings.Contains(string(log), "anduril 0131.") {
		t.Errorf("the build is not model 0131:\n%s", log)
	}
	if rec, _ := os.ReadFile(filepath.Join(dir, "build-record.txt")); !strings.Contains(string(rec), "\nmcu attiny85\n") {
		t.Errorf("build record without the attiny85:\n%s", rec)
	}
}

func TestD4SRefused(t *testing.T) {
	for _, a := range [][]string{{"--ubsan"}, {"--backend", "host"}} {
		if _, se, err := buildFW(t, append([]string{d4s}, a...)...); err == nil || (!strings.Contains(se, "attiny85") && !strings.Contains(se, "host builds only")) {
			t.Errorf("%v: %v, %q", a, err, se)
		}
	}
	inBothOf(t, d4s, refusesOptions)
}

// host-firmware-build "Unsupported MCU": no target of the fork has one, so this
// is a fork with a single file.
func TestBuildFWUnsupportedMCU(t *testing.T) {
	root, fork := t.TempDir(), t.TempDir()
	script, err := os.ReadFile(filepath.Join(fwtest.RepoRoot(t), "bin", "build-fw.sh"))
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(fork, "hw/acme/one"), 0o755))
	must(os.WriteFile(filepath.Join(fork, "hw/acme/one/arch"), []byte("atmega328p\n"), 0o644))
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", fork, "-c", "user.name=t", "-c", "user.email=t@localhost"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "one")
	must(os.MkdirAll(filepath.Join(root, "bin"), 0o755))
	must(os.WriteFile(filepath.Join(root, "bin", "build-fw.sh"), script, 0o755))
	must(os.WriteFile(filepath.Join(root, "anduril.lock"), []byte("repo = "+fork+"\ncommit = "+git("rev-parse", "HEAD")+"\n"), 0o644))
	for _, a := range [][]string{nil, {"--backend", "avr"}, {"--backend", "yasimavr"}} {
		cmd := exec.Command(filepath.Join(root, "bin", "build-fw.sh"), append([]string{"acme/one"}, a...)...)
		cmd.Env = append(os.Environ(), "ANDURIL_DIR="+fork)
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "atmega328p") {
			t.Errorf("%v: %v, %s; want a refusal that names the MCU", a, err, out)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "build")); err == nil {
		t.Error("something was built")
	}
}

// "State of the D4S".
func TestD4SClick(t *testing.T) {
	inBothOf(t, d4s, func(t *testing.T, fw string) { emulatedClick(t, fw, "reg.ocr0a", "") })
}

func TestD4SInstance(t *testing.T) { emulatedInstance(t, d4s, "reg.ocr0a") }

func TestD4SEEPROM(t *testing.T) {
	inBothOf(t, d4s, func(t *testing.T, fw string) { emulatedEEPROM(t, fw, 512) })
}

func TestD4SNoise(t *testing.T) { inBothOf(t, d4s, d4KNoise) }

// Boot blink, and "Longer period": the ticks of the firmware, asleep and awake.
func TestD4STicks(t *testing.T) {
	inBothOf(t, d4s, func(t *testing.T, fw string) {
		r := exe(t, fw, presses(6000, 3000, 1200), scenario.Options{})
		if blink := series(r.lines, "reg.ocr0a"); len(blink) < 2 || blink[0].V == 0 || blink[0].T > 50*ms || blink[1].V != 0 {
			t.Errorf("boot blink: %v", blink)
		}
		var slept, woke []int64
		for _, l := range series(r.lines, "sleep") {
			if l.V == 3 {
				slept = append(slept, l.T)
			} else if len(slept) > 0 {
				woke = append(woke, l.T)
			}
		}
		if len(woke) < 15 {
			t.Fatalf("%d wake-ups before the press at 3 s", len(woke))
		}
		near(t, "first tick of the standby", woke[0]-slept[0], 128*ms, 200)
		for i := 1; i < 15; i++ {
			// while the firmware is busy after a tick, the next one runs already
			near(t, "tick in standby", woke[i]-woke[i-1], 128*ms, 200)
		}
		// a hold from off ramps up, one step per tick of 16 ms
		var steps []int64
		for _, l := range series(r.lines, "dbg.level") {
			if l.T > 3000*ms {
				steps = append(steps, l.T)
			}
		}
		if len(steps) < 5 {
			t.Fatalf("levels change at %v us", steps)
		}
		for i := 2; i < len(steps); i++ {
			if d := (steps[i] - steps[i-1] + 1*ms) % (16 * ms); d > 2*ms {
				t.Errorf("level changes %d us apart, want multiples of 16 ms", steps[i]-steps[i-1])
			}
		}
	})
}

// "Same readings on the D4S": within 0.05 V of the input.
func TestD4SReadings(t *testing.T) { sameReadings(t, d4s, 0.05) }

// sameReadings: voltages within tol of the input and equal in both emulators,
// temperatures within 1 C of each other.
func sameReadings(t *testing.T, light string, tol float64) {
	var all [][]float64
	inBothOf(t, light, func(t *testing.T, fw string) {
		var got []float64
		for _, v := range []float64{2.8, 2.9, 3.3, 3.7, 4.2} {
			sc := presses(4000, 0)
			sc.Initial[0].V = v
			got = append(got, exe(t, fw, sc, scenario.Options{}).state(4000 * ms)["dbg.voltage"]/50)
			if math.Abs(got[len(got)-1]-v) > tol+1e-9 {
				t.Errorf("%.2f V reads %.2f V", v, got[len(got)-1])
			}
		}
		sc := presses(40000, 1500, 60)
		sc.Events = append(sc.Events, scenario.Event{TMs: 20000, Ch: "temp", V: 60})
		r := exe(t, fw, sc, scenario.Options{})
		a, b := r.state(20000 * ms)["dbg.temperature"], r.state(40000 * ms)["dbg.temperature"]
		if math.Abs(b-a-35) > 2 {
			t.Errorf("25 C reads %v, 60 C reads %v; want 35 more", a, b)
		}
		t.Logf("%v V, %v and %v C", got, a, b)
		all = append(all, append(got, a, b))
	})
	if len(all) == 2 && !t.Failed() {
		if !slices.Equal(all[0][:5], all[1][:5]) || math.Abs(all[0][5]-all[1][5]) > 1 || math.Abs(all[0][6]-all[1][6]) > 1 {
			t.Errorf("simavr reads %v, yasimavr %v", all[0], all[1])
		}
	}
}

// backend-comparison "D4S on the lock commit".
func TestD4SCompare(t *testing.T) { emulatorsCompare(t, d4s, 10) }

// "Overflow on the D4S": 16 bits, in both emulators.
func TestD4SInt16Canary(t *testing.T) { int16Canary(t, d4s, 14820*ms, "simavr", "yasimavr") }

// "Default start on the D4S", "Regulated range", "Turbo", "Low voltage on the
// D4S". Thermal regulation is checked by the suite (plant-thermal).
func TestD4SPlant(t *testing.T) {
	isolateAsil(t)
	p := plantOf(Up(t, "a", "--manual", "--target", d4s))
	if p["light"] != "emisar-d4s" || p["battery"] != "samsung-50s" {
		t.Errorf("up plant: %v", p)
	}
	Down(t, "a")

	advancedUI := [][]string{{"step", "8s"}, {"press", "10H"}, {"step", "3s"}, {"press", "2C"}, {"step", "2s"}}
	ev := plantRun(t, "b", []string{"--target", d4s}, cmds(advancedUI, [][]string{{"press", "2C"}, {"step", "2s"}, {"press", "1C"}, {"step", "2s"}, {"press", "1H"}, {"step", "2s"}}))
	// the LED current where both duties are as given for at least 11 ms: the
	// plant takes a step every 10 ms
	currents := func(sevens, fet float64) (is []float64) {
		a, b := 0.0, 0.0
		since := int64(0)
		for _, l := range ev {
			switch l.Ch {
			case "reg.ocr0a":
				a, since = l.V, l.T
			case "reg.ocr0b":
				b, since = l.V, l.T
			case plant.ChILed:
				if a == sevens && b == fet && l.T-since < 11*ms {
					is = append(is, l.V)
				}
			}
		}
		return is
	}
	if is := currents(255, 0); len(is) == 0 || math.Abs(is[0]-1050) > 10.5 {
		t.Errorf("the 7135s at full duty give %v mA, want 1050", is)
	}
	if is := currents(0, 255); len(is) == 0 || is[0] > 14500 || is[0] < 13000 {
		t.Errorf("turbo gives %v mA, want 14500 at most, from the FET alone", is)
	}

	ev = plantRun(t, "c", []string{"--target", d4s, "--soc", "0.03"}, cmds(advancedUI, [][]string{{"step", "3m"}}))
	level := series(ev, "dbg.level")
	seen := map[float64]bool{}
	for _, l := range level {
		if l.T > 14*1000*ms {
			seen[l.V] = true
		}
	}
	if last := level[len(level)-1].V; last != 0 || len(seen) < 5 {
		t.Errorf("empty cell: %d levels on the way down, ends at %v; want several, 0", len(seen), last)
	}
}
