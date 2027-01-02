// SPDX-License-Identifier: GPL-3.0-or-later

// Command browserdata writes what the browser core and its page need to know of the lights and cells: DIR/data.json,
// and the recordings of real lights as DIR/recordings/ID.json.
//
//	go run ./cmd/browserdata build/browser/site
//
// Models are read and checked here only, by the code that asil uses; the core gets them as the same
// lists of numbers as asil's own plant.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/recordings"
	"github.com/zeroflow/anduril-sil/internal/supervisor"
)

type light struct {
	Target string `json:"target"`
	// Board is the light's line in backend/boards.def, "" for a light that the fork's own table has.
	Board string `json:"board"`
	// Registers are the output channels that the plant reads, in the order of its numbers.
	Registers []string  `json:"registers"`
	Model     []float64 `json:"model"`
	Cells     []string  `json:"cells"` // those that fit
	Cell      string    `json:"cell"`  // that it starts with

	plant.Anduril
	Dither *plant.Dither `json:"dither"` // null for a light whose plant reads registers only

	// for the page
	Catalog control.Catalog `json:"catalog"`
	Aux     *plant.Aux      `json:"aux"`
	AuxPWM  *plant.AuxPWM   `json:"aux_pwm"`
	Aux1    *plant.Aux1     `json:"aux1"`
}

type data struct {
	Lights []light              `json:"lights"`
	Cells  map[string][]float64 `json:"cells"`
	// what a scenario starts with unless it says otherwise
	SOC     float64 `json:"soc"`
	Ambient float64 `json:"ambient"`
	// Values are the channels of the plant's values, in the order of plant.h.
	Values []string `json:"values"`
	Inputs int      `json:"inputs"` // how many of them are inputs of the firmware
}

func collect(root string) (*data, error) {
	lib := plant.Library{Root: root}
	lights, err := lib.Lights()
	if err != nil {
		return nil, err
	}
	cells, err := lib.Batteries()
	if err != nil {
		return nil, err
	}
	others := []control.CatalogOther{}
	for _, l := range lights {
		others = append(others, control.CatalogOther{ID: l.ID, Name: l.Name, Target: l.Target, Running: []control.CatalogRunning{}})
	}
	boards, err := os.ReadFile(filepath.Join(root, "backend", "boards.def"))
	if err != nil {
		return nil, err
	}
	d := &data{Cells: map[string][]float64{}, SOC: plant.DefaultSOC, Ambient: plant.DefaultAmbient}
	d.Values, d.Inputs = plant.ValueChannels()
	for _, c := range cells {
		d.Cells[c.ID] = c.Numbers()
	}
	for i := range lights {
		l := &lights[i]
		led, err := lib.LED(l.LED.Model)
		if err != nil {
			return nil, err
		}
		if l.Anduril == nil {
			return nil, fmt.Errorf("%s has no [anduril]", l.ID)
		}
		recs, err := recordings.List(root, l.ID)
		if err != nil {
			return nil, err
		}
		out := light{Target: l.Target, Registers: l.Outputs(), Model: l.Numbers(&led), Cell: l.Battery.Default,
			Anduril: *l.Anduril, Dither: l.Dither, Aux: l.Aux, AuxPWM: l.AuxPWM, Aux1: l.Aux1,
			Catalog: control.Catalog{Light: supervisor.Describe(l, &led), Cells: supervisor.CellsFor(l, cells), Lights: others, Recordings: recs}}
		for _, ch := range out.Registers {
			if strings.HasPrefix(ch, "pwm.") && l.Dither == nil {
				return nil, fmt.Errorf("%s reads %s and has no [dither]", l.ID, ch)
			}
		}
		for _, c := range cells {
			if l.Takes(&c) {
				out.Cells = append(out.Cells, c.ID)
			}
		}
		for line := range strings.Lines(string(boards)) {
			if rest, ok := strings.CutPrefix(line, l.Target+" "); ok {
				out.Board = strings.TrimSpace(rest)
			}
		}
		d.Lights = append(d.Lights, out)
	}
	return d, nil
}

func write(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func run(dir string) error {
	d, err := collect(".")
	if err != nil {
		return err
	}
	recs := filepath.Join(dir, "recordings")
	if err := os.MkdirAll(recs, 0o755); err != nil {
		return err
	}
	for _, l := range d.Lights {
		for _, r := range l.Catalog.Recordings {
			rec, err := recordings.Load(".", l.Catalog.Light.ID, r.ID)
			if err != nil {
				return err
			}
			if err := write(filepath.Join(recs, r.ID+".json"), rec); err != nil {
				return err
			}
		}
	}
	return write(filepath.Join(dir, "data.json"), d)
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: browserdata DIR")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "browserdata:", err)
		os.Exit(1)
	}
}
