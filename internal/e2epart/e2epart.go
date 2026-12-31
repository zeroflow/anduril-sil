// SPDX-License-Identifier: GPL-3.0-or-later

// Package e2epart splits the end-to-end tests into groups for CI and checks that
// every test ran in exactly one of them. A group is chosen by rule, not from a list of
// names, so a new test always belongs to one.
package e2epart

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Group is a selection of the tests: "golden" (the names that match the pattern),
// "rest" (all others) or "rest:K/N" (the K-th of N parts of the rest).
type Group struct {
	Golden bool
	K, N   int
}

// ParseGroup reads a Group.
func ParseGroup(s string) (Group, error) {
	switch s {
	case "golden":
		return Group{Golden: true}, nil
	case "rest":
		return Group{K: 1, N: 1}, nil
	}
	part, ok := strings.CutPrefix(s, "rest:")
	k, n, ok2 := strings.Cut(part, "/")
	kk, err1 := strconv.Atoi(k)
	nn, err2 := strconv.Atoi(n)
	if !ok || !ok2 || err1 != nil || err2 != nil || kk < 1 || kk > nn {
		return Group{}, fmt.Errorf("group %q: want golden, rest or rest:K/N with 1 <= K <= N", s)
	}
	return Group{K: kk, N: nn}, nil
}

// Select returns the tests of g, in the order of all. The parts of the rest take turns: the
// tests of one light stand next to each other in the source, so each part gets a
// share of every light, of a new one too.
func (g Group) Select(all []string, golden *regexp.Regexp) []string {
	var out []string
	i := 0
	for _, name := range all {
		if golden.MatchString(name) {
			if g.Golden {
				out = append(out, name)
			}
			continue
		}
		if !g.Golden && i%g.N == g.K-1 {
			out = append(out, name)
		}
		i++
	}
	return out
}

// Pattern is the -run argument that matches exactly names.
func Pattern(names []string) string { return "^(" + strings.Join(names, "|") + ")$" }

// ParseList reads the output of `go test -list`: what plain `go test` would run.
func ParseList(out string) []string {
	var names []string
	for line := range strings.Lines(out) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Test") || strings.HasPrefix(line, "Example") || strings.HasPrefix(line, "Fuzz") {
			names = append(names, line)
		}
	}
	return names
}

// Test is one executed test; subtests are only counted.
type Test struct {
	Name    string  `json:"name"`
	Result  string  `json:"result"` // pass, fail, skip; "" when it did not end
	Seconds float64 `json:"seconds"`
	Sub     int     `json:"sub"`  // subtests, all levels
	SubSkip int     `json:"skip"` // skipped ones among them
}

// Report is what one group leaves behind for Check.
type Report struct {
	Group string   `json:"group"`
	All   []string `json:"all"` // every test of the package, in any group
	Ran   []Test   `json:"ran"`
}

// event is a line of `go test -json`.
type event struct {
	Action, Test, Output string
	Elapsed              float64
}

// Follow reads `go test -json` from r and returns the executed tests. It writes to w what `go
// test` would: the output of failed tests and everything that belongs to no test.
func Follow(r io.Reader, w io.Writer) ([]Test, error) {
	var tests []Test
	at := map[string]int{}
	held := map[string][]string{}
	in := bufio.NewReader(r)
	for {
		line, err := in.ReadBytes('\n')
		if len(line) > 0 {
			var e event
			if json.Unmarshal(line, &e) != nil {
				fmt.Fprintf(w, "%s", line) // not from a test, such as a build error
			} else {
				top, _, sub := strings.Cut(e.Test, "/")
				switch {
				case e.Action == "output" && e.Test == "":
					fmt.Fprint(w, e.Output)
				case e.Action == "build-output":
					fmt.Fprint(w, e.Output)
				case e.Action == "output":
					held[top] = append(held[top], e.Output)
				case e.Action == "run" && !sub:
					at[top] = len(tests)
					tests = append(tests, Test{Name: top})
				case e.Action == "pass" || e.Action == "fail" || e.Action == "skip":
					i, ok := at[top]
					switch {
					case e.Test == "" || !ok:
					case sub:
						tests[i].Sub++
						tests[i].Seconds = max(tests[i].Seconds, e.Elapsed)
						if e.Action == "skip" {
							tests[i].SubSkip++
						}
					default:
						// go does not count the time a test waits for its parallel subtests
						tests[i].Result, tests[i].Seconds = e.Action, max(tests[i].Seconds, e.Elapsed)
						if e.Action != "pass" {
							fmt.Fprint(w, strings.Join(held[top], ""))
						}
						delete(held, top)
					}
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return tests, err
		}
	}
	for _, t := range tests { // a panic or a timeout: these did not end
		if t.Result == "" {
			fmt.Fprint(w, strings.Join(held[t.Name], ""))
		}
	}
	return tests, nil
}

// Diff names the tests of want that did not run and the ones that ran without being in want.
func Diff(want []string, ran []Test) (missing, extra []string) {
	names := make([]string, len(ran))
	for i, t := range ran {
		names[i] = t.Name
	}
	for _, n := range want {
		if !slices.Contains(names, n) {
			missing = append(missing, n)
		}
	}
	for _, n := range names {
		if !slices.Contains(want, n) {
			extra = append(extra, n)
		}
	}
	return missing, extra
}

// Check compares the reports of all groups: each test of the package must have run and
// ended in exactly one of them. It returns what is wrong, one line each.
func Check(reports []Report) []string {
	if len(reports) == 0 {
		return []string{"no reports"}
	}
	var wrong []string
	all := reports[0].All
	if len(all) == 0 {
		wrong = append(wrong, "group "+reports[0].Group+" lists no tests")
	}
	where := map[string][]string{}
	for _, r := range reports {
		if !slices.Equal(r.All, all) {
			wrong = append(wrong, fmt.Sprintf("groups %s and %s list different tests", reports[0].Group, r.Group))
		}
		for _, t := range r.Ran {
			where[t.Name] = append(where[t.Name], r.Group)
			switch t.Result {
			case "pass", "skip":
			case "":
				wrong = append(wrong, fmt.Sprintf("%s did not end in group %s", t.Name, r.Group))
			default:
				wrong = append(wrong, fmt.Sprintf("%s: %s in group %s", t.Name, t.Result, r.Group))
			}
			if !slices.Contains(all, t.Name) {
				wrong = append(wrong, fmt.Sprintf("%s ran in group %s but is not in the list", t.Name, r.Group))
			}
		}
	}
	for _, name := range all {
		switch in := where[name]; len(in) {
		case 1:
		case 0:
			wrong = append(wrong, name+" ran in no group")
		default:
			wrong = append(wrong, fmt.Sprintf("%s ran %d times, in the groups %s", name, len(in), strings.Join(in, ", ")))
		}
	}
	return wrong
}
