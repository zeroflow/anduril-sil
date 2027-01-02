// SPDX-License-Identifier: GPL-3.0-or-later

// Command ledtable computes LED models (plant/leds/ID.toml) from the points that were read from datasheets and tests
// (plant/leds/raw/ID.toml). A datasheet gives its values for one temperature of the junction; the plant wants them for
// a head at 25 C, where the junction is warmer by its own heat.
//
//	go run ./cmd/ledtable            computes every file that has raw points
//
// plant/README.md says what a raw file holds.
package main

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/zeroflow/anduril-sil/internal/plant"
)

// raw is plant/leds/raw/ID.toml.
type raw struct {
	Schema       int       `toml:"schema"`
	Maker        string    `toml:"maker"`
	HouseBrand   bool      `toml:"house_brand"`
	Type         string    `toml:"type"`
	Variant      string    `toml:"variant"`
	VoltageV     float64   `toml:"voltage_v"`
	RatedA       *float64  `toml:"rated_a"`
	Source       string    `toml:"source"`
	LmPerW       float64   `toml:"lm_per_w"`
	FluxDropPerK float64   `toml:"flux_drop_per_k"`
	Datasheet    *datasht  `toml:"datasheet"`
	Test         *testData `toml:"test"`
}

// origin is the part of plant.LEDSource that the raw file gives; the currents follow from the points.
type origin struct {
	Document   string `toml:"document"`
	Revision   string `toml:"revision"`
	URL        string `toml:"url"`
	Date       string `toml:"date"`
	Conditions string `toml:"conditions"`
	Bin        string `toml:"bin"`
	Destroyed  *bool  `toml:"destroyed"`
}

type datasht struct {
	origin
	TjC       float64   `toml:"tj_c"`        // of the two tables over the current
	RthKPerW  float64   `toml:"rth_k_per_w"` // junction to solder point
	IA        []float64 `toml:"i_a"`
	VfV       []float64 `toml:"vf_v"` // plus VfOffsetV: some charts show the change only
	VfOffsetV float64   `toml:"vf_offset_v"`
	Flux      []float64 `toml:"flux"` // relative; FluxLm is the flux where it is 1
	FluxLm    float64   `toml:"flux_lm"`
	TempC     []float64 `toml:"temp_c"`     // axis of the next two
	VfShiftV  []float64 `toml:"vf_shift_v"` // any zero
	FluxShare []float64 `toml:"flux_share"` // any scale
}

type testData struct {
	origin
	IA     []float64 `toml:"i_a"`
	VfV    []float64 `toml:"vf_v"`
	FluxLm []float64 `toml:"flux_lm"`
}

// at reads a table at x, in straight lines, also beyond its ends.
func at(xs, ys []float64, x float64) float64 {
	i := min(max(sort.SearchFloat64s(xs, x), 1), len(xs)-1)
	return ys[i-1] + (ys[i]-ys[i-1])*((x-xs[i-1])/(xs[i]-xs[i-1]))
}

func round(v float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(v*p) / p
}

// head25 are the datasheet's points for a head at 25 C: the junction is at 25 C plus thermal resistance times the
// power that does not leave as light.
func (d *datasht) head25(lmPerW float64) (vf, flux []float64) {
	for k, i := range d.IA {
		v, lm, tj := 0.0, 0.0, 25.0
		for range 50 {
			v = d.VfV[k] + d.VfOffsetV + at(d.TempC, d.VfShiftV, tj) - at(d.TempC, d.VfShiftV, d.TjC)
			lm = d.Flux[k] * d.FluxLm * (at(d.TempC, d.FluxShare, tj) / at(d.TempC, d.FluxShare, d.TjC))
			tj = 25 + d.RthKPerW*(v*i-lm/lmPerW)
		}
		vf, flux = append(vf, v), append(flux, lm)
	}
	return vf, flux
}

