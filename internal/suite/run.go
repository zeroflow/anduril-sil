// SPDX-License-Identifier: GPL-3.0-or-later

package suite

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/zeroflow/anduril-sil/internal/golden"
	"github.com/zeroflow/anduril-sil/internal/invariant"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// Check kinds, in report order.
const (
	KindInvariant = "invariant"
	KindGolden    = "golden"
	KindReplay    = "replay"
	KindKnown     = "known_issue"
)

// Statuses of a check.
const (
	StatusPass          = "pass"
	StatusFail          = "fail"
	StatusKnown         = "known"
	StatusNotApplicable = "not_applicable"
	StatusStale         = "stale" // a known issue whose violation did not occur; fails the suite
)

// Result is one check in the report.
type Result struct {
	Kind     string             `json:"kind"`
	Scenario string             `json:"scenario,omitempty"`
	Name     string             `json:"name"`
	Status   string             `json:"status"`
	Code     string             `json:"code,omitempty"` // stale, golden_missing, patch_failed, invalid_replay, ...
	Msg      string             `json:"msg,omitempty"`
	Verdict  *invariant.Verdict `json:"verdict,omitempty"`
	Golden   *golden.Result     `json:"golden,omitempty"`
	Replay   *ReplayResult      `json:"replay,omitempty"`
	Known    *KnownIssue        `json:"known,omitempty"`
}

// ReplayResult holds both verdicts of a replay.
type ReplayResult struct {
	Replay  Replay             `json:"replay"`
	Lock    *invariant.Verdict `json:"lock,omitempty"`
	Patched *invariant.Verdict `json:"patched,omitempty"`
}

// Counts are the totals of a run.
type Counts struct {
	Passed        int `json:"passed"`
	Known         int `json:"known"`
	Failed        int `json:"failed"`
	NotApplicable int `json:"not_applicable"`
}

// Verdict is verdict.json.
type Verdict struct {
	Target  string   `json:"target"`
	Commit  string   `json:"commit"`
	Backend string   `json:"backend"`
	Goldens string   `json:"goldens,omitempty"` // only where the suite does not compare them
	Counts  Counts   `json:"counts"`
	Updated []string `json:"updated_goldens"`
	Checks  []Result `json:"checks"`
}

// Firmware builds a firmware for the suite: patch nil is the lock commit.
type Firmware func(ctx context.Context, patch *PatchRef) (string, error)

// PatchRef names a patch file and its direction.
type PatchRef struct {
	File    string
	Reverse bool
}

// Options configure a run.
type Options struct {
	Firmware     Firmware
	Light        *plant.Light
	Library      plant.Library // resolves plant blocks
	UpdateGolden bool
	Only         string // run only this scenario (and its replays), or this replay
	Jobs         int    // parallel scenario runs (0: CPU count)
}

// Escape timing.
const (
	escapeRounds  = 5
	escapeWaitMs  = 2000
	unlistedMs    = 5000
	clickPressMs  = 100
	clickGapMs    = 100
	escapeTailMs  = 3000 // after the last action, for the state to settle
	maxEscapeMsTo = 30000
)

// clicks appends N clicks from t (ms) and returns the time after them.
func clicks(ev []scenario.Event, t int64, n int) ([]scenario.Event, int64) {
	for i := 0; i < n; i++ {
		ev = append(ev, scenario.Event{TMs: t, Ch: "button", V: 1}, scenario.Event{TMs: t + clickPressMs, Ch: "button", V: 0})
		t += clickPressMs + clickGapMs
	}
	return ev, t
}

func lastState(lines []scenario.Line) string {
	s := ""
	for _, l := range lines {
		if l.K == "out" && l.Ch == "dbg.state" {
			s = l.S
		}
	}
	return s
}

// run is one scenario run's trace.
type run struct {
	trace []byte
	lines []scenario.Line
	endUs int64
	err   error
}

