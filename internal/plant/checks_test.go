// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func checkFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("testdata/checks/*.txt")
	if err != nil || len(files) < 30 {
		t.Fatalf("%d check files, want 30 or more: %v", len(files), err)
	}
	return files
}

// replay runs one check file (testdata/checks/README.md) through the plant.
func replay(file string) error {
	text, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var p *Plant
	var light, cell words
	var soc float64
	var names []string
	sum, states := uint64(0xcbf29ce484222325), 0
	to := func(t int64) {
		for p.t+TickUs <= t {
			p.Step(p.t + TickUs)
			for _, v := range p.numbers() {
				for range 8 {
					sum = (sum ^ v&0xff) * 0x100000001b3
					v >>= 8
				}
			}
		}
	}
	for nr, line := range strings.Split(string(text), "\n") {
		fail := func(format string, args ...any) error {
			return fmt.Errorf("%s:%d: %s", file, nr+1, fmt.Sprintf(format, args...))
		}
		if rest, ok := strings.CutPrefix(line, "# registers: "); ok {
			names = strings.Fields(rest)
		}
		f := strings.Fields(line)
		if len(f) == 0 || f[0] == "#" {
			continue
		}
		if f[0] == "h" {
			if got := fmt.Sprintf("%016x", sum); got != f[1] {
				return fail("a state since the last check differs in its last bits")
			}
			continue
		}
		at, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			return fail("%v", err)
		}
		v := make([]float64, len(f)-2)
		for i, s := range f[2:] {
			if v[i], err = strconv.ParseFloat(s, 64); err != nil {
				return fail("%v", err)
			}
		}
		switch f[0] {
		case "light":
			light = v
		case "cell":
			cell = v
		case "start":
			p = &Plant{cfg: &Config{}, regs: names, core: newCoreOf(light, cell, v[0], v[1], v[2])}
			if p.core == nil {
				return fail("the model is refused")
			}
			p.Boot()
		case "o":
			p.Observe(at, names[int(v[0])], v[1])
		case "swap":
			if !p.core.cellOf(p.t, v, soc) {
				return fail("the cell is refused")
			}
			p.read()
		case "a":
			to(at)
			p.SetAmbient(at, v[0])
		case "f":
			to(at)
			p.SetSensorOffset(v[0])
		case "r":
			to(at)
			p.ResetOutputs(at)
		case "soc":
			to(at)
			soc = v[0]
		case "s":
			to(at)
			got := p.numbers()
			for i, g := range got {
				if len(v) != len(got) || g != math.Float64bits(v[i]) {
					return fail("number %d is %v, recorded %v", i, math.Float64frombits(g), v[i])
				}
			}
			states++
		default:
			return fail("unknown line")
		}
	}
	if states < 2 {
		return fmt.Errorf("%s holds no states", file)
	}
	return nil
}

// plant-model "Check files": the plant gives the recorded states to the last bit.
func TestChecks(t *testing.T) {
	for _, file := range checkFiles(t) {
		if err := replay(file); err != nil {
			t.Error(err)
		}
	}
}

// plant-model "Parallel plants": many at once, of different lights, created, stepped and dropped
// while the garbage collector runs, give the states they give alone.
func TestParallelPlants(t *testing.T) {
	files := checkFiles(t)
	var wg sync.WaitGroup
	for range 4 {
		for _, file := range files {
			wg.Go(func() {
				if err := replay(file); err != nil {
					t.Error(err)
				}
			})
		}
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	for {
		select {
		case <-done:
			return
		default:
			runtime.GC()
		}
	}
}

// The same files under the address and undefined-behaviour sanitizers, which cgo code in a Go
// program cannot have.
func TestChecksSanitized(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "replay")
	out, err := exec.Command("g++", "-std=c++20", "-march=x86-64", "-O1", "-g", "-Wall", "-Wextra", "-fsanitize=address,undefined",
		"-fno-sanitize-recover=all", "-I.", "testdata/replay.cpp", "plant.cpp", "-o", bin).CombinedOutput()
	if err != nil {
		t.Fatalf("g++: %v\n%s", err, out)
	}
	files := checkFiles(t)
	out, err = exec.Command(bin, files...).CombinedOutput()
	if n := bytes.Count(out, []byte(" states equal\n")); err != nil || n != len(files) {
		t.Errorf("%d of %d equal: %v\n%s", n, len(files), err, out)
	}
}

// plant-model "Fused arithmetic switched on": the build stops and says why.
func TestFusedArithmeticIsRefused(t *testing.T) {
	check := func(flag string) (string, error) {
		out, err := exec.Command("g++", "-std=c++20", "-O2", "-march=x86-64", flag, "-fsyntax-only", "plant.cpp").CombinedOutput()
		return string(out), err
	}
	if out, err := check("-Wall"); err != nil { // else the refusals below could have another reason
		t.Errorf("the flags of core.go: %v\n%s", err, out)
	}
	for _, flag := range []string{"-march=x86-64-v3", "-mfma", "-ffast-math"} {
		out, err := check(flag)
		if err == nil || !strings.Contains(out, "the plant must be compiled without fused multiply-add and fast math") {
			t.Errorf("%s: %v\n%s", flag, err, out)
		}
	}
}

// plant-model "A missing compiler is named".
func TestNoCompiler(t *testing.T) {
	cmd := exec.Command("go", "build", "-o", os.DevNull, "../../cmd/asil")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "asil_needs_a_C_plus_plus_compiler") || bytes.Count(out, []byte("\n")) > 2 {
		t.Errorf("without cgo: %v, want one error that names the C++ compiler\n%s", err, out)
	}
}

// A list that does not fit is refused, and nothing is read past its end.
func TestMalformedLists(t *testing.T) {
	text, err := os.ReadFile("testdata/checks/emisar-d4v2_plant-lvp.txt")
	if err != nil {
		t.Fatal(err)
	}
	lists := map[string]words{}
	for line := range strings.Lines(string(text)) {
		if f := strings.Fields(line); f[0] == "light" || f[0] == "cell" {
			for _, s := range f[2:] {
				v, _ := strconv.ParseFloat(s, 64)
				lists[f[0]] = append(lists[f[0]], v)
			}
		}
	}
	light, cell := lists["light"], lists["cell"]
	if newCoreOf(light, cell, 1, 25, 0) == nil {
		t.Fatal("the lists themselves are refused")
	}
	other := func(w words) words { w = slices.Clone(w); w[0]++; return w }
	for name, l := range map[string][2]words{
		"another version": {other(light), cell}, "another version of the cell": {light, other(cell)},
		"light too long": {append(slices.Clone(light), 1), cell}, "cell too long": {light, append(slices.Clone(cell), 1)},
	} {
		if newCoreOf(l[0], l[1], 1, 25, 0) != nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for n := range light {
		if newCoreOf(slices.Clone(light[:n]), cell, 1, 25, 0) != nil {
			t.Errorf("light cut to %d numbers: accepted", n)
		}
	}
	for n := range cell {
		if newCoreOf(light, slices.Clone(cell[:n]), 1, 25, 0) != nil {
			t.Errorf("cell cut to %d numbers: accepted", n)
		}
	}
}