// table is the whole curve. The test gives its shape above the datasheet: it is joined at the last point of that, with
// a constant step in voltage and a factor in light, so that one sample does not move what the maker says.
func (r *raw) table() (ia, vf, flux []float64, sources []plant.LEDSource, err error) {
	source := func(kind string, o origin, from, to float64) plant.LEDSource {
		return plant.LEDSource{Kind: kind, Document: o.Document, Revision: o.Revision, URL: o.URL, Date: o.Date, FromA: from, ToA: to,
			Conditions: o.Conditions, Bin: o.Bin, Destroyed: o.Destroyed}
	}
	end, step, factor := 0.0, 0.0, 1.0
	if d := r.Datasheet; d != nil {
		n := len(d.IA)
		if n < 2 || len(d.VfV) != n || len(d.Flux) != n || len(d.TempC) < 2 || len(d.VfShiftV) != len(d.TempC) || len(d.FluxShare) != len(d.TempC) {
			return nil, nil, nil, nil, fmt.Errorf("the datasheet's tables have different lengths")
		}
		ia = append(ia, d.IA...)
		vf, flux = d.head25(r.LmPerW)
		end = d.IA[n-1]
		sources = append(sources, source(plant.SourceDatasheet, d.origin, 0, end))
	}
	if t := r.Test; t != nil {
		if n := len(t.IA); n < 2 || len(t.VfV) != n || len(t.FluxLm) != n {
			return nil, nil, nil, nil, fmt.Errorf("the test's tables have different lengths")
		}
		if r.Datasheet != nil {
			step = vf[len(vf)-1] - at(t.IA, t.VfV, end)
			factor = flux[len(flux)-1] / at(t.IA, t.FluxLm, end)
		}
		for k, i := range t.IA {
			if i > end {
				ia, vf, flux = append(ia, i), append(vf, t.VfV[k]+step), append(flux, t.FluxLm[k]*factor)
			}
		}
		sources = append(sources, source(plant.SourceTest, t.origin, end, ia[len(ia)-1]))
	}
	if len(ia) == 0 {
		return nil, nil, nil, nil, fmt.Errorf("neither datasheet nor test")
	}
	// Estimates: where a white LED starts to carry current, and light in proportion to the current.
	dies := r.VoltageV / 3
	ia = append([]float64{0, 0.001}, ia...)
	vf = append([]float64{2.35 * dies, 2.45 * dies}, vf...)
	flux = append([]float64{0, flux[0] / ia[2] * 0.001}, flux...)
	for k := range ia {
		vf[k], flux[k] = round(vf[k], 3), round(flux[k], 1)
	}
	return ia, vf, flux, sources, nil
}

func numbers(vs []float64) string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = strconv.FormatFloat(v, 'f', -1, 64)
		if !strings.Contains(out[i], ".") {
			out[i] += ".0"
		}
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// compute gives the LED model of a raw file as TOML.
func compute(id string, text []byte) ([]byte, error) {
	var r raw
	dec := toml.NewDecoder(bytes.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return nil, err
	}
	if r.Schema != plant.Schema {
		return nil, fmt.Errorf("schema must be %d, got %d", plant.Schema, r.Schema)
	}
	ia, vf, flux, sources, err := r.table()
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Computed from raw/%s.toml by `go run ./cmd/ledtable`: change that file, not this one.\n", id)
	b.WriteString("# One LED, bare, with the head at 25 C. The points at 0 and 1 mA are estimates.\n")
	fmt.Fprintf(&b, "schema = %d\nmaker = %q\n", plant.Schema, r.Maker)
	if r.HouseBrand {
		b.WriteString("house_brand = true\n")
	}
	fmt.Fprintf(&b, "type = %q\n", r.Type)
	if r.Variant != "" {
		fmt.Fprintf(&b, "variant = %q\n", r.Variant)
	}
	fmt.Fprintf(&b, "voltage_v = %g\nflux_at = %q\n", r.VoltageV, plant.FluxAtLED)
	if r.RatedA != nil {
		fmt.Fprintf(&b, "rated_a = %g\n", *r.RatedA)
	}
	fmt.Fprintf(&b, "source = %q\n", r.Source)
	fmt.Fprintf(&b, "i_a = %s\nvf_v = %s\nflux_lm = %s\n", numbers(ia), numbers(vf), numbers(flux))
	fmt.Fprintf(&b, "flux_drop_per_k = %g\nlm_per_w = %g\n", r.FluxDropPerK, r.LmPerW)
	for _, s := range sources {
		fmt.Fprintf(&b, "\n[[sources]]\nkind = %q\n", s.Kind)
		for _, x := range [][2]string{{"document", s.Document}, {"revision", s.Revision}, {"url", s.URL}, {"date", s.Date}} {
			if x[1] != "" {
				fmt.Fprintf(&b, "%s = %q\n", x[0], x[1])
			}
		}
		fmt.Fprintf(&b, "from_a = %g\nto_a = %g\n", s.FromA, s.ToA)
		for _, x := range [][2]string{{"conditions", s.Conditions}, {"bin", s.Bin}} {
			if x[1] != "" {
				fmt.Fprintf(&b, "%s = %q\n", x[0], x[1])
			}
		}
		if s.Destroyed != nil {
			fmt.Fprintf(&b, "destroyed = %v\n", *s.Destroyed)
		}
	}
	return []byte(b.String()), nil
}

func run(root string) error {
	files, err := filepath.Glob(filepath.Join(root, plant.DirLEDs, "raw", "*.toml"))
	if err != nil {
		return err
	}
	for _, f := range files {
		id := strings.TrimSuffix(filepath.Base(f), ".toml")
		text, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		out, err := compute(id, text)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		if err := os.WriteFile(filepath.Join(root, plant.DirLEDs, id+".toml"), out, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if err := run("."); err != nil {
		fmt.Fprintln(os.Stderr, "ledtable:", err)
		os.Exit(1)
	}
}