// playEscaped runs sc, then escape rounds until dbg.state is off_state at
// the end of a round (at most 5 actions): each round re-runs the scenario
// with the escape actions so far, so the run stays one deterministic
// scenario. A listed state gets its action after escapeWaitMs. An unlisted
// state first gets unlistedMs without input (it may be transient, such as
// smooth_povd_state); if the run still ends in it, it gets the default
// action.
func (s *Suite) playEscaped(ctx context.Context, fw string, sc *scenario.Scenario, pc *plant.Config) run {
	esc := s.Manifest.Escape
	base := *sc
	end := sc.EndMs
	var extra []scenario.Event
	t := end // time of the last escape input
	tail := int64(escapeTailMs)
	waited := ""
	var last run
	for actions := 0; ; {
		cur := base
		cur.Events = append(append([]scenario.Event{}, base.Events...), extra...)
		cur.EndMs = t + tail
		var buf bytes.Buffer
		_, err := scenario.Run(ctx, fw, &cur, &buf, scenario.Options{Plant: pc})
		last = run{trace: buf.Bytes(), endUs: end * 1000, err: err}
		if err == nil {
			last.lines, last.err = scenario.ReadTrace(buf.Bytes())
		}
		if last.err != nil {
			return last
		}
		st := lastState(last.lines)
		if st == "off_state" || actions == escapeRounds || cur.EndMs-end > maxEscapeMsTo {
			return last
		}
		action, listed := esc.States[st]
		if !listed {
			if waited != st {
				waited = st
				tail += unlistedMs
				continue
			}
			action = esc.Default
		}
		waited = ""
		t = cur.EndMs + escapeWaitMs
		tail = escapeTailMs
		n, _ := strconv.Atoi(strings.TrimSuffix(action, "C"))
		extra, t = clicks(extra, t, n)
		actions++
	}
}

func (s *Suite) dir() string { return filepath.Join(s.Root, Dir, s.Manifest.Target) }

// LoadScenario reads a scenario of the manifest and resolves its plant.
func (s *Suite) LoadScenario(name string, lib plant.Library) (*scenario.Scenario, *plant.Config, error) {
	sc, err := scenario.Load(filepath.Join(s.dir(), "scenarios", name+".json"))
	if err != nil {
		return nil, nil, err
	}
	if sc.Plant == nil {
		return sc, nil, nil
	}
	pc, _, err := lib.Resolve(s.Manifest.Target, sc.Plant.Choice())
	return sc, pc, err
}

