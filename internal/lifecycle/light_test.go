// SPDX-License-Identifier: GPL-3.0-or-later

package lifecycle

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/instance"
)

// An instance with a page keeps one EEPROM per light; without a page another target is refused as
// ever. --fresh-eeprom erases that of its target only.
func TestEEPROMPerLight(t *testing.T) {
	isolate(t)
	p, _ := instance.PathsFor("a")
	file := func(target string) string {
		t.Helper()
		f, err := instance.EEPROMFor(p, target)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	if err := bindEEPROM(p, "hank/one", false, true); err != nil {
		t.Fatal(err)
	}
	one, two := file("hank/one"), file("hank/two")
	if one != p.EEPROM() || two != filepath.Join(p.StateDir, "eeprom-hank_two.bin") {
		t.Errorf("files %s and %s", one, two)
	}
	for _, f := range []string{one, two} {
		if err := os.WriteFile(f, []byte{1}, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := bindEEPROM(p, "hank/two", false, false); code(err) != "target_mismatch" {
		t.Errorf("another target without a page: %v", err)
	}
	if err := bindEEPROM(p, "hank/two", false, true); err != nil || file("hank/one") != one || file("hank/two") != two {
		t.Errorf("another target with a page: %v", err)
	}
	if err := bindEEPROM(p, "hank/one", true, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(one); !os.IsNotExist(err) {
		t.Errorf("--fresh-eeprom kept its EEPROM: %v", err)
	}
	if _, err := os.Stat(two); err != nil {
		t.Errorf("--fresh-eeprom of one light erased the other's: %v", err)
	}
}

// --fresh-eeprom erases the EEPROM of its own target and keeps those of all other lights, whichever
// of them identity.json names, with a page and without one.
func TestFreshEEPROMKeepsOtherLights(t *testing.T) {
	for _, web := range []bool{true, false} {
		t.Run(fmt.Sprintf("web=%v", web), func(t *testing.T) {
			isolate(t)
			p, _ := instance.PathsFor("a")
			file := func(target string) string {
				t.Helper()
				f, err := instance.EEPROMFor(p, target)
				if err != nil {
					t.Fatal(err)
				}
				return f
			}
			save := func(target string, content byte) {
				t.Helper()
				if err := os.WriteFile(file(target), []byte{content}, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want := func(target string, content ...byte) {
				t.Helper()
				got, err := os.ReadFile(file(target))
				if (err != nil) != (len(content) == 0) || string(got) != string(content) {
					t.Errorf("EEPROM of %s: % x, %v; want % x", target, got, err, content)
				}
			}
			if err := bindEEPROM(p, "hank/one", false, true); err != nil {
				t.Fatal(err)
			}
			save("hank/one", 1)
			save("hank/two", 2)
			save("hank/three", 3)
			if err := bindEEPROM(p, "hank/two", true, web); err != nil {
				t.Fatal(err)
			}
			want("hank/one", 1)
			want("hank/two")
			want("hank/three", 3)
			// without --web the instance now belongs to the new target, as ever
			if id, _, _ := instance.ReadIdentity(p); (id.Target == "hank/two") != !web {
				t.Errorf("identity %q", id.Target)
			}
			// and back again
			save("hank/two", 4)
			if err := bindEEPROM(p, "hank/one", true, web); err != nil {
				t.Fatal(err)
			}
			want("hank/one")
			want("hank/two", 4)
			want("hank/three", 3)
		})
	}
}
