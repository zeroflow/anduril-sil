// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// The yasimavr backend (change p6-yasimavr-attiny1616): AVR test programs
// from backend/yasimavr/test, and the X4's unmodified AVR image.

const x4avr = x4 + "@avr"

func xtProgram(t *testing.T, name string, endMs int64, opt scenario.Options) run {
	t.Helper()
	sc := &scenario.Scenario{Initial: []scenario.Input{{Ch: "button", V: 0}}, EndMs: endMs}
	return exe(t, fwtest.Firmware(t, "yasimavr-test/"+name, false), sc, opt)
}

// dd is the prefix of a test program built for the avr32dd20.
const dd = "avr32dd20/"

// phaseReg is the register that the test programs' PHASE() writes
// (backend/yasimavr/test/test.h).
func phaseReg(prog string) string {
	if strings.HasPrefix(prog, dd) {
		return "reg.tca0_split_lper"
	}
	return "reg.portb_out"
}

// phases returns the time at which the test program prog began each phase.
func phases(r run, prog string) map[int]int64 {
	at := map[int]int64{}
	ts, vs := times(r, phaseReg(prog))
	for i := range ts {
		at[int(vs[i])] = ts[i]
	}
	return at
}

// between is the part of ts in [from, to).
func between(ts []int64, from, to int64) (in []int64) {
	for _, t := range ts {
		if t >= from && t < to {
			in = append(in, t)
		}
	}
	return in
}

// "Periodic interrupt", "Shorter period", "Periodic interrupt on the avr32dd20".
func TestXTPeriodicInterrupt(t *testing.T)   { periodicInterrupt(t, "pit") }
func TestXTDDPeriodicInterrupt(t *testing.T) { periodicInterrupt(t, dd+"pit") }

func periodicInterrupt(t *testing.T, prog string) {
	r := xtProgram(t, prog, 6000, scenario.Options{})
	at := phases(r, prog)
	ticks, _ := times(r, "reg.porta_out")
	if len(at) != 5 {
		t.Fatalf("phases %v (%d ticks), want 5", at, len(ticks))
	}
	for p, name := range map[int]string{1: "awake", 2: "standby", 3: "power-down"} {
		if n := len(between(ticks, at[p], at[p]+1000*ms)); n < 63 || n > 65 {
			t.Errorf("%s: %d interrupts in 1 s, want 64", name, n)
		}
	}
	if in := between(ticks, at[4]+1, at[5]-1); len(in) != 2 {
		t.Errorf("slow period: ticks at %v us, want 2", in)
	} else {
		near(t, "slow period", in[1]-in[0], 250*ms, 100)
	}
	if in := between(ticks, at[5], 6000*ms); len(in) < 2 || in[0]-at[5] > 15700 {
		t.Errorf("period shortened at %d us: ticks at %v, want one within 15.6 ms", at[5], in)
	}
}

// "Write brings an interrupt forward": timerq.c. 100 clocks are 10 us at 10 MHz
// and 8.3 us at 12 MHz; the write and the handler take up to 4 us more.
func TestXTTimerQueue(t *testing.T)   { timerQueue(t, "timerq") }
func TestXTDDTimerQueue(t *testing.T) { timerQueue(t, dd+"timerq") }

func timerQueue(t *testing.T, prog string) {
	ts, _ := times(xtProgram(t, prog, 200, scenario.Options{}), "reg.porta_out")
	if len(ts) < 20 {
		t.Fatalf("timerq.c: %d changes of PORTA in 200 ms, want at least 20", len(ts))
	}
	for i := 1; i < len(ts); i += 2 {
		if d := ts[i] - ts[i-1]; d < 8 || d > 14 {
			t.Fatalf("timerq.c: the interrupt comes %d us after the write, want 8 to 14", d)
		}
	}
}

// "Clock change with several timers": clktimer.c. TCB0's interrupt comes 60000 CPU
// clocks after the clock went up: 6 ms at 10 MHz, 5 ms at 12 MHz.
func TestXTTimerAcrossClockChange(t *testing.T)   { timerAcrossClockChange(t, "clktimer", 6000) }
func TestXTDDTimerAcrossClockChange(t *testing.T) { timerAcrossClockChange(t, dd+"clktimer", 5000) }

