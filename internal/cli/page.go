// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/control"
)

// The commands of the operations that came with the web page.

// call connects to the instance of flag and runs fn on its client.
func call[T any](env *runEnv, flag InstanceFlag, fn func(context.Context, *control.Client) (T, error)) error {
	_, client, err := connect("", flag.Instance)
	if err != nil {
		return err
	}
	res, err := fn(env.context, client)
	env.result = res
	return err
}

// TailcapCmd is `asil tailcap`.
type TailcapCmd struct {
	Position string `arg:"" enum:"open,closed" help:"open or closed."`
	InstanceFlag
}

// Run implements `asil tailcap`.
func (c *TailcapCmd) Run(env *runEnv) error {
	closed := c.Position == control.TailcapClosed
	return call(env, c.InstanceFlag, func(ctx context.Context, cl *control.Client) (control.TailcapResult, error) {
		return cl.Tailcap(ctx, control.TailcapRequest{Closed: &closed})
	})
}

// CellCmd is `asil cell`.
type CellCmd struct {
	Battery string   `arg:"" optional:"" help:"Battery model id (default: the same type again; asil catalog lists those that fit)."`
	SOC     *float64 `name:"soc" help:"State of charge, 0 to 1 (default 1)."`
	InstanceFlag
}

// Run implements `asil cell`.
func (c *CellCmd) Run(env *runEnv) error {
	req := control.CellRequest{Battery: c.Battery, SOC: c.SOC}
	if err := req.Validate(); err != nil {
		return err
	}
	return call(env, c.InstanceFlag, func(ctx context.Context, cl *control.Client) (control.CellResult, error) {
		return cl.Cell(ctx, req)
	})
}

// PauseCmd is `asil pause`.
type PauseCmd struct{ InstanceFlag }

// Run implements `asil pause`.
func (c *PauseCmd) Run(env *runEnv) error {
	return call(env, c.InstanceFlag, func(ctx context.Context, cl *control.Client) (control.TimeResult, error) { return cl.Pause(ctx) })
}

// ResumeCmd is `asil resume`.
type ResumeCmd struct{ InstanceFlag }

// Run implements `asil resume`.
func (c *ResumeCmd) Run(env *runEnv) error {
	return call(env, c.InstanceFlag, func(ctx context.Context, cl *control.Client) (control.TimeResult, error) { return cl.Resume(ctx) })
}

// SpeedCmd is `asil speed`.
type SpeedCmd struct {
	Speed float64 `arg:"" help:"Factor, 0.01 to 1000."`
	InstanceFlag
}

// Run implements `asil speed`.
func (c *SpeedCmd) Run(env *runEnv) error {
	req := control.SpeedRequest{Speed: c.Speed}
	if err := req.Validate(); err != nil {
		return err
	}
	return call(env, c.InstanceFlag, func(ctx context.Context, cl *control.Client) (control.TimeResult, error) { return cl.Speed(ctx, req) })
}

// LightCmd is `asil light`.
type LightCmd struct {
	Target string `arg:"" optional:"" help:"Firmware target with a light model (asil catalog lists them); without it the light stays."`
	LED    string `name:"led" help:"LED model id (asil catalog lists those that fit; default: the light's own). The light starts anew, cold; without TARGET it keeps its cell and settings."`
	InstanceFlag
}

// Run implements `asil light`.
func (c *LightCmd) Run(env *runEnv) error {
	req := control.LightRequest{Target: c.Target, LED: c.LED}
	if err := req.Validate(); err != nil {
		return err
	}
	return call(env, c.InstanceFlag, func(ctx context.Context, cl *control.Client) (control.LightResult, error) {
		return cl.Light(ctx, req)
	})
}

// LiveCmd is `asil live`.
type LiveCmd struct{ InstanceFlag }

// Run implements `asil live`.
func (c *LiveCmd) Run(env *runEnv) error {
	return call(env, c.InstanceFlag, func(ctx context.Context, cl *control.Client) (control.Live, error) { return cl.Live(ctx) })
}

// HistoryCmd is `asil history`.
type HistoryCmd struct {
	Window string `default:"60s" help:"How far back, in sim time (Go duration, at most 1h)."`
	Points int    `default:"2000" help:"At most this many rows."`
	InstanceFlag
}

// Run implements `asil history`.
func (c *HistoryCmd) Run(env *runEnv) error {
	d, err := time.ParseDuration(c.Window)
	if err != nil {
		return apperr.Failed("invalid_argument", fmt.Sprintf("--window needs a Go duration (60s, 5m), got %q", c.Window), map[string]any{"window": c.Window})
	}
	req := control.HistoryRequest{WindowS: d.Seconds(), Points: c.Points}
	if err := req.Validate(); err != nil {
		return err
	}
	return call(env, c.InstanceFlag, func(ctx context.Context, cl *control.Client) (control.HistoryResult, error) {
		return cl.History(ctx, req)
	})
}

// CatalogCmd is `asil catalog`.
type CatalogCmd struct{ InstanceFlag }

// Run implements `asil catalog`.
func (c *CatalogCmd) Run(env *runEnv) error {
	return call(env, c.InstanceFlag, func(ctx context.Context, cl *control.Client) (control.Catalog, error) { return cl.Catalog(ctx) })
}

// RecordingCmd is `asil recording`.
type RecordingCmd struct {
	ID string `arg:"" help:"Recording id (asil catalog lists them)."`
	InstanceFlag
}

// Run implements `asil recording`.
func (c *RecordingCmd) Run(env *runEnv) error {
	return call(env, c.InstanceFlag, func(ctx context.Context, cl *control.Client) (control.Recording, error) {
		return cl.Recording(ctx, c.ID)
	})
}
