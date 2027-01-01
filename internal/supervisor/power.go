// SPDX-License-Identifier: GPL-3.0-or-later

package supervisor

import (
	"context"
	"fmt"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/events"
	"github.com/zeroflow/anduril-sil/internal/instance"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// The driver's requests that came with the web page: power, cell, how time runs, the held
// button, and the views of the recorder.

// cutPower ends the firmware on the spot. Its outputs are gone, the EEPROM file holds what
// it wrote, and the plant goes on with a dark light. A halted instance leaves that state.
func (d *Driver) cutPower() {
	if d.sess != nil {
		end, err := d.sess.Stop()
		d.sess = nil
		d.setFwPID(0)
		d.cfg.Log.Info("power cut", "t", d.now, "reason", end.Reason, "error", err)
		d.emit(events.Event{T: d.now, K: "end", Reason: control.EndPowerCut, Status: end.Status})
	}
	d.update(func(st *control.Status, _ *recorder) { forgetOutputs(st) })
	if d.halted {
		d.halted = false
		d.simStart, d.wallStart = d.now, d.cfg.Clock.Now() // the halt is not a lag
	}
	if d.halfPressed {
		d.halfPressed = false
		d.enqueue(queued{t: d.now, ch: "button", v: 0})
		d.applyDue()
	}
	if d.plant != nil {
		d.plant.ResetOutputs(d.now)
		d.plantStep()
	}
}

// powerUp boots the firmware at the current sim time. The wall time that takes is no lag.
func (d *Driver) powerUp() error {
	target := max(d.now, d.target(d.cfg.Clock.Now()))
	d.offset = d.now
	err := d.boot()
	if !d.paused {
		d.simStart, d.wallStart = target, d.cfg.Clock.Now()
	}
	if err != nil {
		d.halt()
		return apperr.Infra("firmware_start_failed", "the firmware did not start: "+err.Error(), nil)
	}
	d.emit(events.Event{T: d.now, K: "phase", Phase: control.PhaseReady})
	return nil
}

// Settings is spec with what has been set since the start: speed, pause, the fixed inputs, and the
// plant's cell with its charge, room temperature and sensor error. Only after Done.
func (d *Driver) Settings(spec instance.Spec) instance.Spec {
	spec.Speed, spec.Paused = d.speed, d.paused
	if d.plant == nil {
		spec.VBat, spec.Temp = d.inputs["vbat"], d.inputs["temp"]
		return spec
	}
	pc := d.plant.Now()
	spec.Plant = &pc
	return spec
}

func (d *Driver) tailcap() string {
	if d.open {
		return control.TailcapOpen
	}
	return control.TailcapClosed
}

// Tailcap opens or closes the tailcap.
func (d *Driver) Tailcap(ctx context.Context, closed bool) (control.TailcapResult, error) {
	var res control.TailcapResult
	var rerr error
	err := d.call(ctx, func() {
		if closed == d.open {
			d.open = !closed
			d.update(func(st *control.Status, _ *recorder) {
				st.Tailcap = ""
				if d.open {
					st.Tailcap = control.TailcapOpen
				}
			})
			d.mark("tailcap", "tailcap "+d.tailcap())
			if d.open {
				d.cutPower()
				d.emit(events.Event{T: d.now, K: "phase", Phase: control.PhaseOff})
			} else {
				rerr = d.powerUp()
			}
		}
		res = control.TailcapResult{T: d.now, Tailcap: d.tailcap()}
	})
	if err != nil {
		return control.TailcapResult{}, err
	}
	return res, rerr
}

// Cell swaps the cell; a nil bat keeps the type.
func (d *Driver) Cell(ctx context.Context, bat *plant.Battery, soc float64) (control.CellResult, error) {
	var res control.CellResult
	var rerr error
	err := d.call(ctx, func() {
		if d.plant == nil {
			rerr = errNoPlant()
			return
		}
		b := d.plant.Config().Battery
		if bat != nil {
			b = *bat
		}
		if !d.open {
			d.cutPower()
		}
		d.plant.SetCell(d.now, b, soc)
		d.plantStep()
		d.update(func(st *control.Status, _ *recorder) { st.Plant.Battery = b.ID })
		d.mark("cell", fmt.Sprintf("cell %s %.0f %%", b.ID, soc*100))
		if !d.open {
			rerr = d.powerUp()
		}
		res = control.CellResult{T: d.now, Battery: b.ID, SOC: soc, Tailcap: d.tailcap()}
	})
	if err != nil {
		return control.CellResult{}, err
	}
	return res, rerr
}

func errNoPlant() error {
	return apperr.Failed("wrong_mode", "a cell needs the plant; this instance runs without one (--plant none or a target without a light model)", nil)
}

// retime runs change between two stretches of real time: what was due before stays due.
func (d *Driver) retime(ctx context.Context, change func()) (control.TimeResult, error) {
	var res control.TimeResult
	var rerr error
	err := d.call(ctx, func() {
		if d.cfg.Manual {
			rerr = apperr.Failed("wrong_mode", "time moves only with step and press in manual mode", nil)
			return
		}
		wall := d.cfg.Clock.Now()
		if d.paused || d.halted {
			d.simStart = max(d.simStart, d.now)
		} else {
			d.simStart = d.target(wall)
		}
		d.wallStart = wall
		change()
		d.update(func(st *control.Status, rec *recorder) {
			st.Paused, st.Speed = d.paused, d.speed
			if d.paused {
				st.LagUs = 0
			}
			if rec != nil {
				rec.repace()
			}
		})
		res = control.TimeResult{T: d.now, Paused: d.paused, Speed: d.speed}
	})
	if err != nil {
		return control.TimeResult{}, err
	}
	return res, rerr
}

// Pause stops or resumes time.
func (d *Driver) Pause(ctx context.Context, paused bool) (control.TimeResult, error) {
	return d.retime(ctx, func() {
		if d.paused == paused {
			return
		}
		d.paused = paused
		if paused {
			d.mark("pause", "paused")
		} else {
			d.mark("resume", "resumed")
		}
	})
}

// Speed changes the real-time factor.
func (d *Driver) Speed(ctx context.Context, speed float64) (control.TimeResult, error) {
	return d.retime(ctx, func() {
		if d.speed != speed {
			d.speed = speed
			d.mark("speed", fmt.Sprintf("speed %g", speed))
		}
	})
}

// pressed reports whether the button is down or a press sequence runs.
func (d *Driver) pressed() bool { return len(d.presses) > 0 || d.inputs["button"] == 1 }

// Hold presses the button for holder (not 0) until Release or a set button=0.
func (d *Driver) Hold(ctx context.Context, holder int64) (t int64, err error) {
	var rerr error
	err = d.call(ctx, func() {
		if rerr = d.refuse(); rerr != nil {
			return
		}
		if d.pressed() {
			rerr = apperr.Failed("button_busy", "the button is pressed or a press is in progress", nil)
			return
		}
		d.holder = holder
		d.enqueue(queued{t: d.now, ch: "button", v: 1})
		d.applyDue()
		t = d.now
	})
	if err != nil {
		return 0, err
	}
	return t, rerr
}

// Release lets go of the button if holder holds it. It works in every state.
func (d *Driver) Release(ctx context.Context, holder int64) (t int64, err error) {
	err = d.call(ctx, func() {
		if d.holder == holder {
			d.holder = 0
			d.enqueue(queued{t: d.now, ch: "button", v: 0})
			d.applyDue()
		}
		t = d.now
	})
	return t, err
}

// ---------------------------------------------------------------- views

func errNoWeb(op string) error {
	return apperr.Failed("wrong_mode", op+" needs the web page's recorder; start the instance with asil up --web", nil)
}

// Live returns the state for the page.
func (d *Driver) Live() (control.Live, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.rec == nil {
		return control.Live{}, errNoWeb("live")
	}
	return d.rec.live(&d.st, d.cfg.Session), nil
}

// cursor is how far a stream has read the recorder.
type cursor struct {
	sample  int64
	version uint64
}

// LiveSince returns the state and the samples after c, and the next cursor. ok is false
// when nothing has changed since c and force is not set. Needs Record.
func (d *Driver) LiveSince(c cursor, force bool) (live control.Live, rows []control.Sample, next cursor, ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if c.version == d.rec.version && !force {
		return live, nil, c, false
	}
	rows, next.sample = d.rec.since(c.sample)
	next.version = d.rec.version
	return d.rec.live(&d.st, d.cfg.Session), rows, next, true
}

// History returns the recent samples and marks. Only the copy is made under the lock.
func (d *Driver) History(r control.HistoryRequest) (control.HistoryResult, error) {
	res, rows, err := d.past(int64(r.WindowS * 1e6))
	res.Samples = thin(rows, r.Points)
	return res, err
}

func (d *Driver) past(window int64) (res control.HistoryResult, rows []control.Sample, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.rec == nil {
		return res, nil, errNoWeb("history")
	}
	from := d.st.T - window
	rows, _ = d.rec.since(d.rec.next - window/control.SampleUs - 1)
	for len(rows) > 0 && rows[0].T < from {
		rows = rows[1:]
	}
	res = control.HistoryResult{Session: d.cfg.Session, T: d.st.T, SampleUs: control.SampleUs, Columns: control.Columns, Marks: []control.Mark{}}
	for _, m := range d.rec.marks {
		if m.T >= from {
			res.Marks = append(res.Marks, m)
		}
	}
	return res, rows, nil
}
