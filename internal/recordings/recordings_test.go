// SPDX-License-Identifier: GPL-3.0-or-later

package recordings

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// Every entry names a light and a page that exist, its file loads, and its start is where
// the light comes on: dark or dimmer before, near 100 % right after.
func TestShippedRecordings(t *testing.T) {
	root := fwtest.RepoRoot(t)
	lights, err := plant.Library{Root: root}.Lights()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	files := 0
	for _, l := range lights {
		infos, err := List(root, l.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range infos {
			files++
			if seen[info.ID] || info.Title == "" || info.Date == "" {
				t.Errorf("%s: twice, or without title or date", info.ID)
			}
			seen[info.ID] = true
			if _, err := os.Stat(filepath.Join(root, info.Doc)); err != nil {
				t.Error(err)
			}
			rec, err := Load(root, l.ID, info.ID)
			if err != nil {
				t.Errorf("%s: %v", info.ID, err)
				continue
			}
			if len(rec.Samples) < 50 {
				t.Errorf("%s: %d rows", info.ID, len(rec.Samples))
			}
			if info.StartS == nil {
				if rec.RefLux != nil || rec.Samples[5][1] != nil || *rec.Samples[0][0] < 0 {
					t.Errorf("%s: percent or a shifted time without a start", info.ID)
				}
				continue
			}
			if info.ID == "x4-turbo-run1" {
				continue // no valid light around its start
			}
			for _, s := range rec.Samples {
				switch {
				case s[1] == nil:
				case *s[0] > -3 && *s[0] < -1 && *s[1] > 90:
					t.Errorf("%s: %g %% at %g s, before the start", info.ID, *s[1], *s[0])
				case *s[0] >= 1 && *s[0] < 3 && (*s[1] < 85 || *s[1] > 105):
					t.Errorf("%s: %g %% at %g s, right after the start", info.ID, *s[1], *s[0])
				}
			}
		}
	}
	// the page must offer every recording there is, and no prediction
	all, _ := filepath.Glob(filepath.Join(root, dir, "data", "*-20[0-9][0-9]-*.csv"))
	if files != len(all) {
		t.Errorf("%d recordings listed, %d files", files, len(all))
	}
}

func TestLoadErrors(t *testing.T) {
	code := func(err error) string {
		var ae *apperr.Error
		if errors.As(err, &ae) {
			return ae.Code
		}
		return ""
	}
	if _, err := Load(fwtest.RepoRoot(t), "emisar-d1v2-nofet", "x4-turbo-run3"); code(err) != "unknown_recording" {
		t.Errorf("another light's recording: %v", err)
	}
	if _, err := List(t.TempDir(), "x"); code(err) != "recordings_failed" {
		t.Errorf("no file: %v", err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(root, dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("recordings.toml", "[[recording]]\nid = \"a\"\nlight = \"l\"\nfile = \"a.csv\"\nstart_s = 2.0\nend_s = 5.0\ndark_lux = 1.0\n")
	write("data/a.csv", "t_s,lux,head_c,ambient_c,marker\n0,1,,,\n3,11,20,21,\n4,6,,21,x\n6,1,,,\n")
	rec, err := Load(root, "l", "a")
	if err != nil || len(rec.Samples) != 3 || *rec.RefLux != 11 {
		t.Fatalf("%+v, %v", rec, err)
	}
	if s := rec.Samples; *s[0][0] != -2 || *s[0][1] != 0 || *s[1][1] != 100 || *s[2][1] != 50 || s[2][3] != nil || *s[2][4] != 21 {
		t.Errorf("rows %v", s)
	}
	write("data/a.csv", "t_s,lux\n0,1\n3,x\n")
	if _, err := Load(root, "l", "a"); code(err) != "recordings_failed" || !strings.Contains(err.Error(), "row 3") {
		t.Errorf("bad number: %v", err)
	}
	write("recordings.toml", "[[recording]]\nid = \"a\"\nlight = \"l\"\nfile = \"../a.csv\"\n")
	if _, err := List(root, "l"); code(err) != "recordings_failed" {
		t.Errorf("a path as file: %v", err)
	}
}
