// SPDX-License-Identifier: GPL-3.0-or-later

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/control"
	"github.com/zeroflow/anduril-sil/internal/instance"
	"github.com/zeroflow/anduril-sil/internal/plant"
	"github.com/zeroflow/anduril-sil/internal/recordings"
	"github.com/zeroflow/anduril-sil/ui"
)

// The operations that came with the web page, and the page's stream.

const (
	liveEvery     = 50 * time.Millisecond
	liveHeartbeat = time.Second
	liveRows      = 250
)

// snapshotMsg is the first message of the page's stream, liveMsg every later one.
type snapshotMsg struct {
	K        string       `json:"k"`
	State    control.Live `json:"state"`
	Columns  []string     `json:"columns"`
	SampleUs int64        `json:"sample_us"`
}

type liveMsg struct {
	K       string           `json:"k"`
	State   control.Live     `json:"state"`
	Samples []control.Sample `json:"samples"`
}

// StreamLive implements web.Bench. It reads the recorder at its own pace, so a slow page
// costs the driver nothing and gets its rows thinned out.
func (s *supervisor) StreamLive(ctx context.Context, send func(v any) error) error {
	if !s.joinStream() {
		return errStopping()
	}
	defer s.streams.Done()
	_, _, cur, _ := s.d.LiveSince(cursor{}, true) // the past is in history
	state, err := s.Live(ctx)
	if err != nil {
		return err
	}
	if err := send(snapshotMsg{K: "snapshot", State: state, Columns: control.Columns, SampleUs: control.SampleUs}); err != nil {
		return err
	}
	tick := s.clock.NewTicker(liveEvery)
	defer tick.Stop()
	sent := s.clock.Now()
	for {
		select {
		case <-tick.C():
			now := s.clock.Now()
			state, rows, next, ok := s.d.LiveSince(cur, now-sent >= liveHeartbeat)
			if !ok {
				continue
			}
			cur, sent = next, now
			s.dress(&state)
			if err := send(liveMsg{K: "live", State: state, Samples: thin(rows, liveRows)}); err != nil {
				return err
			}
		case <-s.ending:
			return send(s.stoppedLine())
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// joinStream counts a stream in; false once shutdown has begun.
func (s *supervisor) joinStream() bool {
	s.streamMu.Lock()
	defer s.streamMu.Unlock()
	if s.closing {
		return false
	}
	s.streams.Add(1)
	return true
}

// Hold implements web.Bench.
func (s *supervisor) Hold(ctx context.Context, holder int64) (int64, error) {
	return s.d.Hold(ctx, holder)
}

// Release implements web.Bench.
func (s *supervisor) Release(ctx context.Context, holder int64) (int64, error) {
	return s.d.Release(ctx, holder)
}

// staticFS is the page: the one in the binary, or --ui-dir.
func (s *supervisor) staticFS() fs.FS {
	if dir := s.spec.Web.UIDir; dir != "" {
		return os.DirFS(dir)
	}
	return ui.FS()
}

// Live implements control.Control.
func (s *supervisor) Live(context.Context) (control.Live, error) {
	l, err := s.d.Live()
	s.dress(&l)
	return l, err
}

// ui is the UI that the firmware's EEPROM holds; nil when its layout is not known. The firmware
// saves every change of it at once, and a boot reads it back.
func (s *supervisor) ui() *string {
	where := s.spec.SimpleUI
	if where == nil {
		return nil
	}
	f, err := os.Open(s.spec.EEPROM)
	if errors.Is(err, os.ErrNotExist) {
		return control.UIName(where.Default)
	}
	if err != nil {
		return nil
	}
	defer f.Close()
	buf := make([]byte, where.EEPROM+1)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	return control.UIName(where.Active(buf[:n]))
}

// History implements control.Control.
func (s *supervisor) History(_ context.Context, r control.HistoryRequest) (control.HistoryResult, error) {
	return s.d.History(r)
}

// Tailcap implements control.Control.
func (s *supervisor) Tailcap(ctx context.Context, r control.TailcapRequest) (control.TailcapResult, error) {
	return s.d.Tailcap(ctx, *r.Closed)
}

// Cell implements control.Control.
func (s *supervisor) Cell(ctx context.Context, r control.CellRequest) (control.CellResult, error) {
	if s.spec.Plant == nil {
		return control.CellResult{}, errNoPlant()
	}
	var bat *plant.Battery
	if r.Battery != "" {
		b, err := s.library().Cell(&s.spec.Plant.Light, r.Battery)
		if err != nil {
			return control.CellResult{}, err
		}
		bat = &b
	}
	soc := 1.0
	if r.SOC != nil {
		soc = *r.SOC
	}
	return s.d.Cell(ctx, bat, soc)
}

// Pause implements control.Control.
func (s *supervisor) Pause(ctx context.Context) (control.TimeResult, error) {
	return s.d.Pause(ctx, true)
}

// Resume implements control.Control.
func (s *supervisor) Resume(ctx context.Context) (control.TimeResult, error) {
	return s.d.Pause(ctx, false)
}

// Speed implements control.Control.
func (s *supervisor) Speed(ctx context.Context, r control.SpeedRequest) (control.TimeResult, error) {
	return s.d.Speed(ctx, r.Speed)
}

func (s *supervisor) library() plant.Library { return plant.Library{Root: s.spec.Repo} }

// Catalog implements control.Control.
func (s *supervisor) Catalog(context.Context) (control.Catalog, error) {
	c := control.Catalog{LEDs: []control.CatalogLEDType{}, Cells: []control.CatalogCell{}, Lights: []control.CatalogOther{}, Recordings: []control.RecordingInfo{}}
	if s.spec.Repo == "" {
		return c, nil // started outside the checkout, without a plant
	}
	lib := s.library()
	lights, err := lib.Lights()
	if err != nil {
		return c, err
	}
	running, err := runningByTarget()
	if err != nil {
		return c, err
	}
	for i := range lights {
		l := &lights[i]
		o := control.CatalogOther{ID: l.ID, Name: l.FullName(), Brand: l.Brand, Tier: l.Tier, Target: l.Target, Running: running[l.Target],
			Command: fmt.Sprintf("asil up NAME --target %s --web", l.Target)}
		if o.Running == nil {
			o.Running = []control.CatalogRunning{}
		}
		c.Lights = append(c.Lights, o)
	}
	if s.spec.Plant == nil {
		return c, nil
	}
	light := &s.spec.Plant.Light
	led := &s.spec.Plant.LED
	c.Light = Describe(light, led)
	leds, err := lib.LEDs()
	if err != nil {
		return c, err
	}
	c.LEDs = LEDsFor(light, leds, led.ID)
	bats, err := lib.Batteries()
	if err != nil {
		return c, err
	}
	c.Cells = CellsFor(light, bats)
	if led.ID != light.LED.Model {
		return c, nil // the recordings show the light with its own LED
	}
	c.Recordings, err = recordings.List(s.spec.Repo, light.ID)
	return c, err
}

// CellsFor are the cells that fit light, for the catalogue.
func CellsFor(light *plant.Light, bats []plant.Battery) []control.CatalogCell {
	cells := []control.CatalogCell{}
	for i := range bats {
		if b := &bats[i]; light.Takes(b) {
			cells = append(cells, control.CatalogCell{ID: b.ID, FormFactor: b.FormFactor, CapacityAh: b.CapacityAh,
				FullV: b.OCV(1), Default: b.ID == light.Battery.Default})
		}
	}
	return cells
}

// LEDsFor are the LEDs that fit light, for the catalogue.
func LEDsFor(light *plant.Light, leds []plant.LED, chosen string) []control.CatalogLEDType {
	out := []control.CatalogLEDType{}
	for _, m := range light.LEDsFor(leds, chosen) {
		t := control.CatalogLEDType{ID: m.ID, Name: m.Name(), Maker: m.Maker, HouseBrand: m.HouseBrand, Type: m.Type, VoltageV: m.VoltageV, RatedA: m.RatedA, TestedToA: m.TestedToA(),
			Sources: m.Sources, Default: m.ID == light.LED.Model}
		t.Tier, t.TierNote = light.TierWith(m.ID)
		if to := m.DatasheetToA(); to > 0 {
			t.DatasheetToA = &to
		}
		out = append(out, t)
	}
	return out
}

// channelNames are the channels of the light, one for a boost driver.
func channelNames(l *plant.Light) []string {
	out := []string{}
	for _, ch := range l.Channels {
		out = append(out, ch.Name)
	}
	if len(out) == 0 {
		return []string{plant.MainChannel}
	}
	return out
}

// Describe is light, with the LED that it has, in the catalogue.
func Describe(l *plant.Light, led *plant.LED) *control.CatalogLight {
	out := &control.CatalogLight{ID: l.ID, Name: l.FullName(), Target: l.Target, Lumens: control.CatalogLumens{Estimate: true},
		LED:  control.CatalogLED{Model: led.ID, Count: l.LEDCount()},
		LEDs: []control.CatalogLEDs{{Model: led.ID, Count: l.LEDCount(), Channels: channelNames(l)}}}
	for _, ch := range l.Channels {
		out.Channels = append(out.Channels, control.CatalogChannel{Name: ch.Name, LEDs: ch.LEDs})
	}
	if len(out.Channels) == 0 {
		out.Channels = []control.CatalogChannel{{Name: plant.MainChannel, LEDs: l.LEDCount()}}
	}
	if b := l.LumensBasis; b != "" {
		out.Lumens.Basis = &b
	}
	if l.SimpleUI != nil {
		out.FreshUI = control.UIName(l.SimpleUI.Default)
	}
	if m := l.Measured; m != nil {
		out.Measured = &control.CatalogMeasured{SensorOffsetC: m.SensorOffset, Source: m.Source}
	}
	if l.Aux != nil {
		out.Aux = &control.CatalogPlace{Place: plant.PlaceFront}
		if l.Aux.Place != "" {
			out.Aux.Place = l.Aux.Place
		}
	}
	if l.Aux1 != nil {
		out.Aux1 = &control.CatalogPlace{Place: l.Aux1.Place}
	}
	return out
}

// runningByTarget lists the live instances by their target.
func runningByTarget() (map[string][]control.CatalogRunning, error) {
	names, err := instance.Live()
	if err != nil {
		return nil, err
	}
	out := map[string][]control.CatalogRunning{}
	for _, name := range names {
		p, err := instance.PathsFor(name)
		if err != nil {
			continue
		}
		rf, err := instance.ReadRunFile(p)
		if err != nil {
			continue // stopped meanwhile
		}
		r := control.CatalogRunning{Instance: name}
		if rf.Web != nil {
			r.URL = &rf.Web.URL
		}
		out[rf.Target] = append(out[rf.Target], r)
	}
	return out, nil
}

// Recording implements control.Control.
func (s *supervisor) Recording(_ context.Context, id string) (control.Recording, error) {
	if s.spec.Plant == nil {
		return control.Recording{}, apperr.Failed("unknown_recording", "recordings belong to a light model; this instance runs without one",
			map[string]any{"id": id})
	}
	return recordings.Load(s.spec.Repo, s.spec.Plant.Light.ID, id)
}
