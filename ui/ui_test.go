// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"io/fs"
	"path"
	"strings"
	"testing"
)

// The page must work without the network and under the policy of docs/web-api.md: no external
// address, no inline style, and no DOM built from strings.
func TestPageIsSelfContained(t *testing.T) {
	const svg = `"http://www.w3.org/2000/svg"` // a name, never fetched
	banned := []string{"http://", "https://", "style=\"", "<style", "innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "new Function", "@import", "@font-face"}
	seen := 0
	err := fs.WalkDir(FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		seen++
		raw, err := fs.ReadFile(FS(), name)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(raw), "\n") {
			line = strings.ReplaceAll(line, svg, "")
			for _, b := range banned {
				if strings.Contains(line, b) {
					t.Errorf("%s:%d has %q", name, i+1, b)
				}
			}
		}
		if ext := path.Ext(name); ext != ".js" && ext != ".css" && ext != ".html" {
			t.Errorf("unexpected file %s", name)
		}
		if !strings.Contains(string(raw), "SPDX-License-Identifier: GPL-3.0-or-later") {
			t.Errorf("%s has no licence line", name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen < 10 {
		t.Errorf("only %d files embedded", seen)
	}
}
