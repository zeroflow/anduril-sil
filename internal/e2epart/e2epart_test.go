// SPDX-License-Identifier: GPL-3.0-or-later

package e2epart

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	golden = regexp.MustCompile(`Goldens$|Compare$`)
	all    = []string{"TestA", "TestAGoldens", "TestB", "TestC", "TestCompare", "TestD", "TestE", "TestGoldensToo"}
)

func groups(t *testing.T, names ...string) []Report {
	t.Helper()
	var rs []Report
	for _, n := range names {
		g, err := ParseGroup(n)
		if err != nil {
			t.Fatal(err)
		}
		r := Report{Group: n, All: all}
		for _, name := range g.Select(all, golden) {
			r.Ran = append(r.Ran, Test{Name: name, Result: "pass"})
		}
		rs = append(rs, r)
	}
	return rs
}

// sil-ci "Test jobs": each test is in one group, however many parts there are.
func TestEveryTestInOneGroup(t *testing.T) {
	for _, names := range [][]string{
		{"golden", "rest"},
		{"golden", "rest:1/2", "rest:2/2"},
		{"golden:1/2", "golden:2/2", "rest:1/3", "rest:2/3", "rest:3/3"},
	} {
		if wrong := Check(groups(t, names...)); len(wrong) > 0 {
			t.Errorf("%v: %v", names, wrong)
		}
	}
}

// Slow kinds are spread, also when the source order would put them all in one part.
func TestPartsShareTheKinds(t *testing.T) {
	names := []string{"TestX4Measured", "TestX4Click", "TestD4KMeasured", "TestD4KClick", "TestD4KCompare", "TestEEPROM"}
	for k, want := range [][]string{{"TestX4Click", "TestEEPROM", "TestD4KMeasured"}, {"TestD4KClick", "TestX4Measured"}} {
		if got := (Group{K: k + 1, N: 2}).Select(names, golden); !slices.Equal(got, want) {
			t.Errorf("part %d: %v, want %v", k+1, got, want)
		}
	}
}

func TestCheckFindsLostAndDoubled(t *testing.T) {
	for _, c := range []struct {
		name string
		rs   []Report
		want string
	}{
		{"a part is missing", groups(t, "golden", "rest:1/2"), "TestB ran in no group"},
		{"a golden part is missing", groups(t, "golden:1/2", "rest"), "ran in no group"},
		{"a golden part twice", groups(t, "golden:1/2", "golden:2/2", "golden:2/2", "rest"), "ran 2 times, in the groups golden:2/2, golden:2/2"},
		{"parts of another count", groups(t, "golden", "rest:1/2", "rest:2/3"), "ran in no group"},
		{"a part twice", groups(t, "golden", "rest:1/2", "rest:2/2", "rest:1/2"), "TestA ran 2 times"},
		{"no reports", nil, "no reports"},
	} {
		if wrong := strings.Join(Check(c.rs), "\n"); !strings.Contains(wrong, c.want) {
			t.Errorf("%s: %q, want %q", c.name, wrong, c.want)
		}
	}
	rs := groups(t, "golden", "rest")
	rs[1].Ran[0].Result = "fail"
	rs[1].Ran[1].Result = ""
	if wrong := Check(rs); len(wrong) != 2 {
		t.Errorf("a failed and an unfinished test: %v", wrong)
	}
	rs = groups(t, "golden", "rest")
	rs[1].All = all[1:]
	if len(Check(rs)) == 0 {
		t.Error("different lists are not noticed")
	}
}

func TestParseGroup(t *testing.T) {
	for _, bad := range []string{"", "rest:", "rest:0/2", "rest:3/2", "rest:1", "1/2", "golden:3/2", "gold", "other:1/2", "rest:a/b"} {
		if _, err := ParseGroup(bad); err == nil {
			t.Errorf("%q is accepted", bad)
		}
	}
}

func TestParseList(t *testing.T) {
	got := ParseList("TestA\nExampleB\nBenchmarkC\nok  \tx/e2e\t0.01s\n")
	if !slices.Equal(got, []string{"TestA", "ExampleB"}) {
		t.Error(got)
	}
	if p := Pattern(got); p != "^(TestA|ExampleB)$" {
		t.Error(p)
	}
}

func TestFollow(t *testing.T) {
	in := `{"Action":"run","Test":"TestA"}
{"Action":"output","Test":"TestA","Output":"quiet\n"}
{"Action":"run","Test":"TestA/x"}
{"Action":"skip","Test":"TestA/x","Elapsed":3}
{"Action":"pass","Test":"TestA","Elapsed":0.1}
{"Action":"run","Test":"TestB"}
{"Action":"run","Test":"TestB/y"}
{"Action":"output","Test":"TestB/y","Output":"why it failed\n"}
{"Action":"fail","Test":"TestB/y"}
{"Action":"fail","Test":"TestB","Elapsed":2}
{"Action":"run","Test":"TestC"}
{"Action":"output","Test":"TestC","Output":"panic\n"}
{"Action":"output","Output":"FAIL\n"}
{"Action":"fail","Elapsed":4}
`
	var out strings.Builder
	got, err := Follow(strings.NewReader(in), &out)
	want := []Test{{"TestA", "pass", 3, 1, 1}, {"TestB", "fail", 2, 1, 0}, {"TestC", "", 0, 0, 0}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%v %v, want %v", got, err, want)
	}
	if out.String() != "why it failed\nFAIL\npanic\n" {
		t.Errorf("printed %q", out.String())
	}
	if missing, extra := Diff([]string{"TestA", "TestZ"}, got); !slices.Equal(missing, []string{"TestZ"}) || !slices.Equal(extra, []string{"TestB", "TestC"}) {
		t.Error(missing, extra)
	}
}
