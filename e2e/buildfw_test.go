// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// A one-line change to a D3AA comment, and the same change written the other
// way round (applied with --reverse it makes the same edit).
const (
	patchFwd = `--- a/hw/hank/emisar-d3aa/anduril.h
+++ b/hw/hank/emisar-d3aa/anduril.h
@@ -1,3 +1,3 @@
-// Emisar D3AA config options for Anduril
+// Emisar D3AA config options for Anduril (patched)
 // Copyright (C) 2023-2026 thefreeman, Selene ToyKeeper
 // SPDX-License-Identifier: GPL-3.0-or-later
`
	patchRev = `--- a/hw/hank/emisar-d3aa/anduril.h
+++ b/hw/hank/emisar-d3aa/anduril.h
@@ -1,3 +1,3 @@
-// Emisar D3AA config options for Anduril (reversed)
+// Emisar D3AA config options for Anduril
 // Copyright (C) 2023-2026 thefreeman, Selene ToyKeeper
 // SPDX-License-Identifier: GPL-3.0-or-later
`
	patchBad = `--- a/hw/hank/emisar-d3aa/anduril.h
+++ b/hw/hank/emisar-d3aa/anduril.h
@@ -1,3 +1,3 @@
-// a line that is not there
+// something else
 // Copyright (C) 2023-2026 thefreeman, Selene ToyKeeper
 // SPDX-License-Identifier: GPL-3.0-or-later
`
)

func buildFW(t *testing.T, args ...string) (bin, stderr string, err error) {
	t.Helper()
	cmd := exec.Command(filepath.Join(fwtest.RepoRoot(t), "bin", "build-fw.sh"), args...)
	var se strings.Builder
	cmd.Stderr = &se
	out, err := cmd.Output()
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	return lines[len(lines)-1], se.String(), err
}

// task 3.1: forward and reverse patched builds sit next to the plain build,
// each with its own directory and record; a patch that does not apply fails
// naming the file and leaves no executable.
func TestBuildFWPatch(t *testing.T) {
	plain := fwtest.Firmware(t, "hank/emisar-d3aa", false)
	before, err := os.Stat(plain)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	fwd, rev, bad := write("fwd.patch", patchFwd), write("rev.patch", patchRev), write("bad.patch", patchBad)

	check := func(bin, wantSuffix, wantLine, wantDir string) {
		t.Helper()
		if !strings.HasSuffix(filepath.Dir(bin), wantSuffix) || filepath.Dir(filepath.Dir(bin)) != filepath.Dir(filepath.Dir(plain)) {
			t.Errorf("binary %s: want a sibling of %s ending in %s", bin, filepath.Dir(plain), wantSuffix)
		}
		rec, err := os.ReadFile(filepath.Join(filepath.Dir(bin), "build-record.txt"))
		if err != nil || !strings.Contains(string(rec), wantLine) || !strings.HasSuffix(strings.TrimSpace(string(rec)), wantDir) {
			t.Errorf("record %q: want a patch line with %s, direction %s", rec, wantLine, wantDir)
		}
		src, err := os.ReadFile(filepath.Join(filepath.Dir(bin), "src", "hw", "hank", "emisar-d3aa", "anduril.h"))
		if err != nil || !strings.Contains(string(src), "Anduril (patched)") && !strings.Contains(string(src), "Anduril (reversed)") {
			t.Errorf("patched source not changed: %v", err)
		}
	}
	bin, se, err := buildFW(t, "hank/emisar-d3aa", "--patch", fwd)
	if err != nil {
		t.Fatalf("forward: %v\n%s", err, se)
	}
	check(bin, "emisar-d3aa+p"+sha8(t, fwd), "patch fwd.patch sha256:", "forward")

	bin, se, err = buildFW(t, "hank/emisar-d3aa", "--patch", rev, "--reverse")
	if err != nil {
		t.Fatalf("reverse: %v\n%s", err, se)
	}
	check(bin, "emisar-d3aa+p"+sha8(t, rev)+"-r", "patch rev.patch sha256:", "reverse")

	after, err := os.Stat(plain)
	if err != nil || !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("the plain build changed (%v)", err)
	}

	bin, se, err = buildFW(t, "hank/emisar-d3aa", "--patch", bad)
	if err == nil {
		t.Fatalf("a non-applying patch built %s", bin)
	}
	if !strings.Contains(se, "does not apply") || !strings.Contains(se, "hw/hank/emisar-d3aa/anduril.h") {
		t.Errorf("stderr does not name the rejected file:\n%s", se)
	}
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(filepath.Dir(plain)), "emisar-d3aa+p"+sha8(t, bad)+"*", "anduril-host"))
	if len(matches) != 0 {
		t.Errorf("a failed patch left an executable: %v", matches)
	}
}

func sha8(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("sha256sum", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out[:8])
}
