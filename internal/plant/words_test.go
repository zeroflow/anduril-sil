// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// notPhysics are the fields of a model that the plant's C++ code does not need, and why.
var notPhysics = []string{
	"Light.ID", "Light.Schema", "Light.Brand", "Light.Tier", "Light.TierSource", "Light.Name", "Light.Target", "Light.Source", "Light.LumensBasis", "Light.LED.Model", // names
	"Light.LED.Count", "Light.LED.VoltageV", "Light.Optic", "Light.Channels[].Name", "Light.Measured", "Light.SimpleUI", // for display
	"Light.Anduril", "Light.Dither", // for the browser core
	"Light.Aux", "Light.AuxPWM", "Light.Aux1", "Light.Clamp", // for display and invariants
	"Light.Battery", // which cells fit
	"LED.ID", "LED.Schema", "LED.Source", "LED.Maker", "LED.HouseBrand", "LED.Type", "LED.Variant", "LED.VoltageV", "LED.FluxAt", "LED.RatedA", "LED.RatedFrom", "LED.OnlyFor", "LED.Sources",
	"Battery.ID", "Battery.Schema", "Battery.Source", "Battery.FormFactor",
	"SOC", "Ambient", "SensorOffset", // start values, handed over on their own
}

// Every field of a model is in the lists for the C++ code, or is named above: a new field that
// nobody hands over fails here. Each field is changed in turn, in every light.
func TestWordsAreComplete(t *testing.T) {
	lib := Library{Root: fwtest.RepoRoot(t)}
	lights, err := lib.Lights()
	if err != nil {
		t.Fatal(err)
	}
	missed := map[string]bool{} // field: no light noticed its change
	for i := range lights {
		cfg, _, err := lib.Resolve(lights[i].Target, Choice{SOC: 1, Ambient: 25})
		if err != nil {
			t.Fatal(err)
		}
		all := func() string {
			regs := cfg.Light.Outputs()
			return fmt.Sprint(regs, lightWords(&cfg.Light, &cfg.LED, regs), cellWords(&cfg.Battery))
		}
		was := all()
		var walk func(path string, v reflect.Value)
		touch := func(path string, change, back func()) {
			change()
			if seen := all() != was; seen {
				missed[path] = false
			} else if _, ok := missed[path]; !ok {
				missed[path] = true
			}
			back()
		}
		walk = func(path string, v reflect.Value) {
			if slices.Contains(notPhysics, path) {
				return
			}
			old := reflect.New(v.Type()).Elem()
			old.Set(v)
			set := func(x any) {
				touch(path, func() { v.Set(reflect.ValueOf(x).Convert(v.Type())) }, func() { v.Set(old) })
			}
			switch v.Kind() {
			case reflect.Struct:
				for i := range v.NumField() {
					walk(strings.TrimPrefix(path+"."+v.Type().Field(i).Name, "."), v.Field(i))
				}
			case reflect.Pointer:
				if !v.IsNil() {
					walk(path, v.Elem())
				} else if v.Type().Elem().Kind() == reflect.Float64 {
					x := 0.123
					set(&x)
				} else if v.Type().Elem().Kind() == reflect.Int {
					x := 3
					set(&x)
				}
			case reflect.Slice:
				if v.Len() > 0 {
					walk(path+"[]", v.Index(v.Len()-1))
				}
			case reflect.Map:
				for _, k := range v.MapKeys() {
					old := v.MapIndex(k)
					touch(path, func() { v.SetMapIndex(k, reflect.Value{}) }, func() { v.SetMapIndex(k, old) })
				}
			case reflect.Bool:
				set(!v.Bool())
			case reflect.String:
				set(v.String() + "x")
			case reflect.Float64:
				set(v.Float() + 0.5)
			case reflect.Int:
				set(v.Int() + 1)
			case reflect.Uint:
				set(v.Uint() + 1)
			default:
				t.Fatalf("%s: a %s, which this test does not know", path, v.Kind())
			}
		}
		walk("", reflect.ValueOf(cfg).Elem())
	}
	// c_body and k_head_body count together only, which the loader checks
	for f, m := range missed {
		if m {
			t.Errorf("no light notices a change of %s: add it to words.go and plant.cpp, or to notPhysics", f)
		}
	}
	if len(missed) < 40 {
		t.Errorf("only %d fields were looked at", len(missed))
	}
}
