// SPDX-License-Identifier: GPL-3.0-or-later

// Package recordings reads the recordings of real lights that the web page lays under the
// sim: docs/hardware-checks/recordings.toml and the CSV files of bin/luxlog.py it names.
package recordings

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/control"
)

const dir = "docs/hardware-checks"

// Columns of a recording's rows.
var Columns = []string{"t_s", "light_pct", "lux", "head_c", "air_c"}

type entry struct {
	ID      string   `toml:"id"`
	Light   string   `toml:"light"`
	File    string   `toml:"file"`
	Doc     string   `toml:"doc"`
	Title   string   `toml:"title"`
	Date    string   `toml:"date"`
	Note    string   `toml:"note"`
	Level   *int     `toml:"level"`
	StartS  *float64 `toml:"start_s"`
	EndS    *float64 `toml:"end_s"`
	DarkLux float64  `toml:"dark_lux"`
	RefAtS  *float64 `toml:"ref_at_s"`
}

func (e *entry) info() control.RecordingInfo {
	return control.RecordingInfo{ID: e.ID, Title: e.Title, Date: e.Date, Level: e.Level, StartS: e.StartS, EndS: e.EndS, Note: e.Note, Doc: e.Doc}
}

func failed(path string, err error) error {
	return apperr.Infra("recordings_failed", fmt.Sprintf("cannot use %s: %v", path, err), map[string]any{"path": path})
}

func load(root, light string) ([]entry, error) {
	path := filepath.Join(root, dir, "recordings.toml")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, failed(path, err)
	}
	var file struct {
		Recording []entry `toml:"recording"`
	}
	dec := toml.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return nil, failed(path, err)
	}
	var out []entry
	for _, e := range file.Recording {
		if e.ID == "" || e.Light == "" || e.File != filepath.Base(e.File) {
			return nil, failed(path, fmt.Errorf("recording %q needs id, light and a file name", e.ID))
		}
		if e.Light == light {
			out = append(out, e)
		}
	}
	return out, nil
}

// List returns the recordings of a light model, in the order of the file; never nil.
func List(root, light string) ([]control.RecordingInfo, error) {
	entries, err := load(root, light)
	if err != nil {
		return nil, err
	}
	out := []control.RecordingInfo{}
	for _, e := range entries {
		out = append(out, e.info())
	}
	return out, nil
}

// Load returns recording id of a light model, its time counted from the start of the run.
func Load(root, light, id string) (control.Recording, error) {
	entries, err := load(root, light)
	if err != nil {
		return control.Recording{}, err
	}
	for i := range entries {
		if entries[i].ID == id {
			return read(filepath.Join(root, dir, "data", entries[i].File), &entries[i])
		}
	}
	return control.Recording{}, apperr.Failed("unknown_recording", fmt.Sprintf("no recording %q of this light", id),
		map[string]any{"id": id, "light": light})
}

func read(path string, e *entry) (control.Recording, error) {
	rec := control.Recording{RecordingInfo: e.info(), DarkLux: e.DarkLux, Columns: Columns, Samples: [][5]*float64{}}
	f, err := os.Open(path)
	if err != nil {
		return rec, failed(path, err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return rec, failed(path, err)
	}
	if len(rows) == 0 || len(rows[0]) < 2 || rows[0][0] != "t_s" || rows[0][1] != "lux" {
		return rec, failed(path, fmt.Errorf("the header is not t_s,lux,..."))
	}
	start := 0.0
	if e.StartS != nil {
		start = *e.StartS
	}
	for n, row := range rows[1:] {
		var s [5]*float64
		for i, to := range []int{0, 2, 3, 4} { // t_s, lux, head_c, ambient_c
			if i >= len(row) || row[i] == "" {
				continue
			}
			v, err := strconv.ParseFloat(row[i], 64)
			if err != nil {
				return rec, failed(path, fmt.Errorf("row %d: %w", n+2, err))
			}
			s[to] = &v
		}
		if s[0] == nil {
			return rec, failed(path, fmt.Errorf("row %d has no time", n+2))
		}
		if e.EndS != nil && *s[0] > *e.EndS {
			break
		}
		*s[0] = round(*s[0]-start, 1e3)
		rec.Samples = append(rec.Samples, s)
	}
	if e.StartS == nil {
		return rec, nil
	}
	refAt := 1.0
	if e.RefAtS != nil {
		refAt = *e.RefAtS
	}
	for _, s := range rec.Samples {
		if *s[0] >= refAt && s[2] != nil {
			rec.RefLux = s[2]
			break
		}
	}
	if rec.RefLux == nil || *rec.RefLux <= e.DarkLux {
		return rec, failed(path, fmt.Errorf("no light %g s after the start", refAt))
	}
	for i := range rec.Samples {
		if lux := rec.Samples[i][2]; lux != nil {
			pct := round((*lux-e.DarkLux)/(*rec.RefLux-e.DarkLux)*100, 100)
			rec.Samples[i][1] = &pct
		}
	}
	return rec, nil
}

func round(v, k float64) float64 { return math.Round(v*k)/k + 0 } // + 0: no "-0"
