// SPDX-License-Identifier: GPL-3.0-or-later

package suite

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/golden"
	"github.com/zeroflow/anduril-sil/internal/invariant"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// fakeSuite is a suite for the fake firmware, which has no dbg.state: never
// stuck fails on every scenario (a scripted known violation), level zero
// holds on every scenario (no dbg.level frames).
//
//   - known issue never_stuck/a: matches, reported known
//   - known issue level_zero/b: does not occur, reported stale
//   - replay blind (level_zero, holds on both builds): replay_blind
//   - replay broken: the firmware callback fails for its patch: patch_failed
func fakeSuite(t *testing.T) (*Suite, Options) {
	t.Helper()
	root := t.TempDir()
	files := baseTree()
	files["suite/patches/broken.patch"] = ""
	files["suite/known-issues.toml"] = `[[issue]]
target = "fake"
scenario = "a"
invariant = "never_stuck"
reason = "the fake firmware has no UI states"
reference = "fake_fw.c"
[[issue]]
target = "fake"
scenario = "b"
invariant = "level_zero"
reason = "never happens"
reference = "x"
`
	files["suite/replays/blind.toml"] = `target = "fake"
scenario = "a"
invariant = "level_zero"
patch = "p.patch"
direction = "forward"
bug = "lock"
reference = "test"
`
	files["suite/replays/broken.toml"] = `target = "fake"
scenario = "b"
invariant = "never_stuck"
patch = "broken.patch"
direction = "reverse"
bug = "patched"
reference = "test"
`
	writeTree(t, root, files)
	s, err := Load(root, "fake", "host", []string{"host"})
	if err != nil {
		t.Fatal(err)
	}
	repo := fwtest.RepoRoot(t)
	light, _, err := plant.Library{Root: repo}.Light("hank/emisar-d3aa")
	if err != nil {
		t.Fatal(err)
	}
	fw := fwtest.Firmware(t, "fake", false)
	opt := Options{
		Light:   &light,
		Library: plant.Library{Root: repo},
		Jobs:    2,
		Firmware: func(_ context.Context, p *PatchRef) (string, error) {
			if p != nil && filepath.Base(p.File) == "broken.patch" {
				return "", errors.New("patch broken.patch (reverse) does not apply to abc: rejected in ui/x.c")
			}
			return fw, nil
		},
	}
	return s, opt
}

func find(v *Verdict, kind, scen, name string) *Result {
	for i, c := range v.Checks {
		if c.Kind == kind && c.Scenario == scen && c.Name == name {
			return &v.Checks[i]
		}
	}
	return nil
}

func TestRunFake(t *testing.T) {
	s, opt := fakeSuite(t)
	out := t.TempDir()
	opt.UpdateGolden = true // a has golden = true, no golden yet
	v, err := s.Run(context.Background(), out, opt)
	if err != nil {
		t.Fatal(err)
	}
	if c := find(v, KindInvariant, "a", invariant.NeverStuck); c == nil || c.Status != StatusKnown {
		t.Errorf("never_stuck/a: %+v, want known", c)
	}
	if c := find(v, KindInvariant, "b", invariant.NeverStuck); c == nil || c.Status != StatusFail {
		t.Errorf("never_stuck/b: %+v, want fail (no known issue)", c)
	}
	if c := find(v, KindKnown, "a", invariant.NeverStuck); c == nil || c.Status != StatusKnown {
		t.Errorf("known issue a: %+v", c)
	}
	if c := find(v, KindKnown, "b", invariant.LevelZero); c == nil || c.Status != StatusStale {
		t.Errorf("known issue b: %+v, want stale", c)
	}
	if c := find(v, KindInvariant, "b", invariant.AuxChatter); c == nil {
		t.Errorf("b is marked chatter but has no chatter check")
	}
	if c := find(v, KindInvariant, "a", invariant.AuxChatter); c != nil {
		t.Errorf("a is not marked chatter: %+v", c)
	}
	if c := find(v, KindReplay, "a", "blind"); c == nil || c.Status != StatusFail || c.Code != "replay_blind" ||
		c.Replay.Lock == nil || c.Replay.Patched == nil || c.Replay.Lock.Status != invariant.Pass || c.Replay.Patched.Status != invariant.Pass {
		t.Errorf("blind replay: %+v", c)
	}
	if c := find(v, KindReplay, "b", "broken"); c == nil || c.Status != StatusFail || c.Code != "patch_failed" || !strings.Contains(c.Msg, "ui/x.c") {
		t.Errorf("broken replay: %+v", c)
	}
	if c := find(v, KindGolden, "a", "golden"); c == nil || c.Code != "updated" || len(v.Updated) != 1 {
		t.Errorf("golden a: %+v updated %v", c, v.Updated)
	}
	if find(v, KindGolden, "b", "golden") != nil {
		t.Error("b has no golden flag")
	}
	// counts: the known-issue entry does not count twice
	if v.Counts.Known != 1 || v.Counts.Failed == 0 {
		t.Errorf("counts %+v", v.Counts)
	}
	for _, f := range []string{"verdict.json", "junit.xml", "summary.md", "traces/a.ndjson", "traces/b.ndjson"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Error(err)
		}
	}

	// the golden now exists: a second run matches it
	v2, err := s.Run(context.Background(), t.TempDir(), Options{Light: opt.Light, Library: opt.Library, Firmware: opt.Firmware})
	if err != nil {
		t.Fatal(err)
	}
	if c := find(v2, KindGolden, "a", "golden"); c == nil || c.Status != StatusPass || c.Code != "" {
		t.Errorf("golden a second run: %+v", c)
	}
}

