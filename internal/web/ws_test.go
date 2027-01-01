// SPDX-License-Identifier: GPL-3.0-or-later

package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"

	"github.com/zeroflow/anduril-sil/internal/apperr"
	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/control"
)

// bench is a Bench with a stream of one snapshot and then a live message every 100 ms, and
// a button that remembers its holder.
type bench struct {
	control.Control
	streams atomic.Int32
	stop    chan struct{} // ends the stream like a stopping instance
	err     error         // StreamLive's answer after the snapshot

	mu     sync.Mutex
	holder int64
	log    []string
}

func (*bench) Status(context.Context) (control.Status, error) {
	return control.Status{Schema: 1, Instance: "t"}, nil
}

func (b *bench) StreamLive(ctx context.Context, send func(any) error) error {
	b.streams.Add(1)
	if err := send(map[string]any{"k": "snapshot"}); err != nil {
		return err
	}
	if b.err != nil {
		return b.err
	}
	for {
		tick, cancel := clock.WithTimeout(ctx, rt, 100*time.Millisecond)
		select {
		case <-b.stop:
			cancel()
			return send(map[string]any{"k": "stopped"})
		case <-tick.Done():
			cancel()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := send(map[string]any{"k": "live"}); err != nil {
			return err
		}
	}
}

func (b *bench) Hold(_ context.Context, holder int64) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.holder != 0 {
		return 0, apperr.Failed("button_busy", "busy", nil)
	}
	b.holder = holder
	b.log = append(b.log, "down")
	return 5, nil
}

func (b *bench) Release(_ context.Context, holder int64) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.holder == holder {
		b.holder = 0
		b.log = append(b.log, "up")
	}
	return 6, nil
}

func (b *bench) held() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.holder != 0
}

func wsURL(srv *httptest.Server) string { return "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws" }

