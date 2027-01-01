// SPDX-License-Identifier: GPL-3.0-or-later

package lifecycle

import (
	"context"

	"github.com/zeroflow/anduril-sil/internal/instance"
)

// SwitchLight is spec with the light of another target (asil light): its firmware built, its own
// default cell, full, an exact sensor, and the EEPROM that the instance has for it. It changes
// nothing but the build log, so a failure leaves the running light alone. Only a target with a light
// model is accepted.
func SwitchLight(ctx context.Context, p instance.Paths, spec instance.Spec, target string, ambient float64) (instance.Spec, error) {
	o := UpOptions{Target: target, Plant: PlantOn, Ambient: &ambient}
	pc, err := o.resolvePlant()
	if err != nil {
		return spec, err
	}
	backend, err := ResolveBackend(ctx, "", target, "")
	if err != nil {
		return spec, err
	}
	fw, err := ResolveFirmware(ctx, "", target, backend, p.BuildLog())
	if err != nil {
		return spec, err
	}
	eeprom, err := instance.EEPROMFor(p, target)
	if err != nil {
		return spec, err
	}
	spec.Target, spec.Backend, spec.Firmware, spec.EEPROM = target, backend, fw, eeprom
	spec.Plant, spec.SimpleUI = pc, pc.Light.SimpleUI
	return spec, nil
}
