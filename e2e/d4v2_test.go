// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"slices"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/scenario"
)

// The Emisar D4v2 with the FET+1 driver (change p10-emisar-d4v2): what it uses of
// the attiny1634 and the D4K does not, checked against the datasheet
// (Atmel-8303H) in both emulators, and its unmodified AVR image.

const d4v2 = "hank/emisar-d4v2"

// "Reference channel" (19.11, tables 19-3 and 19-4): 1.1 V * 1024 / VCC, rounded
// down, one step per kelvin for the sensor. By the board line VCC is
// (battery - 0.17 V) * 1024 / 1027: 2.722, 3.121, 3.520 and 4.018 V.
func TestAVRSupplyVoltage(t *testing.T) {
	inBoth(t, func(t *testing.T, _ func(string, int64, scenario.Options) run) {
		fw := fwtest.Firmware(t, classicFw(t, "vcc"), false)
		for _, c := range []struct {
			vbat, temp float64
			want       []int
		}{
			{2.9, 25, []int{413, 413, 298, 298, 413}}, {3.3, 60, []int{360, 360, 333, 333, 360}},
			{3.7, -10, []int{320, 320, 263, 263, 320}}, {4.2, 25, []int{280, 280, 298, 298, 280}},
		} {
			sc := presses(20, 0)
			sc.Initial[0].V, sc.Initial[1].V = c.vbat, c.temp
			if vs := classicResults(exe(t, fw, sc, scenario.Options{Args: []string{"--raw-pwm"}})); !slices.Equal(vs, c.want) {
				t.Errorf("vcc.c at %v V and %v C: codes %v, want %v", c.vbat, c.temp, vs, c.want)
			}
		}
	})
}

// "Counter over one period", "Period changed while counting", "Overflow interrupt"
// (12.8.4, table 12-5 mode 10): dyntop.c.
func TestAVRTimer1Top(t *testing.T) {
	inBoth(t, func(t *testing.T, prog func(string, int64, scenario.Options) run) {
		r := prog("dyntop", 40, scenario.Options{})
		vs := classicResults(r)
		want := []int{500, 1500, 1500, 500, 500, 500, 500, 2500, 2500, 1500, 500, 500, 3500, 3500}
		t.Logf("TCNT1 %v", vs)
		if len(vs) != len(want) {
			t.Fatalf("dyntop.c: %d readings %v, want %d", len(vs), vs, len(want))
		}
		for i, w := range want {
			// a reading and a write of ICR1 take up to 12 clocks together; they add up
			// from the last write of TCNT1 on (before readings 1 and 5)
			late := 12 * (i + 1)
			if i >= 4 {
				late = 12 * (i - 3)
			}
			if d := vs[i] - w; d < -late || d > late {
				t.Errorf("dyntop.c: reading %d is %d, want about %d", i+1, vs[i], w)
			}
		}
		ts, _ := times(r, "reg.porta")
		if len(ts) < 26 {
			t.Fatalf("dyntop.c: %d overflow interrupts of timer 1", len(ts))
		}
		for i := 1; i < 26; i++ {
			clocks := int64(2 * 255)
			if i >= 20 {
				clocks = 2 * 4095
			} else if i >= 10 {
				clocks = 2 * 1000
			}
			if us := ts[i] - ts[i-1]; us < clocks/8-1 || us > clocks/8+2 {
				t.Errorf("dyntop.c: overflow %d comes %d us after the one before, want %d clocks", i+1, us, clocks)
			}
		}
	})
}
