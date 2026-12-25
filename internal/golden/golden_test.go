// SPDX-License-Identifier: GPL-3.0-or-later

package golden

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/scenario"
)

const trace = `{"t":0,"k":"in","ch":"button","v":0}
{"t":100,"k":"out","ch":"reg.clkctrl_mclkctrlb","v":1}
{"t":100,"k":"out","ch":"sleep","v":0}
{"t":100,"k":"out","ch":"reg.adc0_ctrla","v":147}
{"t":100,"k":"out","ch":"reg.vref_adc0ref","v":2}
{"t":100,"k":"out","ch":"reg.porta_out","v":1}
{"t":100,"k":"out","ch":"reg.dac0_data","v":1024}
{"t":100,"k":"out","ch":"reg.porta_out","v":3}
{"t":100,"k":"out","ch":"reg.porta_out","v":2}
{"t":100,"k":"out","ch":"dbg.state","s":"steady_state"}
{"t":200,"k":"out","ch":"reg.dac0_data","v":0}
{"t":300,"k":"end","reason":"bye","status":0}
`

func lines(t *testing.T, s string) []scenario.Line {
	t.Helper()
	l, err := scenario.ReadTrace([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestProject(t *testing.T) {
	got := string(Project(lines(t, trace)))
	want := `{"t":0,"k":"in","ch":"button","v":0}
{"t":100,"k":"out","ch":"reg.porta_out","v":2}
{"t":100,"k":"out","ch":"reg.dac0_data","v":1024}
{"t":100,"k":"out","ch":"dbg.state","s":"steady_state"}
{"t":200,"k":"out","ch":"reg.dac0_data","v":0}
{"t":300,"k":"end","reason":"bye","status":0}
`
	if got != want {
		t.Errorf("projection:\n%s\nwant:\n%s", got, want)
	}
	for _, bad := range []string{"clkctrl", "sleep", "adc0"} {
		if strings.Contains(got, bad) {
			t.Errorf("projection keeps %s", bad)
		}
	}
	if !bytes.Equal(Project(lines(t, trace)), Project(lines(t, string(Project(lines(t, trace)))))) {
		t.Error("projection is not stable under re-projection")
	}
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "g", "click.ndjson")
	l := lines(t, trace)
	if r := Check("click", path, "g/click.ndjson", l, 0, false); r.Status != "golden_missing" {
		t.Errorf("missing: %+v", r)
	}
	if r := Check("click", path, "g/click.ndjson", l, 0, true); r.Status != "updated" {
		t.Errorf("update: %+v", r)
	}
	if r := Check("click", path, "g/click.ndjson", l, 0, false); r.Status != "match" || r.Mismatch != nil {
		t.Errorf("after update: %+v", r)
	}
	changed := lines(t, strings.Replace(trace, `"reg.dac0_data","v":1024`, `"reg.dac0_data","v":1088`, 1))
	r := Check("click", path, "g/click.ndjson", changed, 0, false)
	if r.Status != "mismatch" || r.Mismatch == nil || len(r.Mismatch.Channels) != 1 || r.Mismatch.Channels[0] != "reg.dac0_data" ||
		len(r.Mismatch.Got) != 1 || !strings.Contains(r.Mismatch.Got[0], "1088") || !strings.Contains(r.Mismatch.Want[0], "1024") {
		t.Errorf("mismatch: %+v %+v", r, r.Mismatch)
	}
	if b, _ := os.ReadFile(path); strings.Contains(string(b), "1088") {
		t.Error("a check without update rewrote the golden")
	}
}

// Both families' ADC reference is dropped, the DAC reference stays.
func TestDeniedReferences(t *testing.T) {
	for ch, want := range map[string]bool{"reg.vref_adc0ref": true, "reg.vref_adc0refsel": true,
		"reg.vref_dac0ref": false, "reg.vref_dac0refsel": false, "reg.dac0_data": false} {
		if Denied(ch) != want {
			t.Errorf("Denied(%s) = %v", ch, !want)
		}
	}
}

// golden-traces "Clock churn removed on the attiny1634".
func TestProjectAttiny1634(t *testing.T) {
	got := string(Project(lines(t, `{"t":1,"k":"out","ch":"reg.clkpr","v":2}
{"t":2,"k":"out","ch":"reg.admux","v":134}
{"t":3,"k":"out","ch":"reg.adcsra","v":175}
{"t":4,"k":"out","ch":"reg.adcsrb","v":8}
{"t":5,"k":"out","ch":"dbg.voltage","v":185}
{"t":6,"k":"out","ch":"dbg.temperature","v":28}
{"t":7,"k":"out","ch":"pwm.main2","v":505}
`)))
	if want := `{"t":7,"k":"out","ch":"pwm.main2","v":505}` + "\n"; got != want {
		t.Errorf("projection %q, want %q", got, want)
	}
}

// golden-traces "Timing shift within / beyond the tolerance", a missing and
// an extra change, another value, and writes that share a microsecond in
// one run only.
func TestCheckTolerance(t *testing.T) {
	const base = `{"t":0,"k":"in","ch":"button","v":0}
{"t":10000,"k":"out","ch":"pwm.main2","v":505}
{"t":10002,"k":"out","ch":"reg.porta","v":1}
{"t":10002,"k":"out","ch":"reg.porta","v":3}
{"t":50000,"k":"out","ch":"pwm.main2","v":0}
{"t":90000,"k":"out","ch":"pwm.main2","v":7}
{"t":200000,"k":"end","reason":"bye","status":0}
`
	path := filepath.Join(t.TempDir(), "g.ndjson")
	if r := Check("s", path, "g", lines(t, base), 5000, true); r.Status != "updated" {
		t.Fatalf("record: %+v", r)
	}
	shift := strings.NewReplacer(`"t":10000,`, `"t":10300,`, `"t":10002,"k":"out","ch":"reg.porta","v":1`, `"t":10301,"k":"out","ch":"reg.porta","v":1`,
		`"t":10002,`, `"t":10302,`, `"t":50000,`, `"t":50400,`, `"t":90000,`, `"t":94900,`)
	for name, tr := range map[string]string{"same": base, "shifted": shift.Replace(base)} {
		if r := Check("s", path, "g", lines(t, tr), 5000, false); r.Status != "match" {
			t.Errorf("%s: %+v %+v", name, r, r.Mismatch)
		}
	}
	if r := Check("s", path, "g", lines(t, shift.Replace(base)), 0, false); r.Status != "mismatch" {
		t.Errorf("shifted, without a tolerance: %s, want mismatch", r.Status)
	}
	for name, c := range map[string]struct{ old, new, got, want string }{
		"late":        {`"t":90000,`, `"t":110000,`, `"t":110000`, `"t":90000`},
		"other value": {`"v":505`, `"v":504`, `"v":504`, `"v":505`},
		"missing":     {`{"t":90000,"k":"out","ch":"pwm.main2","v":7}` + "\n", "", "", `"t":90000`},
		"extra":       {`{"t":200000`, `{"t":150000,"k":"out","ch":"pwm.main2","v":9}` + "\n" + `{"t":200000`, `"t":150000`, ""},
	} {
		r := Check("s", path, "g", lines(t, strings.Replace(base, c.old, c.new, 1)), 5000, false)
		m := r.Mismatch
		if r.Status != "mismatch" || len(m.Channels) != 1 || m.Channels[0] != "pwm.main2" {
			t.Errorf("%s: %+v %+v, want a mismatch on pwm.main2", name, r, m)
			continue
		}
		if !strings.Contains(strings.Join(m.Got, ""), c.got) || !strings.Contains(strings.Join(m.Want, ""), c.want) {
			t.Errorf("%s: got %v want %v", name, m.Got, m.Want)
		}
	}
}