func timerAcrossClockChange(t *testing.T, prog string, want int64) {
	ts, vs := times(xtProgram(t, prog, 1000, scenario.Options{}), "reg.porta_out")
	n, up, last := 0, int64(-1), 0
	for i, v := range vs {
		changed := int(v) ^ last
		last = int(v)
		if changed&2 != 0 && up >= 0 {
			// the slow clock holds for some instructions after PORTA0's change
			if d := ts[i] - up; d < want || d > want+40 {
				t.Fatalf("clktimer.c: TCB0's interrupt at %d us comes %d us after the clock went up, want %d", ts[i], d, want)
			}
			n, up = n+1, -1
		}
		if changed&1 != 0 {
			up = ts[i]
		}
	}
	if n < 25 {
		t.Errorf("clktimer.c: the clock went up %d times in 1 s, want at least 25", n)
	}
}

func TestXTRTC(t *testing.T) {
	r := xtProgram(t, "rtc", 2100, scenario.Options{})
	ts, vs := times(r, "reg.porta_out")
	var pit, ovf, last int
	for i, v := range vs {
		if ts[i] >= 1000*ms && ts[i] < 2000*ms {
			pit += (int(v) ^ last) & 1
			ovf += (int(v) ^ last) >> 1 & 1
		}
		last = int(v)
	}
	if pit < 63 || pit > 65 || ovf < 31 || ovf > 33 {
		t.Errorf("%d periodic interrupts and %d overflows in 1 s, want 64 and 32", pit, ovf)
	}
}

func TestXTEEPROM(t *testing.T) {
	ee := filepath.Join(t.TempDir(), "ee")
	_, vs := times(xtProgram(t, "eeprom", 100, scenario.Options{EEPROM: ee}), "reg.dac0_data")
	if !slices.Equal(vs, []float64{0x5a, 0xa5, 0xff}) {
		t.Errorf("read back %v, want 90, 165, 255", vs)
	}
	b, err := os.ReadFile(ee)
	if err != nil || len(b) != 256 || b[3] != 0x5a || b[40] != 0xa5 || b[4] != 0xff {
		t.Errorf("EEPROM file %v, %v", b, err)
	}
}

func TestXTVPort(t *testing.T) {
	s := xtProgram(t, "vport", 10, scenario.Options{}).state(10 * ms)
	if s["reg.porta_dir"] != 0xd0 || s["reg.portb_dir"] != 0x3b {
		t.Errorf("PORTA.DIR %v, PORTB.DIR %v, want 208 and 59", s["reg.porta_dir"], s["reg.portb_dir"])
	}
}

func TestXTTCB(t *testing.T) {
	if v := xtProgram(t, "tcb", 10, scenario.Options{}).state(10 * ms)["reg.portb_dir"]; v != 0x15 {
		t.Errorf("TCB0.CTRLA reads %v after a write of 21", v)
	}
}

// "Cycle counts": the numbers of the AVR instruction set manual
// (DS40002198) for AVRxt with internal SRAM.
func TestXTCycles(t *testing.T) {
	_, vs := times(xtProgram(t, "cycles", 20, scenario.Options{}), "reg.tca0_single_perbuf")
	cycles(t, vs)
}

func TestXTDDCycles(t *testing.T) {
	r := xtProgram(t, dd+"cycles", 20, scenario.Options{})
	var vs []float64
	for _, c := range ddResults(r) {
		vs = append(vs, float64(c))
	}
	cycles(t, vs)
}

func cycles(t *testing.T, vs []float64) {
	t.Helper()
	want := []struct {
		name   string
		cycles int
	}{
		{"push", 1}, {"pop", 2}, {"st X", 1}, {"st Z+", 1}, {"std", 1}, {"ld", 2}, {"ldd", 2}, {"sts", 2}, {"lds", 3},
		{"sbi", 1}, {"cbi", 1}, {"rcall", 2}, {"call", 3}, {"icall", 2}, {"ret", 4}, {"reti", 4}, {"lpm", 3},
	}
	if len(vs) != len(want)+2 {
		t.Fatalf("%d results, want %d: %v", len(vs), len(want)+2, vs)
	}
	base := int(vs[0]) & 255 // two timer reads in a row
	if base != 3 {
		t.Errorf("two reads of the timer are %d cycles apart, want the 3 of an lds", base)
	}
	for i, w := range want {
		if got := int(vs[i+1])&255 - base; got != w.cycles {
			t.Errorf("%s takes %d cycles, want %d", w.name, got, w.cycles)
		}
	}
	// lds 3, sei 1, the instruction after it 1, storing the program counter 2, jmp 3
	if got := int(vs[len(vs)-1]) & 255; got != 10 {
		t.Errorf("interrupt entry: %d cycles after the timer read, want 10", got)
	}
}

