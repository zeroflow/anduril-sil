// SPDX-License-Identifier: GPL-3.0-or-later

// Command e2epart runs one group of the end-to-end tests (`make e2e-golden`, `make
// e2e-rest`), or checks the reports of all groups.
//
//	e2epart run --golden REGEXP --group GROUP [--report FILE]
//	e2epart check FILE...
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/zeroflow/anduril-sil/internal/e2epart"
)

const pkg = "./e2e/..."

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "e2epart:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) > 0 && args[0] == "run":
		return runGroup(args[1:])
	case len(args) > 1 && args[0] == "check":
		return check(args[1:])
	}
	return errors.New("usage: e2epart run --golden REGEXP --group GROUP [--report FILE] | e2epart check FILE...")
}

func runGroup(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	golden := fs.String("golden", "", "names of the golden group")
	name := fs.String("group", "", "golden, rest, golden:K/N or rest:K/N")
	report := fs.String("report", "", "write the report here")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *golden == "" {
		return errors.New("--golden is missing")
	}
	re, err := regexp.Compile(*golden)
	if err != nil {
		return err
	}
	group, err := e2epart.ParseGroup(*name)
	if err != nil {
		return err
	}
	list := exec.Command("go", "test", "-list", ".*", pkg)
	list.Stderr = os.Stderr
	out, err := list.Output()
	if err != nil {
		return fmt.Errorf("go test -list: %w\n%s", err, out)
	}
	all := e2epart.ParseList(string(out))
	want := group.Select(all, re)
	if len(want) == 0 {
		return fmt.Errorf("group %s has no tests", *name)
	}
	fmt.Printf("group %s: %d of %d tests\n", *name, len(want), len(all))

	// -timeout: on a slow CI runner a group can take longer than go test's default of 10 minutes
	cmd := exec.Command("go", "test", "-count=1", "-timeout", "20m", "-json", "-run", e2epart.Pattern(want), pkg)
	cmd.Stderr = os.Stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	ran, readErr := e2epart.Follow(pipe, os.Stdout)
	testErr := cmd.Wait()

	if *report != "" {
		b, err := json.MarshalIndent(e2epart.Report{Group: *name, All: all, Ran: ran}, "", " ")
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(*report), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*report, append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	summary(ran)
	if err := errors.Join(testErr, readErr); err != nil {
		return err
	}
	if missing, extra := e2epart.Diff(want, ran); len(missing)+len(extra) > 0 {
		return fmt.Errorf("the group is not what ran: missing %v, extra %v", missing, extra)
	}
	return nil
}

// summary prints the counts and the slowest tests.
func summary(ran []e2epart.Test) {
	count := map[string]int{}
	sub, skip := 0, 0
	for _, t := range ran {
		count[t.Result]++
		sub += t.Sub
		skip += t.SubSkip
	}
	fmt.Printf("%d tests: %d passed, %d failed, %d skipped, %d did not end; %d subtests, %d skipped\n",
		len(ran), count["pass"], count["fail"], count["skip"], count[""], sub, skip)
	slow := slices.Clone(ran)
	slices.SortStableFunc(slow, func(a, b e2epart.Test) int { return int(1000 * (b.Seconds - a.Seconds)) })
	for _, t := range slow[:min(10, len(slow))] {
		fmt.Printf("%7.1f s  %s\n", t.Seconds, t.Name)
	}
}

func check(files []string) error {
	var reports []e2epart.Report
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		var r e2epart.Report
		if err := json.Unmarshal(b, &r); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		fmt.Printf("group %s: ", r.Group)
		summary(r.Ran)
		reports = append(reports, r)
	}
	wrong := e2epart.Check(reports)
	for _, w := range wrong {
		fmt.Println("::error::" + w)
	}
	if len(wrong) > 0 {
		return fmt.Errorf("%d problems", len(wrong))
	}
	fmt.Printf("each of the %d tests ran in exactly one of %d groups\n", len(reports[0].All), len(reports))
	return nil
}