// golden-traces "Update one backend"; every report names the backend.
func TestRunGoldensPerBackend(t *testing.T) {
	s, opt := fakeSuite(t)
	opt.UpdateGolden = true
	if _, err := s.Run(context.Background(), t.TempDir(), opt); err != nil {
		t.Fatal(err)
	}
	host := filepath.Join(s.Root, "suite", "fake", "golden", "a.ndjson")
	if err := os.WriteFile(host, []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Backend, s.Goldens = "avr", goldenDirAVR
	out := t.TempDir()
	v, err := s.Run(context.Background(), out, opt)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Updated) != 1 || v.Updated[0] != "suite/fake/golden-avr/a.ndjson" {
		t.Errorf("updated %v, want the golden of the AVR backend", v.Updated)
	}
	if b, _ := os.ReadFile(host); string(b) != "other\n" {
		t.Error("the update for avr rewrote the golden of the host build")
	}
	for f, want := range map[string]string{"verdict.json": `"backend": "avr"`, "junit.xml": `name="sil fake avr"`, "summary.md": "## SIL fake (avr) @"} {
		if b, _ := os.ReadFile(filepath.Join(out, f)); !strings.Contains(string(b), want) {
			t.Errorf("%s does not name the backend (%s)", f, want)
		}
	}
}

// "Suite in yasimavr": no golden check, and the reports say so.
func TestRunWithoutGoldens(t *testing.T) {
	s, opt := fakeSuite(t)
	s.Backend, s.Goldens = "yasimavr", ""
	out := t.TempDir()
	v, err := s.Run(context.Background(), out, opt)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Checks {
		if c.Kind == KindGolden {
			t.Errorf("golden check %+v", c)
		}
	}
	for f, want := range map[string]string{"verdict.json": `"goldens": "not compared"`, "summary.md": "Goldens: not compared on this backend."} {
		if b, _ := os.ReadFile(filepath.Join(out, f)); !strings.Contains(string(b), want) {
			t.Errorf("%s lacks %s", f, want)
		}
	}
}