// "Conversion rate", and the ADC in sleep: CPU cycles at 10 MHz per result.
func TestXTADC(t *testing.T) {
	r := xtProgram(t, "adc", 2000, scenario.Options{})
	at := phases(r, "adc")
	ticks, _ := times(r, "reg.porta_out")
	if len(at) != 7 {
		t.Fatalf("phases %v, want 7", at)
	}
	for _, c := range []struct {
		phase  int
		name   string
		cycles float64 // 0: no result
	}{
		{1, "4 samples", 4 * 13 * 16},
		{2, "sample delay 5", 4 * 18 * 16},
		{3, "sample length 9", 4 * 22 * 16},
		{4, "standby with RUNSTDBY", 4 * 13 * 16},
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
		got := float64(in[len(in)-1]-in[0]) / float64(len(in)-1) * 10
		t.Logf("%s: a result every %.1f CPU cycles, datasheet %.0f", c.name, got, c.cycles)
		if math.Abs(got-c.cycles) > 0.005*c.cycles {
			t.Errorf("%s: a result every %.1f CPU cycles, want %.0f", c.name, got, c.cycles)
		}
	}
}

// ADC1 has interrupt vectors of its own: 100 ms at 13 * 16 cycles.
func TestXTADC1(t *testing.T) {
	ts, vs := times(xtProgram(t, "adc1", 100, scenario.Options{}), "reg.porta_out")
	if len(ts) < 4700 || len(ts) > 4900 || slices.Max(vs) != 2 {
		t.Errorf("%d results of ADC1 in 100 ms, want 4807 on its own vector (PORTA %v)", len(ts), vs[:min(8, len(vs))])
	}
}

func TestXTRunEnds(t *testing.T) {
	for _, c := range []struct {
		prog, reason string
		status       int
		t            int64
		msg          string
	}{
		{"reset", "reset", 5, 10700, "watchdog reset"},
		{"swreset", "reset", 5, 1000, "software reset"},
		{"crash", "crash", 6, 1000, "pc 0x3000"},
		{"deadsleep", "dead_sleep", 7, 1000, "at pc 0x"},
	} {
		r := xtProgram(t, c.prog, 100, scenario.Options{})
		if r.end.Reason != c.reason || r.end.Status != c.status {
			t.Errorf("%s: end %s, status %d; want %s, %d", c.prog, r.end.Reason, r.end.Status, c.reason, c.status)
		}
		near(t, c.prog+" end", r.end.T, c.t, 200)
		if !strings.Contains(r.end.Stderr, c.msg) {
			t.Errorf("%s: stderr %q does not contain %q", c.prog, r.end.Stderr, c.msg)
		}
	}
}

// "Interrupt load": the number that the host build charges for the ADC
// interrupt (fork, arch/host/mcu/attiny1616.c), here from the AVR image.
// By the disassembly 104 cycles of code, 2 to store the program counter and
// 3 for the jmp in the vector table.
func TestX4InterruptCycles(t *testing.T) { interruptCycles(t, x4avr, 109) }

func interruptCycles(t *testing.T, fw string, want float64) {
	r := exe(t, fwtest.Firmware(t, fw, false), presses(9000, 6000, 100), scenario.Options{Args: []string{"--isr-cycles"}})
	n := map[float64]int{}
	for _, l := range series(r.lines, "dbg.adc_isr_cycles") {
		if l.T > 6500*ms {
			n[l.V]++
		}
	}
	t.Logf("cycles of the ADC interrupt, with the number of changes: %v", n)
	if len(n) == 0 {
		n[r.state(9000 * ms)["dbg.adc_isr_cycles"]] = 1
	}
	common := slices.MaxFunc(slices.Collect(maps.Keys(n)), func(a, b float64) int { return n[a] - n[b] })
	if math.Abs(common-want) > 2 {
		t.Errorf("the ADC interrupt takes %v cycles, want %v within 2", common, want)
	}
}

// "Same image for the X4", build record.
func TestX4AVRImage(t *testing.T) { avrImage(t, x4) }

