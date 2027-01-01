// SPDX-License-Identifier: GPL-3.0-or-later

package lifecycle

import (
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
