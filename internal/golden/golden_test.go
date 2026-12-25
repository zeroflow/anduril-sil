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
	if r := Check("click", path, "g/click.ndjson", l, false); r.Status != "golden_missing" {
		t.Errorf("missing: %+v", r)
	}
	if r := Check("click", path, "g/click.ndjson", l, true); r.Status != "updated" {
		t.Errorf("update: %+v", r)
	}
	if r := Check("click", path, "g/click.ndjson", l, false); r.Status != "match" || r.Mismatch != nil {
		t.Errorf("after update: %+v", r)
	}
	changed := lines(t, strings.Replace(trace, `"reg.dac0_data","v":1024`, `"reg.dac0_data","v":1088`, 1))
	r := Check("click", path, "g/click.ndjson", changed, false)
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