func avrImage(t *testing.T, light string) {
	dir := filepath.Dir(fwtest.Firmware(t, light+"@avr", false))
	img := hexImage(t, dir)
	bin, err := os.ReadFile(filepath.Join(dir, "avr.bin"))
	if err != nil || len(img) < 8000 || !bytes.Equal(bin, img) {
		t.Errorf("avr.bin (%d bytes, %v) is not the %d bytes from ./make", len(bin), err, len(img))
	}
	elf, err := os.ReadFile(filepath.Join(dir, "avr.elf"))
	if err != nil || !bytes.Contains(elf, img[:0x1000]) {
		t.Errorf("avr.elf does not hold the image (%v)", err)
	}
	rec, _ := os.ReadFile(filepath.Join(dir, "build-record.txt"))
	for _, want := range []string{"target " + light, "commit " + lockCommit(t), "backend yasimavr", "yasimavr 4b6c7c5",
		"yasimavr-patch 0001-rtc-schedule-counters.patch sha256:", "avr-gcc "} {
		if !strings.Contains("\n"+string(rec), "\n"+want) {
			t.Errorf("build record lacks %q:\n%s", want, rec)
		}
	}
	host := filepath.Dir(fwtest.Firmware(t, light, false))
	if host+"@avr" != dir {
		t.Errorf("host build in %s, AVR image in %s", host, dir)
	}
	if rec, _ := os.ReadFile(filepath.Join(host, "build-record.txt")); !strings.Contains(string(rec), "backend host") {
		t.Errorf("host build record: %s", rec)
	}
}

// "Backend not available", "Option without a meaning".
func TestX4AVRRefused(t *testing.T) {
	if _, se, err := buildFW(t, d4k, "--backend", "host"); err == nil || !strings.Contains(se, "attiny1634") {
		t.Errorf("D4K with host: %v, %q", err, se)
	}
	if _, se, err := buildFW(t, x4, "--backend", "avr", "--ubsan"); err == nil || !strings.Contains(se, "exists for host builds only") {
		t.Errorf("--ubsan: %v, %q", err, se)
	}
	refusesOptions(t, fwtest.Firmware(t, x4avr, false))
}

// "X4 in the emulator": run, grant size, two equal runs.
func TestX4AVRClick(t *testing.T) { avrClick(t, x4avr) }

func avrClick(t *testing.T, light string) {
	fw := fwtest.Firmware(t, light, false)
	sc := presses(12000, 6000, 100, 1900, 100)
	r := exe(t, fw, sc, scenario.Options{})
	if r.end.Reason != "bye" || r.end.Status != 0 {
		t.Fatalf("end %+v", r.end)
	}
	lit, off := r.state(7900*ms), r.state(12000*ms)
	if lit["dbg.level"] == 0 || lit["reg.dac0_data"] == 0 || off["dbg.level"] != 0 || off["reg.dac0_data"] != 0 || len(series(r.lines, "sleep")) == 0 {
		t.Errorf("lit: level %v, DAC %v; off: level %v, DAC %v, %d changes of sleep", lit["dbg.level"], lit["reg.dac0_data"],
			off["dbg.level"], off["reg.dac0_data"], len(series(r.lines, "sleep")))
	}
	if b := exe(t, fw, sc, scenario.Options{GrantUs: 1 * ms}); !bytes.Equal(r.raw, b.raw) {
		t.Error("1 ms grants give another trace")
	}
	if b := exe(t, fw, sc, scenario.Options{}); !bytes.Equal(r.raw, b.raw) {
		t.Error("a second run gives another trace")
	}
}

// "Configuration survives", as for the D4K.
func TestX4AVREEPROM(t *testing.T) { avrEEPROM(t, x4avr) }

func avrEEPROM(t *testing.T, light string) {
	fw := fwtest.Firmware(t, light, false)
	ee := filepath.Join(t.TempDir(), "ee")
	momentary := func(r run) bool {
		return slices.ContainsFunc(r.lines, func(l scenario.Line) bool { return l.S == "momentary_state" })
	}
	click5 := presses(5000, 1500, clicks(5)...)
	if momentary(exe(t, fw, click5, scenario.Options{})) {
		t.Fatal("5C starts momentary mode with a fresh EEPROM: the test tells nothing")
	}
	exe(t, fw, presses(8000, 1500, advanced()...), scenario.Options{EEPROM: ee})
	if b, _ := os.ReadFile(ee); len(b) != 256 || bytes.Count(b, []byte{0xff}) == 256 {
		t.Fatalf("EEPROM file: %d bytes, or erased", len(b))
	}
	if !momentary(exe(t, fw, click5, scenario.Options{EEPROM: ee})) {
		t.Error("5C does not start momentary mode: the Advanced UI did not survive the restart")
	}
}