// Two runs give byte-identical reports and traces; the JUnit parses with
// one case per check.
func TestRunDeterministic(t *testing.T) {
	s, opt := fakeSuite(t)
	o1, o2 := t.TempDir(), t.TempDir()
	v, err := s.Run(context.Background(), o1, opt)
	if err != nil {
		t.Fatal(err)
	}
	opt.Jobs = 1
	if _, err := s.Run(context.Background(), o2, opt); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"verdict.json", "junit.xml", "summary.md", "traces/a.ndjson", "traces/b.ndjson"} {
		a, _ := os.ReadFile(filepath.Join(o1, f))
		b, _ := os.ReadFile(filepath.Join(o2, f))
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs (or is empty)", f)
		}
		for _, d := range []string{o1, s.Root} {
			if bytes.Contains(a, []byte(d)) {
				t.Errorf("%s holds the absolute path %s", f, d)
			}
		}
	}
	b, _ := os.ReadFile(filepath.Join(o1, "junit.xml"))
	var js jSuite
	if err := xml.Unmarshal(b, &js); err != nil {
		t.Fatal(err)
	}
	fails := 0
	for _, c := range v.Checks {
		if c.Status == StatusFail || c.Status == StatusStale {
			fails++
		}
	}
	if js.Tests != len(v.Checks) || len(js.Cases) != len(v.Checks) || js.Failures != fails {
		t.Errorf("junit tests %d cases %d failures %d; checks %d fails %d", js.Tests, len(js.Cases), js.Failures, len(v.Checks), fails)
	}
	for _, c := range js.Cases {
		if c.Failure != nil && c.Failure.Body == "" {
			t.Errorf("failed case %s/%s carries no report", c.Class, c.Name)
		}
	}
}

func TestRunOnly(t *testing.T) {
	s, opt := fakeSuite(t)
	opt.Only = "a"
	v, err := s.Run(context.Background(), t.TempDir(), opt)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Checks {
		if c.Scenario != "a" {
			t.Errorf("--only a ran %s/%s/%s", c.Kind, c.Scenario, c.Name)
		}
	}
	if find(v, KindReplay, "a", "blind") == nil {
		t.Error("--only a skipped the scenario's replay")
	}
	opt.Only = "broken"
	v, err = s.Run(context.Background(), t.TempDir(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Checks) != 1 || v.Checks[0].Name != "broken" {
		t.Errorf("--only broken: %+v", v.Checks)
	}
}

func TestInvalidReplayReported(t *testing.T) {
	s, opt := fakeSuite(t)
	s.Invalid = []InvalidReplay{{Name: "bad", File: "suite/replays/bad.toml", Field: "invariant", Msg: `"x" is not an invariant`}}
	s.Replays = nil
	opt.Only = "bad"
	v, err := s.Run(context.Background(), t.TempDir(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if c := find(v, KindReplay, "", "bad"); c == nil || c.Code != "invalid_replay" || !strings.Contains(c.Msg, "suite/replays/bad.toml: invariant") {
		t.Errorf("%+v", v.Checks)
	}
}

// Summary order: counts, failures (golden with channels), known issues.
func TestSummaryOrder(t *testing.T) {
	k := KnownIssue{Target: "t", Scenario: "chatter", Invariant: invariant.AuxChatter, Reason: "open upstream bug", Reference: "replay aux-chatter-canary"}
	v := &Verdict{Target: "t", Commit: "0123456789abcdef", Updated: []string{}, Checks: []Result{
		{Kind: KindKnown, Scenario: "chatter", Name: invariant.AuxChatter, Status: StatusKnown, Known: &k},
		{Kind: KindGolden, Scenario: "ramp", Name: "golden", Status: StatusFail, Code: "mismatch",
			Golden: &golden.Result{Status: "mismatch", Mismatch: &golden.Mismatch{Channels: []string{"reg.dac0_data"}, Want: []string{"w"}, Got: []string{"g"}}}},
		{Kind: KindInvariant, Scenario: "chatter", Name: invariant.AuxChatter, Status: StatusKnown},
		{Kind: KindInvariant, Scenario: "ramp", Name: invariant.LevelZero, Status: StatusPass},
	}}
	finish(v)
	s := Summary(v)
	iCounts, iFail, iChan, iKnown := strings.Index(s, "| passed"), strings.Index(s, "### Failures"), strings.Index(s, "reg.dac0_data"), strings.Index(s, "### Known issues")
	if !(iCounts >= 0 && iCounts < iFail && iFail < iChan && iChan < iKnown) {
		t.Errorf("order wrong:\n%s", s)
	}
	if !strings.Contains(s, "open upstream bug (replay aux-chatter-canary)") || !strings.Contains(s, "| 1 | 1 | 1 | 0 |") || !strings.Contains(s, "@ 0123456789ab") {
		t.Errorf("content:\n%s", s)
	}
}
