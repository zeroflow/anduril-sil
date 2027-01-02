// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// Every light with every LED: only a measured light with its own LED is measured.
func TestTiers(t *testing.T) {
	root := fwtest.RepoRoot(t)
	lib := Library{Root: root}
	lights, err := lib.Lights()
	if err != nil {
		t.Fatal(err)
	}
	leds, err := lib.LEDs()
	if err != nil {
		t.Fatal(err)
	}
	own := map[string]string{"emisar-d4v2": TierMeasured, "noctigon-dm11-boost": TierMeasured, "emisar-d1v2-nofet": TierMeasured, "x4-stellar": TierMeasured,
		"emisar-d4k-3ch": TierDerived, "emisar-d4s": TierDerived, "emisar-d3aa": TierEstimated}
	measured := map[string]bool{} // driver kinds
	for _, l := range lights {
		measured[l.Driver] = measured[l.Driver] || l.Tier == TierMeasured
	}
	for i := range lights {
		l := &lights[i]
		if l.Tier != own[l.ID] {
			t.Errorf("%s is %q, want %q", l.ID, l.Tier, own[l.ID])
		}
		if l.Tier == TierDerived && !measured[l.Driver] {
			t.Errorf("%s: no light with the driver %s was measured", l.ID, l.Driver)
		}
		if l.TierSource != "" {
			if _, err := os.Stat(filepath.Join(root, l.TierSource)); err != nil {
				t.Errorf("%s: %v", l.ID, err)
			}
		}
		for _, m := range l.LEDsFor(leds, "") {
			want, say := l.Tier, map[string]string{TierMeasured: "with this LED", TierDerived: "in another light; this light was never measured", TierEstimated: "sources and estimates"}[l.Tier]
			if m.ID != l.LED.Model && l.Tier == TierMeasured {
				want, say = TierDerived, "but with another LED"
			}
			tier, note := l.TierWith(m.ID)
			if tier != want || !strings.HasPrefix(strings.ToLower(note), want+": ") || !strings.Contains(note, say) {
				t.Errorf("%s with %s: %s, %q; want %s, %q", l.ID, m.ID, tier, note, want, say)
			}
			cfg, _, err := lib.Resolve(l.Target, Choice{LED: m.ID, SOC: 1, Ambient: 25})
			if err != nil || cfg.Summary().Tier != want {
				t.Errorf("%s with %s: up and status say %v, %v", l.ID, m.ID, cfg, err)
			}
		}
	}
}
