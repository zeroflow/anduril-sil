// SPDX-License-Identifier: GPL-3.0-or-later

package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/control"
)

const (
	// maxStreams is how many streams web clients may hold together (/ws and GET
	// /api/v1/watch), so that asil watch on the machine keeps its share of the 16.
	maxStreams = 8
	// writeBudget is how long one frame may take before the connection is given up.
	writeBudget = 10 * time.Second
	// readLimit bounds a message of the page.
	readLimit = 4 << 10

	// A page that holds the button must answer a ping every second within holdPong;
	// otherwise every idlePings seconds within idlePong.
	pingEvery = time.Second
	holdPong  = 2 * time.Second
	idlePings = 15
	idlePong  = 10 * time.Second
)

// streamBudget counts the streams of web clients.
type streamBudget struct{ n atomic.Int32 }

func (b *streamBudget) acquire() bool {
	if b.n.Add(1) > maxStreams {
		b.n.Add(-1)
		return false
	}
	return true
}

func (b *streamBudget) release() { b.n.Add(-1) }

// cappedWatch is the Control of the web API: Watch takes a slot of the budget first.
type cappedWatch struct {
	control.Control
	budget *streamBudget
}

func (c cappedWatch) Watch(ctx context.Context, req control.WatchRequest, send func(v any) error) error {
	if !c.budget.acquire() {
		return errTooManyStreams()
	}
	defer c.budget.release()
	return c.Control.Watch(ctx, req, send)
}

func errTooManyStreams() *apperr.Error {
	return apperr.Infra("too_many_streams",
		fmt.Sprintf("this instance already serves %d streams on its web port; close a page", maxStreams),
		map[string]any{"limit": maxStreams})
}

// fromPage is a message of the page; toPage the answer to it.
type fromPage struct {
	K    string `json:"k"`
	Down *bool  `json:"down"`
	ID   int64  `json:"id"`
}

type toPage struct {
	K     string        `json:"k"`
	ID    *int64        `json:"id,omitempty"`
	T     *int64        `json:"t,omitempty"`
	Error *apperr.Error `json:"error,omitempty"`
}

var errNoPong = errors.New("the browser did not answer a ping")

// holders numbers the connections; the driver knows who holds the button by it.
var holders atomic.Int64

// newWS serves GET /ws: the stream of Bench.StreamLive to the page, and the page's button.
// Whatever ends the connection, the button it holds is released.
func newWS(b Bench, o Options, budget *streamBudget) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The default origin check authorizes the request host; Accept answers a rejection itself.
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		conn.SetReadLimit(readLimit)
		ctx, stop := context.WithCancelCause(r.Context())
		defer stop(nil)

		send := func(v any) error {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(v); err != nil {
				return err
			}
			wctx, cancel := clock.WithTimeout(ctx, o.Clock, writeBudget)
			defer cancel()
			return conn.Write(wctx, websocket.MessageText, bytes.TrimSuffix(buf.Bytes(), []byte("\n")))
		}
		fail := func(err error) {
			ae := apperr.AsError(err)
			o.Log.Debug("page stream ended", "code", ae.Code, "error", ae.Message)
			_ = send(toPage{K: "error", Error: ae})
			_ = conn.Close(websocket.StatusTryAgainLater, ae.Code)
		}
		if !budget.acquire() {
			fail(errTooManyStreams())
			return
		}
		defer budget.release()

		btn := &button{bench: b, holder: holders.Add(1), send: send}
		msgs := make(chan []byte, 16)
		btnDone := make(chan struct{})
		go func() { // reads all the time, so that pongs arrive while the bench is busy
			defer close(msgs)
			for {
				_, raw, err := conn.Read(ctx)
				if err != nil {
					stop(err)
					return
				}
				select {
				case msgs <- raw:
				case <-ctx.Done():
					return
				}
			}
		}()
		go func() {
			defer close(btnDone)
			for raw := range msgs {
				if ctx.Err() == nil {
					btn.message(ctx, raw)
				}
			}
			btn.release()
		}()
		go keepAlive(ctx, conn, o.Clock, &btn.held, stop)

		err = b.StreamLive(ctx, send)
		switch {
		case ctx.Err() != nil: // the page is gone
			if errors.Is(context.Cause(ctx), errNoPong) {
				o.Log.Debug("page stream reaped", "reason", errNoPong.Error())
			}
		case err != nil:
			fail(err)
		default:
			_ = conn.Close(websocket.StatusNormalClosure, "")
		}
		stop(nil)
		_ = conn.CloseNow()
		<-btnDone
	})
}

// button carries out the messages of one page.
type button struct {
	bench  Bench
	holder int64
	held   atomic.Bool
	send   func(v any) error
}

func (b *button) message(ctx context.Context, raw []byte) {
	var m fromPage
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil || m.K != "button" || m.Down == nil {
		_ = b.send(toPage{K: "error", ID: &m.ID, Error: apperr.Failed("invalid_argument",
			`the page sends {"k": "button", "down": true, "id": 1}`, nil)})
		return
	}
	act := b.bench.Release
	if *m.Down {
		act = b.bench.Hold
	}
	t, err := act(ctx, b.holder)
	if err != nil {
		_ = b.send(toPage{K: "error", ID: &m.ID, Error: apperr.AsError(err)})
		return
	}
	b.held.Store(*m.Down)
	_ = b.send(toPage{K: "ack", ID: &m.ID, T: &t})
}

// release lets go of the button when the connection is gone. The bench does nothing if
// this page does not hold it.
func (b *button) release() {
	b.held.Store(false)
	_, _ = b.bench.Release(context.Background(), b.holder)
}

// keepAlive pings the page and stops the connection when it does not answer.
func keepAlive(ctx context.Context, conn *websocket.Conn, clk clock.Clock, held *atomic.Bool, stop context.CancelCauseFunc) {
	tick := clk.NewTicker(pingEvery)
	defer tick.Stop()
	// One ping of each kind at a time, and never on this goroutine: it must take every tick.
	var holding, idling atomic.Bool
	ping := func(busy *atomic.Bool, budget time.Duration) {
		if !busy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer busy.Store(false)
			pctx, cancel := clock.WithTimeout(ctx, clk, budget)
			defer cancel()
			if err := conn.Ping(pctx); err != nil && ctx.Err() == nil {
				stop(errNoPong)
			}
		}()
	}
	for n := 1; ; n++ {
		select {
		case <-tick.C():
			if held.Load() {
				ping(&holding, holdPong)
			}
			if n%idlePings == 0 {
				ping(&idling, idlePong)
			}
		case <-ctx.Done():
			return
		}
	}
}
