// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// This file writes testdata/checks from the plant in Go, before C++ takes its place, and goes with
// it: new check files would only say that C++ agrees with itself. The format is in checks/README.md.

type checkWriter struct {
	w    *bufio.Writer
	p    *Plant
	regs []string
	now  int64
	sum  uint64
}

func (c *checkWriter) line(k string, t int64, vs ...float64) {
	fmt.Fprintf(c.w, "%s %d", k, t)
	for _, v := range vs {
		fmt.Fprint(c.w, " ", num(v))
	}
	fmt.Fprintln(c.w)
}

func (c *checkWriter) list(k string, w words) { c.line(k, int64(len(w)), w...) }

// state is everything the plant knows, in the order of the check files.
func (c *checkWriter) state() []float64 {
	p, s := c.p, &c.p.st
	op := operate(p.cfg, s, p.regs)
	lumens := op.lumens * orElse(p.cfg.Light.OutputFactor, 1)
	flag := map[bool]float64{true: 1}
	return []float64{s.soc, s.vrc, s.tHead, s.tDriver, s.tBody, s.tSensor, s.ambient,
		op.iCmd, op.iLed, op.iBat, op.vbat, op.pIn, op.pLed, op.pBody, op.lumens, flag[op.limited], flag[op.uvlo],
		Round(ChVBat, op.vbat), Round(ChTemp, s.sensed(&p.cfg.Light.Thermal)+p.cfg.SensorOffset),
		Round(ChILedCmd, op.iCmd*1000), Round(ChILed, op.iLed*1000), Round(ChLumens, lumens), Round(ChPVBat, op.vbat),
		Round(ChIBat, op.iBat*1000), Round(ChSOC, s.soc), Round(ChTHead, s.tHead), Round(ChTDriver, s.tDriver)}
}

// to steps to t in ticks and adds the state after each to the sum.
func (c *checkWriter) to(t int64) {
	for c.now+TickUs <= t {
		c.now += TickUs
		c.p.Step(c.now)
		for _, v := range c.state() {
			c.sum = fnv(c.sum, math.Float64bits(v))
		}
	}
}

func fnv(h, v uint64) uint64 {
	for range 8 {
		h = (h ^ v&0xff) * 0x100000001b3
		v >>= 8
	}
	return h
}

func (c *checkWriter) out(t int64, ch string, v float64) {
	if i := slices.Index(c.regs, ch); i >= 0 {
		c.line("o", t, float64(i), v)
		c.p.Observe(t, ch, v)
	}
}

func (c *checkWriter) ambient(v float64) { c.line("a", c.now, v); c.p.SetAmbient(c.now, v) }

func (c *checkWriter) check() {
	c.line("s", c.now, c.state()...)
	fmt.Fprintf(c.w, "h %016x\n", c.sum)
}

func writeCheck(t *testing.T, dir, name, what string, cfg *Config, body func(c *checkWriter)) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c := &checkWriter{w: bufio.NewWriter(f), p: New(cfg), regs: cfg.Light.Outputs(), sum: 0xcbf29ce484222325}
	fmt.Fprintf(c.w, "# %s\n# registers: %s\n", what, strings.Join(c.regs, " "))
	c.list("light", lightWords(&cfg.Light, &cfg.LED, c.regs))
	c.list("cell", cellWords(&cfg.Battery))
	c.line("start", 0, cfg.SOC, cfg.Ambient, cfg.SensorOffset)
	c.check()
	body(c)
	if err := c.w.Flush(); err != nil {
		t.Fatal(err)
	}
}