// "X4 analog inputs", "Both backends read the same". The host build does not
// report the firmware's readings, so both backends run a build that copies
// them to an unused timer register.
func TestX4Readings(t *testing.T) {
	readings(t, x4, "TCA0.SINGLE.CMP2BUF = (uint16_t)temperature << 8 | voltage;", func(s map[string]float64) (v, c float64) {
		both := int(s["reg.tca0_single_cmp2buf"])
		return float64(both & 255), float64(both >> 8)
	}, []float64{2.8, 2.9, 3.3, 3.7, 4.2})
}

// readings compares what both backends of a light read. The statement stores
// the firmware's voltage and temperature in registers, get reads them there.
func readings(t *testing.T, light, stmt string, get func(map[string]float64) (v, c float64), volts []float64) {
	src := filepath.Join(filepath.Dir(fwtest.Firmware(t, light, false)), "src", "fsm", "adc.c")
	text, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	cp := "+    " + stmt + "\n"
	patch := "--- a/fsm/adc.c\n+++ b/fsm/adc.c\n"
	for i, l := range lines(string(text)) {
		// after the statement that stores the reading
		if strings.HasPrefix(l, "    temperature = ") || strings.HasPrefix(l, "    voltage = ") {
			end := i
			for !strings.Contains(lines(string(text))[end], ";") {
				end++
			}
			patch += fmt.Sprintf("@@ -%d,1 +%d,2 @@\n %s\n%s", end+1, end+1, lines(string(text))[end], cp)
		}
	}
	if n := strings.Count(patch, cp); n != 2 {
		t.Fatalf("%d places that store a reading in %s, want 2", n, src)
	}
	fw := bothPatched(t, light, patch)
	read := func(b string, vbat, temp float64) (v, c float64) {
		sc := presses(20000, 1500, 60) // lit at a low level
		sc.Initial[0].V, sc.Initial[1].V = vbat, temp
		s := exe(t, fw[b], sc, scenario.Options{}).state(20000 * ms)
		v, c = get(s)
		if b == "avr" && (v != s["dbg.voltage"] || c != s["dbg.temperature"]) {
			t.Errorf("the firmware has %v and %v, dbg.* say %v and %v", v, c, s["dbg.voltage"], s["dbg.temperature"])
		}
		return v, c
	}
	for _, v := range volts {
		h, _ := read("host", v, 25)
		a, _ := read("avr", v, 25)
		t.Logf("%.1f V: host %v, avr %v (steps of 20 mV)", v, h, a)
		if math.Abs(a-h) > 1 || math.Abs(a/50-v) > 0.05+1e-9 {
			t.Errorf("%.1f V reads %.2f V on the AVR image and %.2f V on the host build", v, a/50, h/50)
		}
	}
	var offset float64 // of the firmware's calibration
	for i, c := range []float64{25, 20, 60, 70} {
		_, h := read("host", 3.7, c)
		_, a := read("avr", 3.7, c)
		t.Logf("%.0f C: host %v, avr %v", c, h, a)
		if i == 0 {
			offset = a - c
		}
		if math.Abs(a-h) > 1 || math.Abs(a-c-offset) > 2 {
			t.Errorf("%.0f C reads %v on the AVR image and %v on the host build (offset %v)", c, a, h, offset)
		}
	}
}

// Both backends must see the same ADC code, not only the same rounded
// voltage: one step moves the last digit of a battery readout. The patch
// copies the smoothed code to a register that both report.
func TestX4ADCCodes(t *testing.T) {
	src := filepath.Join(filepath.Dir(fwtest.Firmware(t, x4, false)), "src", "fsm", "adc.c")
	text, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	patch := ""
	for i, l := range lines(string(text)) {
		if l == "        *v = s;" {
			patch += fmt.Sprintf("--- a/fsm/adc.c\n+++ b/fsm/adc.c\n@@ -%d,1 +%d,2 @@\n %s\n+        if (! channel) TCA0.SINGLE.CMP2BUF = s;\n", i+1, i+1, l)
		}
	}
	if strings.Count(patch, "@@ -") != 1 {
		t.Fatalf("not one place that smooths the reading in %s", src)
	}
	fw := bothPatched(t, x4, patch)
	for _, v := range []float64{2.9, 3.61, 3.65, 3.69, 3.7, 3.71, 4.15} {
		code := map[string]float64{}
		for b, bin := range fw {
			sc := presses(3000, 1500, 60)
			sc.Initial[0].V = v
			code[b] = exe(t, bin, sc, scenario.Options{}).state(3000 * ms)["reg.tca0_single_cmp2buf"]
		}
		t.Logf("%.2f V: host %v, avr %v", v, code["host"], code["avr"])
		if code["host"] != code["avr"] || code["host"] == 0 {
			t.Errorf("%.2f V: ADC code %v on the host build and %v on the AVR image", v, code["host"], code["avr"])
		}
	}
}