// Run runs the suite and writes the report files to out.
func (s *Suite) Run(ctx context.Context, out string, opt Options) (*Verdict, error) {
	v := &Verdict{Target: s.Manifest.Target, Backend: s.Backend, Updated: []string{}, Checks: []Result{}}
	if s.Goldens == "" {
		v.Goldens = "not compared"
	}
	fw, err := opt.Firmware(ctx, nil)
	if err != nil {
		return nil, err
	}
	var scens []ScenarioEntry
	replays := s.Replays
	if opt.Only != "" {
		replays = nil
		for _, r := range s.Replays {
			if r.Name == opt.Only || r.Scenario == opt.Only {
				replays = append(replays, r)
			}
		}
	}
	need := map[string]bool{}
	for _, r := range replays {
		need[r.Scenario] = true
	}
	for _, e := range s.Manifest.Scenarios {
		if opt.Only == "" || e.Name == opt.Only || need[e.Name] {
			scens = append(scens, e)
		}
	}

	jobs := opt.Jobs
	if jobs <= 0 {
		jobs = runtime.NumCPU()
	}
	runs := make([]run, len(scens))
	pcs := make([]bool, len(scens))
	var wg sync.WaitGroup
	sem := make(chan struct{}, jobs)
	for i, e := range scens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			sc, pc, err := s.LoadScenario(e.Name, opt.Library)
			if err != nil {
				runs[i] = run{err: err}
				return
			}
			pcs[i] = pc != nil
			runs[i] = s.playEscaped(ctx, fw, sc, pc)
		}()
	}
	wg.Wait()

	_ = os.RemoveAll(filepath.Join(out, "traces")) // no traces left over from an earlier run
	if err := os.MkdirAll(filepath.Join(out, "traces"), 0o755); err != nil {
		return nil, err
	}
	base := map[string][]scenario.Line{}
	for i, e := range scens {
		r := runs[i]
		if r.err != nil {
			v.Checks = append(v.Checks, Result{Kind: KindInvariant, Scenario: e.Name, Name: "run", Status: StatusFail, Code: "run_failed", Msg: r.err.Error()})
			continue
		}
		_ = os.WriteFile(filepath.Join(out, "traces", e.Name+".ndjson"), r.trace, 0o644)
		base[e.Name] = r.lines
		if opt.Only != "" && opt.Only != e.Name {
			continue // run only for a replay of --only
		}
		for _, iv := range invariant.Check(r.lines, opt.Light, s.Manifest.meta(e, r.endUs)) {
			v.Checks = append(v.Checks, s.judge(iv))
		}
		if e.Golden && !pcs[i] && s.Goldens != "" {
			rel := filepath.Join(s.Goldens, e.Name+".ndjson")
			g := golden.Check(e.Name, filepath.Join(s.dir(), rel), filepath.Join(Dir, s.Manifest.Target, rel), r.lines, int64(s.Manifest.GoldenToleranceMs*1000), opt.UpdateGolden)
			res := Result{Kind: KindGolden, Scenario: e.Name, Name: "golden", Golden: &g}
			switch g.Status {
			case "match":
				res.Status = StatusPass
			case "updated":
				res.Status = StatusPass
				res.Code = "updated"
				v.Updated = append(v.Updated, g.Path)
			default:
				res.Status, res.Code = StatusFail, g.Status
			}
			v.Checks = append(v.Checks, res)
		}
	}
	// known issues whose violation did not occur are stale
	for _, k := range s.Known {
		if opt.Only != "" && k.Scenario != opt.Only {
			continue
		}
		k := k
		hit := false
		for _, c := range v.Checks {
			if c.Kind == KindInvariant && c.Scenario == k.Scenario && c.Name == k.Invariant && c.Status == StatusKnown {
				hit = true
			}
		}
		res := Result{Kind: KindKnown, Scenario: k.Scenario, Name: k.Invariant, Status: StatusKnown, Known: &k, Msg: k.Reason}
		if !hit {
			res.Status = StatusStale
			res.Msg = "the known violation did not occur; remove the entry from suite/known-issues.toml"
		}
		v.Checks = append(v.Checks, res)
	}
	for _, inv := range s.Invalid {
		if opt.Only == "" || opt.Only == inv.Name {
			v.Checks = append(v.Checks, Result{Kind: KindReplay, Name: inv.Name, Status: StatusFail, Code: "invalid_replay",
				Msg: fmt.Sprintf("%s: %s: %s", inv.File, inv.Field, inv.Msg)})
		}
	}
	for _, r := range replays {
		v.Checks = append(v.Checks, s.replay(ctx, r, base[r.Scenario], opt))
	}
	finish(v)
	if commit := CommitOf(fw); commit != "" {
		v.Commit = commit
	}
	return v, write(out, v)
}

// judge turns an invariant verdict into a result, applying known issues.
func (s *Suite) judge(iv invariant.Verdict) Result {

	res := Result{Kind: KindInvariant, Scenario: iv.Scenario, Name: iv.Invariant, Verdict: &iv, Msg: iv.Msg}
	switch iv.Status {
	case invariant.Pass:
		res.Status = StatusPass
	case invariant.NotApplicable:
		res.Status = StatusNotApplicable
	default:
		res.Status = StatusFail
		for _, k := range s.Known {
			if k.Scenario == iv.Scenario && k.Invariant == iv.Invariant {
				res.Status = StatusKnown
			}
		}
	}
	return res
}

