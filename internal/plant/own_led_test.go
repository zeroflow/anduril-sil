// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// ownLEDNumbers are the models of all lights with their own LED, one line each: the hash of the numbers that the physics
// get. testdata/own-led.txt was written before LEDs could be chosen.
func ownLEDNumbers(t *testing.T, resolve func(Library, string) (*Config, error)) string {
	t.Helper()
	lib := Library{Root: fwtest.RepoRoot(t)}
	lights, err := lib.Lights()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for i := range lights {
		cfg, err := resolve(lib, lights[i].Target)
		if err != nil {
			t.Fatal(err)
		}
		var text strings.Builder
		for _, v := range cfg.Light.Numbers(&cfg.LED) {
			fmt.Fprintf(&text, "%x ", v) // exact
		}
		fmt.Fprintf(&b, "%s %x\n", cfg.Light.ID, sha256.Sum256([]byte(text.String())))
	}
	return b.String()
}

const ownLEDFile = "testdata/own-led.txt"

func TestOwnLEDIsUnchanged(t *testing.T) {
	want, err := os.ReadFile(ownLEDFile)
	if err != nil {
		t.Fatal(err)
	}
	for how, resolve := range map[string]func(Library, string) (*Config, error){
		"no LED named": func(l Library, target string) (*Config, error) {
			cfg, _, err := l.Resolve(target, full())
			return cfg, err
		},
		"its own LED named": func(l Library, target string) (*Config, error) {
			light, _, err := l.Light(target)
			if err != nil {
				return nil, err
			}
			ch := full()
			ch.LED = light.LED.Model
			cfg, _, err := l.Resolve(target, ch)
			return cfg, err
		},
	} {
		if got := ownLEDNumbers(t, resolve); got != string(want) {
			t.Errorf("%s: a light with its own LED has other numbers than before LEDs could be chosen.\nWhen its model was changed on purpose, write the new lines into %s:\n%s", how, ownLEDFile, got)
		}
	}
}
