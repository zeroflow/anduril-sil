// SPDX-License-Identifier: GPL-3.0-or-later

package plant

import (
	"math"
	"strings"
	"testing"

	"github.com/zeroflow/anduril-sil/internal/apperr"
)

// plant-model "Delay of the temperature sensor": the firmware's reading follows the driver
// board with one time constant, and without the key it is the board's temperature.
func TestSensorDelay(t *testing.T) {
	const file = "plant/lights/test-light.toml"
	bad := strings.Replace(linearLight, "k_driver_ambient_w_per_k = 0.2\n", "k_driver_ambient_w_per_k = 0.2\nsensor_delay_s = -1\n", 1)
	_, _, err := testRepo(t, map[string]string{file: bad}).Light("test/linear")
	if e, ok := err.(*apperr.Error); !ok || !strings.Contains(e.Error(), "sensor_delay_s") {
		t.Errorf("negative: %v, want an error that names sensor_delay_s", err)
	}

	cfg := d1v2Config(t)
	th := &cfg.Light.Thermal
	run := func(delay float64, seconds float64) state {
		th.SensorDelayS = delay
		s := state{soc: 1, tHead: 25, tDriver: 40, tBody: 25, tSensor: 25, ambient: 25}
		for range int(seconds * 100) {
			s.tDriver = 40 // held
			s.advance(cfg, operating{}, 0.01)
		}
		s.tDriver = 40
		return s
	}
	s := run(5, 5)
	if want := 40 - 15*math.Exp(-1); math.Abs(s.sensed(th)-want) > 0.1 {
		t.Errorf("one time constant after a step of 15 C: %g C, want %g", s.sensed(th), want)
	}
	if s = run(0, 5); s.sensed(th) != s.tDriver {
		t.Errorf("without a delay: %g C, want the board's %g", s.sensed(th), s.tDriver)
	}

	// the delay changes only what the firmware reads
	a, b := run(0, 60), run(8, 60)
	if a.tDriver != b.tDriver || a.tHead != b.tHead || a.tBody != b.tBody {
		t.Errorf("the delay changed the plant: %+v, %+v", a, b)
	}
}