// a light with a patch, on both backends
func bothPatched(t *testing.T, light, patch string) map[string]string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "light.patch")
	if err := os.WriteFile(file, []byte(patch), 0o644); err != nil {
		t.Fatal(err)
	}
	fw := map[string]string{}
	for _, b := range []string{"host", "avr"} {
		bin, se, err := buildFW(t, light, "--backend", b, "--patch", file)
		if err != nil {
			t.Fatalf("%v: %s", err, se)
		}
		t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(bin)) })
		fw[b] = bin
	}
	return fw
}

// asil-cli "Backend selection"; asil-instance "Change the backend"; the
// instance of "X4 in the emulator".
func TestX4Backends(t *testing.T) { backends(t, x4) }

func backends(t *testing.T, light string) {
	isolateAsil(t)
	file := filepath.Join(t.TempDir(), "click.json")
	if err := os.WriteFile(file, []byte(`{"initial":[{"ch":"vbat","v":3.7},{"ch":"temp","v":25},{"ch":"button","v":0}],
		"events":[{"t_ms":1500,"ch":"button","v":1},{"t_ms":1560,"ch":"button","v":0}],"end_ms":3000}`), 0o644); err != nil {
		t.Fatal(err)
	}
	runWith := func(want int, args ...string) obj {
		return Asil(t, want, append([]string{"run", file, "--trace", filepath.Join(t.TempDir(), "t")}, args...)...)
	}
	for _, c := range []struct {
		backend string
		args    []string
	}{
		{"host", []string{"--target", light}},
		{"avr", []string{"--target", light, "--backend", "avr"}},
		{"yasimavr", []string{"--target", d4k}},
		{"yasimavr", []string{"--target", d4k, "--backend", "avr"}},
		{"simavr", []string{"--target", d4k, "--backend", "simavr"}},
	} {
		if v := runWith(0, c.args...); v["backend"] != c.backend {
			t.Errorf("run %v: backend %v, want %s", c.args, v["backend"], c.backend)
		}
	}
	if c := errOf(runWith(1, "--target", d4k, "--backend", "host")); c != "backend_unavailable" {
		t.Errorf("D4K with host: %s", c)
	}

	// 10H on the host build leaves the Simple UI; 5C from off starts
	// momentary mode only in the Advanced UI, here on the AVR image
	up := Up(t, "a", "--manual", "--target", light, "--plant", "none")
	if up["backend"] != "host" {
		t.Errorf("up: %v", up)
	}
	for _, c := range [][]string{{"step", "2s"}, {"press", "10H"}, {"step", "3s"}} {
		Asil(t, 0, append(c, "-i", "a")...)
	}
	Down(t, "a")
	up = Up(t, "a", "--manual", "--target", light, "--plant", "none", "--backend", "avr")
	w := StartWatch(t, "a")
	for _, c := range [][]string{{"step", "2s"}, {"press", "5C"}, {"step", "2s"}} {
		Asil(t, 0, append(c, "-i", "a")...)
	}
	if st := Asil(t, 0, "status", "-i", "a"); up["backend"] != "avr" || st["backend"] != "avr" {
		t.Errorf("up %v, status %v; want backend avr", up["backend"], st["backend"])
	}
	Down(t, "a")
	evs, code := w.Rest(t)
	if text := fmt.Sprint(evs); code != 0 || !strings.Contains(text, "momentary_state") || !strings.Contains(text, "reason:bye") {
		t.Errorf("AVR image after the host build: exit %d, no momentary mode or no end with reason bye", code)
	}
}

func lines(s string) []string { return strings.Split(s, "\n") }
