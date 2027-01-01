//go:build uitest

// SPDX-License-Identifier: GPL-3.0-or-later

// A small DevTools client, after internal/cdptest of esphome-sil.

package uitest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/zeroflow/anduril-sil/internal/clock"
)

func chromePath(t *testing.T) string {
	if p := os.Getenv("ASIL_CHROME"); p != "" {
		return p
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	t.Skip("no Chrome; install google-chrome or set ASIL_CHROME")
	return ""
}

type page struct {
	t       *testing.T
	ctx     context.Context
	ws      *websocket.Conn
	session string

	mu      sync.Mutex
	next    int
	pending map[int]chan cdpReply
	errors  []string
}

type cdpReply struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// The tests watch a real browser, so their clock is the real one.
var clk = clock.NewReal()

func pause(d time.Duration) { _ = clk.Sleep(context.Background(), d) }

// openPage starts a Chrome of its own, opens url in it and ends it with the test.
func openPage(t *testing.T, url string) *page {
	t.Helper()
	bin := chromePath(t)
	dir, err := os.MkdirTemp("", "asil-chrome-")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
		"--user-data-dir="+dir, "--remote-debugging-port=0", "--window-size=1600,1000",
		"--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1", "about:blank")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := clock.WithTimeout(context.Background(), clk, 60*time.Second)
	p := &page{t: t, ctx: ctx, pending: map[int]chan cdpReply{}}
	t.Cleanup(func() {
		if p.ws != nil {
			_ = p.ws.CloseNow()
		}
		cancel()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
		_ = os.RemoveAll(dir)
	})
	var lines []string
	eventually(t, "the DevTools port", func() bool {
		raw, err := os.ReadFile(filepath.Join(dir, "DevToolsActivePort"))
		lines = strings.Split(strings.TrimSpace(string(raw)), "\n")
		return err == nil && len(lines) == 2
	})
	p.ws, _, err = websocket.Dial(ctx, "ws://127.0.0.1:"+lines[0]+lines[1], nil)
	if err != nil {
		t.Fatal(err)
	}
	p.ws.SetReadLimit(64 << 20)
	go p.read()

	var target struct {
		TargetID string `json:"targetId"`
	}
	p.call("Target.createTarget", map[string]any{"url": "about:blank"}, &target)
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	p.call("Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached)
	p.session = attached.SessionID
	for _, m := range []string{"Page.enable", "Runtime.enable", "Log.enable"} {
		p.call(m, nil, nil)
	}
	p.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": 1600, "height": 1000, "deviceScaleFactor": 1, "mobile": false}, nil)
	p.call("Page.navigate", map[string]any{"url": url}, nil)
	return p
}

func (p *page) read() {
	for {
		_, raw, err := p.ws.Read(p.ctx)
		if err != nil {
			return
		}
		var m cdpReply
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		p.mu.Lock()
		switch {
		case m.ID != 0:
			if ch := p.pending[m.ID]; ch != nil {
				ch <- m
				delete(p.pending, m.ID)
			}
		case m.Method == "Runtime.exceptionThrown", m.Method == "Log.entryAdded" && strings.Contains(string(m.Params), `"level":"error"`):
			p.errors = append(p.errors, string(m.Params))
		}
		p.mu.Unlock()
	}
}

func (p *page) call(method string, params, out any) {
	p.t.Helper()
	p.mu.Lock()
	p.next++
	id := p.next
	ch := make(chan cdpReply, 1)
	p.pending[id] = ch
	p.mu.Unlock()
	msg := map[string]any{"id": id, "method": method}
	if params != nil {
		msg["params"] = params
	}
	if p.session != "" {
		msg["sessionId"] = p.session
	}
	raw, _ := json.Marshal(msg)
	if err := p.ws.Write(p.ctx, websocket.MessageText, raw); err != nil {
		p.t.Fatalf("%s: %v", method, err)
	}
	select {
	case r := <-ch:
		if r.Error != nil {
			p.t.Fatalf("%s: %s", method, r.Error.Message)
		}
		if out != nil {
			if err := json.Unmarshal(r.Result, out); err != nil {
				p.t.Fatalf("%s: %v", method, err)
			}
		}
	case <-p.ctx.Done():
		p.t.Fatalf("%s: %v", method, p.ctx.Err())
	}
}

// eval runs a JavaScript expression and returns its value.
func (p *page) eval(js string) any {
	p.t.Helper()
	var r struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
		ExceptionDetails json.RawMessage `json:"exceptionDetails"`
	}
	p.call("Runtime.evaluate", map[string]any{"expression": js, "awaitPromise": true, "returnByValue": true}, &r)
	if r.ExceptionDetails != nil {
		p.t.Fatalf("eval %s: %s", js, r.ExceptionDetails)
	}
	return r.Result.Value
}

func (p *page) text(selector string) string {
	p.t.Helper()
	return fmt.Sprint(p.eval(fmt.Sprintf("document.querySelector(%q).textContent", selector)))
}

// wait waits until a JavaScript expression is true.
func (p *page) wait(js string) {
	p.t.Helper()
	eventually(p.t, js, func() bool { return p.eval("!!("+js+")") == true })
}

func (p *page) mouse(typ string, x, y float64) {
	p.t.Helper()
	buttons := 1
	if typ == "mouseReleased" {
		buttons = 0
	}
	p.call("Input.dispatchMouseEvent", map[string]any{"type": typ, "x": x, "y": y, "button": "left", "buttons": buttons, "clickCount": 1}, nil)
}

func (p *page) center(selector string) (float64, float64) {
	p.t.Helper()
	v := p.eval(fmt.Sprintf("(() => { const r = document.querySelector(%q).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()", selector)).([]any)
	return v[0].(float64), v[1].(float64)
}

func (p *page) click(selector string) {
	p.t.Helper()
	x, y := p.center(selector)
	p.mouse("mousePressed", x, y)
	p.mouse("mouseReleased", x, y)
}

func (p *page) key(typ, key, code string, vk int, repeat bool) {
	p.t.Helper()
	p.call("Input.dispatchKeyEvent", map[string]any{"type": typ, "key": key, "code": code, "windowsVirtualKeyCode": vk, "autoRepeat": repeat}, nil)
}

// clean fails the test when the page threw or logged an error (a breach of the policy is one).
func (p *page) clean(allowed ...string) {
	p.t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
next:
	for _, e := range p.errors {
		for _, a := range allowed {
			if strings.Contains(e, a) {
				continue next
			}
		}
		p.t.Errorf("error in the page: %s", e)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := clk.Now() + 12*time.Second; ; pause(30 * time.Millisecond) {
		if ok() {
			return
		}
		if clk.Now() > end {
			t.Fatalf("timeout: %s", what)
		}
	}
}