func (s *Suite) replay(ctx context.Context, r Replay, lockLines []scenario.Line, opt Options) Result {
	res := Result{Kind: KindReplay, Scenario: r.Scenario, Name: r.Name, Replay: &ReplayResult{Replay: r}}
	fail := func(code, msg string) Result {
		res.Status, res.Code, res.Msg = StatusFail, code, msg
		return res
	}
	if lockLines == nil {
		return fail("run_failed", "the scenario did not run on the lock commit")
	}
	entry := ScenarioEntry{}
	for _, e := range s.Manifest.Scenarios {
		if e.Name == r.Scenario {
			entry = e
		}
	}
	pfw, err := opt.Firmware(ctx, &PatchRef{File: filepath.Join(s.Root, Dir, "patches", r.Patch), Reverse: r.Direction == "reverse"})
	if err != nil {
		return fail("patch_failed", err.Error())
	}
	sc, pc, err := s.LoadScenario(r.Scenario, opt.Library)
	if err != nil {
		return fail("run_failed", err.Error())
	}
	pr := s.playEscaped(ctx, pfw, sc, pc)
	if pr.err != nil {
		return fail("run_failed", pr.err.Error())
	}
	pick := func(lines []scenario.Line) *invariant.Verdict {
		m := s.Manifest.meta(entry, sc.EndMs*1000)
		m.Chatter = m.Chatter || r.Invariant == invariant.AuxChatter
		m.SleepVoltage = m.SleepVoltage || r.Invariant == invariant.SleepVolt
		for _, iv := range invariant.Check(lines, opt.Light, m) {
			if iv.Invariant == r.Invariant {
				return &iv
			}
		}
		return nil
	}
	lock, patched := pick(lockLines), pick(pr.lines)
	res.Replay.Lock, res.Replay.Patched = lock, patched
	bugV, okV := lock, patched
	if r.Bug == "patched" {
		bugV, okV = patched, lock
	}
	if bugV != nil && okV != nil && bugV.Status == invariant.Fail && okV.Status == invariant.Pass {
		res.Status = StatusPass
		res.Msg = fmt.Sprintf("violated on the %s build, holds on the other", r.Bug)
		return res
	}
	return fail("replay_blind", fmt.Sprintf("%s on the lock commit, %s on the patched build; want the %s build to violate %s and the other to hold",
		status(lock), status(patched), r.Bug, r.Invariant))
}

func status(v *invariant.Verdict) string {
	if v == nil {
		return "no verdict"
	}
	return v.Status
}

var kindOrder = map[string]int{KindInvariant: 0, KindGolden: 1, KindKnown: 2, KindReplay: 3}

// finish sorts the checks and counts them.
func finish(v *Verdict) {
	sort.SliceStable(v.Checks, func(i, j int) bool {
		a, b := v.Checks[i], v.Checks[j]
		if kindOrder[a.Kind] != kindOrder[b.Kind] {
			return kindOrder[a.Kind] < kindOrder[b.Kind]
		}
		if a.Scenario != b.Scenario {
			return a.Scenario < b.Scenario
		}
		return a.Name < b.Name
	})
	sort.Strings(v.Updated)
	v.Counts = Counts{}
	for _, c := range v.Checks {
		switch c.Status {
		case StatusPass:
			v.Counts.Passed++
		case StatusKnown:
			if c.Kind != KindKnown { // the issue entry repeats the invariant's known result
				v.Counts.Known++
			}
		case StatusNotApplicable:
			v.Counts.NotApplicable++
		default:
			v.Counts.Failed++
		}
	}
}

// CommitOf reads the commit from the firmware's build record.
func CommitOf(fw string) string {
	b, err := os.ReadFile(filepath.Join(filepath.Dir(fw), "build-record.txt"))
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(b), "\n") {
		if c, ok := strings.CutPrefix(l, "commit "); ok {
			return c
		}
	}
	return ""
}
