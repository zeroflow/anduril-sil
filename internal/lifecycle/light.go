// SPDX-License-Identifier: GPL-3.0-or-later

package lifecycle

import (
	"context"

	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/instance"
)

// SwitchLight is spec with the light of another target (asil light): its firmware built, its own
// default cell, full, an exact sensor, the default room, and the EEPROM that the instance has
// for it. It changes nothing but the build log, so a failure leaves the running light alone. Only a target with a light
// model is accepted. For another LED in the same light the firmware stays the one that runs.
func SwitchLight(ctx context.Context, p instance.Paths, spec instance.Spec, r control.LightRequest) (instance.Spec, error) {
	o := UpOptions{Target: r.Target, LED: r.LED, Plant: PlantOn}
	pc, err := o.resolvePlant()
	if err != nil {
		return spec, err
	}
	if r.Target == spec.Target && r.LED != "" && spec.Plant != nil {
		spec.Plant = pc
		return spec, nil
	}
	backend, err := ResolveBackend(ctx, "", r.Target, "")
	if err != nil {
		return spec, err
	}
	fw, err := ResolveFirmware(ctx, "", r.Target, backend, p.BuildLog())
	if err != nil {
		return spec, err
	}
	eeprom, err := instance.EEPROMFor(p, r.Target)
	if err != nil {
		return spec, err
	}
	spec.Target, spec.Backend, spec.Firmware, spec.EEPROM = r.Target, backend, fw, eeprom
	spec.Plant, spec.SimpleUI = pc, pc.Light.SimpleUI
	return spec, nil
}
