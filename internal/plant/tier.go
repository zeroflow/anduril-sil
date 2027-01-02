// SPDX-License-Identifier: GPL-3.0-or-later

//go:build cgo

package plant

// The tiers of a light with an LED: how much of it was measured. People read these words too.
const (
	TierMeasured  = "measured"  // this light, with this LED
	TierDerived   = "derived"   // the driver type was measured, in another light or with another LED
	TierEstimated = "estimated" // nothing was
)

// DirHardwareChecks holds the reports that a measured light names.
const DirHardwareChecks = "docs/hardware-checks"

// TierWith is the tier of the light with the LED id, and one sentence that explains it. The light's file has the tier
// with its own LED. Another LED makes a measured light a derived one, as its driver was measured all the same; the
// others stay as they are.
func (l *Light) TierWith(led string) (tier, note string) {
	switch {
	case l.Tier == TierMeasured && led == l.LED.Model:
		return TierMeasured, "Measured: this light was measured with this LED; brightness in percent and head temperature are fitted to it, lumens are still an estimate."
	case l.Tier == TierMeasured:
		return TierDerived, "Derived: this light was measured, but with another LED; this combination was not."
	case l.Tier == TierDerived:
		return TierDerived, "Derived: this type of driver was measured in another light; this light was never measured."
	case l.Tier == TierEstimated:
		return TierEstimated, "Estimated: nothing was measured; everything comes from sources and estimates."
	}
	return "", ""
}
