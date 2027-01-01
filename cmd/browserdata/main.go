// SPDX-License-Identifier: GPL-3.0-or-later

// Command browserdata writes what the browser core needs to know of the lights and cells, as JSON on stdout:
//
//	go run ./cmd/browserdata > build/browser/site/data.json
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

	"github.com/zeroflow/anduril-sil/internal/plant"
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
		out := light{Target: l.Target, Registers: l.Outputs(), Model: l.Numbers(&led), Cell: l.Battery.Default}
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

func main() {
	d, err := collect(".")
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(d)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "browserdata:", err)
		os.Exit(1)
	}
}