// num is the shortest text that gives v again.
func num(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// ASIL_CHECKS is the directory to write to, ASIL_TRACES that with the traces of asil check, one
// directory per light as <target with - for />[-avr]/traces.
func TestWriteChecks(t *testing.T) {
	dir, traces := os.Getenv("ASIL_CHECKS"), os.Getenv("ASIL_TRACES")
	if dir == "" || traces == "" {
		t.Skip("writes only with ASIL_CHECKS and ASIL_TRACES")
	}
	root := fwtest.RepoRoot(t)
	lib := Library{Root: root}
	lights, err := lib.Lights()
	if err != nil {
		t.Fatal(err)
	}
	bats, err := lib.Batteries()
	if err != nil {
		t.Fatal(err)
	}
	for i := range lights {
		l := &lights[i]
		var cells []Battery
		for _, b := range bats {
			if l.Takes(&b) {
				cells = append(cells, b)
			}
		}
		for j, b := range cells {
			r := rand.New(rand.NewPCG(uint64(i), uint64(j)))
			cfg, _, err := lib.Resolve(l.Target, Choice{Battery: b.ID, SOC: 1, Ambient: 25, SensorOffset: -1.3})
			if err != nil {
				t.Fatal(err)
			}
			writeCheck(t, dir, l.ID+"_"+b.ID, l.ID+" with "+b.ID+", random registers", cfg, func(c *checkWriter) { random(c, r, cells) })
		}
		name := strings.ReplaceAll(l.Target, "/", "-")
		for _, variant := range []string{"", "-avr"} {
			for _, sc := range []string{"plant-thermal", "plant-lvp"} {
				trace, err := os.ReadFile(filepath.Join(traces, name+variant, "traces", sc+".ndjson"))
				if os.IsNotExist(err) && variant != "" {
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				var s struct {
					Plant struct {
						Battery      string
						SOC, Ambient *float64
						Offset       float64 `json:"sensor_offset"`
					}
				}
				raw, err := os.ReadFile(filepath.Join(root, "suite", l.Target, "scenarios", sc+".json"))
				if err == nil {
					err = json.Unmarshal(raw, &s)
				}
				if err != nil {
					t.Fatal(err)
				}
				cfg, _, err := lib.Resolve(l.Target, Choice{Battery: s.Plant.Battery, SOC: orElse(s.Plant.SOC, 1), Ambient: orElse(s.Plant.Ambient, 25), SensorOffset: s.Plant.Offset})
				if err != nil {
					t.Fatal(err)
				}
				writeCheck(t, dir, l.ID+"_"+sc+variant, l.ID+", "+sc+variant+" of its suite", cfg, func(c *checkWriter) { replay(t, c, trace) })
			}
		}
	}
}

// random changes the registers now and then, mostly to values the firmware could set, and also
// the cell, the room temperature, the sensor's error, and restarts the firmware.
func random(c *checkWriter, r *rand.Rand, cells []Battery) {
	l := &c.p.cfg.Light
	duty, on := map[string]int{}, map[string]int{}
	for _, k := range l.Channels {
		duty[k.DutyCh] = int(k.FullScale)
		on[k.Enable.Ch] |= k.Enable.Level << k.Enable.Bit
	}
	for _, p := range l.Enable {
		on[p.Ch] |= p.Level << p.Bit
	}
	pins := map[string]bool{}
	for _, x := range l.Ranges {
		if x.When != nil {
			pins[x.When.Ch] = true
		}
	}
	value := func(ch string) float64 {
		full, isDuty := duty[ch]
		switch {
		case isDuty && r.IntN(4) == 0:
			return float64(full)
		case isDuty:
			return float64(r.IntN(full + 1))
		case on[ch] != 0 || pins[ch]:
			if r.IntN(12) == 0 {
				return float64(r.IntN(256)) // perhaps off
			}
			return float64(on[ch] | r.IntN(256)&^0x10) // 0x10: what switches the D3AA's LED off
		case ch == l.DAC.VrefCh:
			for _, k := range []string{"255", "3", "2", "0"} {
				if _, ok := l.DAC.VrefV[k]; ok && r.IntN(3) != 0 {
					var v float64
					fmt.Sscan(k, &v)
					return v
				}
			}
			return 0
		case ch == l.DAC.DataCh:
			return float64(r.IntN(1<<l.DAC.Bits) << l.DAC.Shift)
		}
		return float64([]int{0, 255, 511, 4095}[r.IntN(4)]) // a period
	}
	const end, every = 300_000_000, 10_000_000
	for t := int64(TickUs); t <= end; t += TickUs {
		if r.IntN(120) == 0 {
			at := t - int64(r.IntN(TickUs))
			for _, ch := range c.regs {
				if r.IntN(4) != 0 {
					c.out(at, ch, value(ch))
				}
			}
		}
		if r.IntN(3000) == 0 {
			c.to(t - TickUs)
			switch r.IntN(4) {
			case 0:
				c.ambient(float64(r.IntN(900)-300) / 10)
			case 1:
				b, soc := cells[r.IntN(len(cells))], float64(r.IntN(1001))/1000
				c.line("soc", c.now, soc)
				c.list("swap", cellWords(&b))
				c.p.SetCell(c.now, b, soc)
			case 2:
				v := float64(r.IntN(200)-100) / 10
				c.line("f", c.now, v)
				c.p.SetSensorOffset(v)
			case 3:
				c.line("r", c.now)
				c.p.ResetOutputs(c.now)
			}
		}
		if t%every == 0 {
			c.to(t)
			c.check()
		}
	}
}

func replay(t *testing.T, c *checkWriter, trace []byte) {
	var end int64
	const every = 20_000_000
	for line := range strings.Lines(string(trace)) {
		var e struct {
			T     int64
			K, Ch string
			V     *float64
		}
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		for n := (c.now/every + 1) * every; n < e.T; n += every {
			c.to(n)
			c.check()
		}
		switch {
		case e.K == "out" && e.V != nil && slices.Contains(c.regs, e.Ch):
			c.to((e.T - 1) / TickUs * TickUs)
			c.out(e.T, e.Ch, *e.V)
		case e.K == "in" && e.Ch == ChAmbient && e.T > 0:
			c.to(e.T)
			c.ambient(*e.V)
		case e.K == "end":
			end = e.T
		}
	}
	c.to(end)
	c.check()
}
