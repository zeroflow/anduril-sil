// SPDX-License-Identifier: GPL-3.0-or-later

package suite

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// write writes verdict.json, junit.xml and summary.md. Nothing in them
// depends on wall time or absolute paths.
func write(out string, v *Verdict) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "verdict.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "junit.xml"), junit(v), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "summary.md"), []byte(Summary(v)), 0o644)
}

type jSuite struct {
	XMLName  xml.Name `xml:"testsuite"`
	Name     string   `xml:"name,attr"`
	Tests    int      `xml:"tests,attr"`
	Failures int      `xml:"failures,attr"`
	Skipped  int      `xml:"skipped,attr"`
	Cases    []jCase  `xml:"testcase"`
}

type jCase struct {
	Class   string    `xml:"classname,attr"`
	Name    string    `xml:"name,attr"`
	Failure *jFailure `xml:"failure,omitempty"`
	Skipped *jSkipped `xml:"skipped,omitempty"`
}

type jFailure struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Body    string `xml:",chardata"`
}

type jSkipped struct {
	Message string `xml:"message,attr"`
}

// junit has one case per invariant per scenario, per golden, per replay and
// per known issue.
func junit(v *Verdict) []byte {
	s := jSuite{Name: "sil " + v.Target + " " + v.Backend}
	for _, c := range v.Checks {
		jc := jCase{Class: c.Kind + "." + orDash(c.Scenario), Name: c.Name}
		switch c.Status {
		case StatusFail, StatusStale:
			body, _ := json.MarshalIndent(c, "", "  ")
			jc.Failure = &jFailure{Message: firstNonEmpty(c.Msg, c.Code), Type: firstNonEmpty(c.Code, "violation"), Body: string(body)}
			s.Failures++
		case StatusKnown, StatusNotApplicable:
			jc.Skipped = &jSkipped{Message: c.Status + ": " + c.Msg}
			s.Skipped++
		}
		s.Cases = append(s.Cases, jc)
	}
	s.Tests = len(s.Cases)
	b, _ := xml.MarshalIndent(s, "", "  ")
	return append([]byte(xml.Header), append(b, '\n')...)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func short(c string) string {
	if len(c) > 12 {
		return c[:12]
	}
	return c
}

// Summary is summary.md: the counts, the failures (goldens with their
// differing channels), the known issues with reason and reference, and the
// goldens an update rewrote.
func Summary(v *Verdict) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## SIL %s (%s) @ %s\n\n", v.Target, v.Backend, short(v.Commit))
	fmt.Fprintf(&b, "| passed | known | failed | not applicable |\n|---:|---:|---:|---:|\n| %d | %d | %d | %d |\n\n",
		v.Counts.Passed, v.Counts.Known, v.Counts.Failed, v.Counts.NotApplicable)
	if v.Goldens != "" {
		fmt.Fprintf(&b, "Goldens: %s on this backend.\n\n", v.Goldens)
	}
	var fails, known []Result
	for _, c := range v.Checks {
		switch {
		case c.Status == StatusFail || c.Status == StatusStale:
			fails = append(fails, c)
		case c.Kind == KindKnown && c.Status == StatusKnown:
			known = append(known, c)
		}
	}
	if len(fails) > 0 {
		b.WriteString("### Failures\n\n")
		for _, c := range fails {
			fmt.Fprintf(&b, "- **%s** `%s`", c.Kind, c.Name)
			if c.Scenario != "" {
				fmt.Fprintf(&b, " in `%s`", c.Scenario)
			}
			if c.Status == StatusStale {
				b.WriteString(" (stale)")
			}
			if c.Code != "" {
				fmt.Fprintf(&b, " (%s)", c.Code)
			}
			if c.Msg != "" {
				fmt.Fprintf(&b, ": %s", c.Msg)
			}
			if c.Verdict != nil && c.Verdict.T > 0 {
				fmt.Fprintf(&b, " at %.6f s", float64(c.Verdict.T)/1e6)
			}
			b.WriteString("\n")
			if g := c.Golden; g != nil && g.Mismatch != nil {
				fmt.Fprintf(&b, "  - differing channels: `%s`\n", strings.Join(g.Mismatch.Channels, "`, `"))
				b.WriteString("  - first differing lines:\n\n    ```\n")
				for _, l := range g.Mismatch.Want {
					fmt.Fprintf(&b, "    - %s\n", l)
				}
				for _, l := range g.Mismatch.Got {
					fmt.Fprintf(&b, "    + %s\n", l)
				}
				b.WriteString("    ```\n")
			}
			if r := c.Replay; r != nil && (r.Lock != nil || r.Patched != nil) {
				fmt.Fprintf(&b, "  - lock: %s; patched: %s\n", status(r.Lock), status(r.Patched))
			}
		}
		b.WriteString("\n")
	}
	if len(known) > 0 {
		b.WriteString("### Known issues\n\n")
		for _, c := range known {
			fmt.Fprintf(&b, "- `%s` in `%s`: %s (%s)\n", c.Known.Invariant, c.Known.Scenario, c.Known.Reason, c.Known.Reference)
		}
		b.WriteString("\n")
	}
	if len(v.Updated) > 0 {
		b.WriteString("### Goldens rewritten\n\n")
		for _, p := range v.Updated {
			fmt.Fprintf(&b, "- `%s`\n", p)
		}
		b.WriteString("\n")
	}
	var reps []string
	for _, c := range v.Checks {
		if c.Kind == KindReplay && c.Status == StatusPass {
			reps = append(reps, fmt.Sprintf("- `%s`: %s (%s)", c.Name, c.Msg, c.Replay.Replay.Reference))
		}
	}
	if len(reps) > 0 {
		b.WriteString("### Bug replays\n\n" + strings.Join(reps, "\n") + "\n")
	}
	return b.String()
}