func dial(t *testing.T, srv *httptest.Server) *websocket.Conn {
	t.Helper()
	ctx, cancel := within(5 * time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, wsURL(srv), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	return c
}

// next returns the next frame that is not live.
func next(t *testing.T, c *websocket.Conn) string {
	t.Helper()
	ctx, cancel := within(5 * time.Second)
	defer cancel()
	for {
		_, raw, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if string(raw) != `{"k":"live"}` {
			return string(raw)
		}
	}
}

func say(t *testing.T, c *websocket.Conn, s string) {
	t.Helper()
	ctx, cancel := within(5 * time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, []byte(s)); err != nil {
		t.Fatal(err)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	ctx, cancel := within(5 * time.Second)
	defer cancel()
	for !ok() {
		if rt.Sleep(ctx, 5*time.Millisecond) != nil {
			t.Fatalf("not in time: %s", what)
		}
	}
}

// The button of the page: acknowledged, refused when busy, released with the connection.
func TestButton(t *testing.T) {
	b := &bench{}
	srv := httptest.NewServer(NewHandler(b, Options{}))
	defer srv.Close()
	one, two := dial(t, srv), dial(t, srv)
	for _, c := range []*websocket.Conn{one, two} {
		if got := next(t, c); got != `{"k":"snapshot"}` {
			t.Fatalf("first frame %s", got)
		}
	}
	say(t, one, `{"k":"button","down":true,"id":7}`)
	if got := next(t, one); got != `{"k":"ack","id":7,"t":5}` {
		t.Errorf("down: %s", got)
	}
	say(t, two, `{"k":"button","down":true,"id":0}`)
	if got := next(t, two); !strings.HasPrefix(got, `{"k":"error","id":0,"error":{"code":"button_busy"`) {
		t.Errorf("second page: %s", got)
	}
	say(t, two, `{"k":"button","down":false,"id":1}`)
	if got := next(t, two); got != `{"k":"ack","id":1,"t":6}` || !b.held() {
		t.Errorf("release by the other page: %s, held %v", got, b.held())
	}
	say(t, one, `{"k":"button","down":false,"id":8}`)
	if got := next(t, one); got != `{"k":"ack","id":8,"t":6}` || b.held() {
		t.Errorf("up: %s", got)
	}
	for _, bad := range []string{`x`, `{"k":"press","id":9}`, `{"k":"button","id":9}`, `{"k":"button","down":true,"id":9,"x":1}`} {
		say(t, one, bad)
		if got := next(t, one); !strings.Contains(got, `"invalid_argument"`) {
			t.Errorf("%s: %s", bad, got)
		}
	}
	// the connection goes away without a word
	say(t, one, `{"k":"button","down":true,"id":10}`)
	next(t, one)
	_ = one.CloseNow()
	eventually(t, "release after the connection is lost", func() bool { return !b.held() })
	// down and close right behind it: never left down
	for range 20 {
		c := dial(t, srv)
		say(t, c, `{"k":"button","down":true,"id":1}`)
		_ = c.CloseNow()
	}
	eventually(t, "all connections gone", func() bool {
		b.mu.Lock()
		defer b.mu.Unlock()
		downs, ups := strings.Count(strings.Join(b.log, " "), "down"), strings.Count(strings.Join(b.log, " "), "up")
		return b.holder == 0 && downs == ups
	})
}

// A page that is gone without closing (no pong) loses the button after 1 s + 2 s.
func TestDeadPageReleases(t *testing.T) {
	b := &bench{}
	clk := clock.NewManual()
	srv := httptest.NewServer(NewHandler(b, Options{Clock: clk}))
	defer srv.Close()
	c := dial(t, srv)
	next(t, c)
	say(t, c, `{"k":"button","down":true,"id":1}`)
	next(t, c)
	// from here on the page does not read, so it answers no ping
	for range 8 {
		if !b.held() {
			break
		}
		clk.Advance(500 * time.Millisecond)
		ctx, cancel := within(50 * time.Millisecond)
		_ = rt.Sleep(ctx, 40*time.Millisecond)
		cancel()
	}
	eventually(t, "release of a dead page", func() bool { return !b.held() })
}

func TestStreamEnds(t *testing.T) {
	b := &bench{stop: make(chan struct{})}
	srv := httptest.NewServer(NewHandler(b, Options{}))
	defer srv.Close()
	c := dial(t, srv)
	next(t, c)
	close(b.stop)
	if got := next(t, c); got != `{"k":"stopped"}` {
		t.Errorf("last frame %s", got)
	}
	ctx, cancel := within(5 * time.Second)
	defer cancel()
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Errorf("close: %v", err)
	}

	srv2 := httptest.NewServer(NewHandler(&bench{err: apperr.Failed("stopping", "x", nil)}, Options{}))
	defer srv2.Close()
	c = dial(t, srv2)
	next(t, c)
	if got := next(t, c); got != `{"k":"error","error":{"code":"stopping","message":"x"}}` {
		t.Errorf("error frame %s", got)
	}
}

// Eight streams, the ninth is told why; a closed one frees its slot.
func TestStreamCap(t *testing.T) {
	b := &bench{}
	srv := httptest.NewServer(NewHandler(b, Options{}))
	defer srv.Close()
	var conns []*websocket.Conn
	for range maxStreams {
		c := dial(t, srv)
		next(t, c)
		conns = append(conns, c)
	}
	if got := next(t, dial(t, srv)); !strings.Contains(got, `"too_many_streams"`) {
		t.Errorf("one too many: %s", got)
	}
	res, err := http.Get(srv.URL + "/api/v1/watch")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 500 || !strings.Contains(string(body), "too_many_streams") {
		t.Errorf("watch over the cap: %d %s", res.StatusCode, body)
	}
	_ = conns[0].CloseNow()
	eventually(t, "a free slot", func() bool {
		ctx, cancel := within(time.Second)
		defer cancel()
		c, _, err := websocket.Dial(ctx, wsURL(srv), nil)
		if err != nil {
			return false
		}
		defer c.CloseNow()
		_, raw, err := c.Read(ctx)
		return err == nil && string(raw) == `{"k":"snapshot"}`
	})
}

func TestReadLimit(t *testing.T) {
	srv := httptest.NewServer(NewHandler(&bench{}, Options{}))
	defer srv.Close()
	c := dial(t, srv)
	next(t, c)
	say(t, c, fmt.Sprintf(`{"k":"button","x":"%s"}`, strings.Repeat("a", readLimit)))
	ctx, cancel := within(5 * time.Second)
	defer cancel()
	for {
		if _, _, err := c.Read(ctx); err != nil {
			if ctx.Err() != nil {
				t.Error("an oversized frame did not close the connection")
			}
			return
		}
	}
}

func TestHandler(t *testing.T) {
	h := NewHandler(&bench{}, Options{Static: fstest.MapFS{"index.html": {Data: []byte("page")}}})
	get := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader("{}")))
		return rec
	}
	if rec := get("GET", "/"); rec.Code != 200 || rec.Body.String() != "page" {
		t.Errorf("GET /: %d %s", rec.Code, rec.Body)
	}
	if rec := get("POST", "/"); rec.Code != 405 {
		t.Errorf("POST /: %d", rec.Code)
	}
	if rec := get("POST", "/api/v1/down"); rec.Code != 403 || !strings.Contains(rec.Body.String(), "operation_not_allowed") {
		t.Errorf("down: %d %s", rec.Code, rec.Body)
	}
	var st control.Status
	if rec := get("GET", "/api/v1/status"); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &st) != nil || st.Instance != "t" {
		t.Errorf("status: %d %s", rec.Code, rec.Body)
	}
}

func testHandler() http.Handler {
	return NewHandler(&bench{}, Options{Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}, "js/app.js": {Data: []byte("1")}}})
}
