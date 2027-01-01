//go:build uitest

// SPDX-License-Identifier: GPL-3.0-or-later

package uitest

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

const live = `document.readyState === "complete" && document.querySelector("#link").textContent === "LIVE" && asil.catalog && asil.scope.ring.length > 50 && !document.querySelector("#light").disabled`

func open(t *testing.T) (*bench, *page) {
	t.Helper()
	b := startBench(t)
	p := openPage(t, b.url())
	p.wait(live)
	return b, p
}

func wantEdges(t *testing.T, b *bench, want ...bool) {
	t.Helper()
	eventually(t, "the edges at the bench", func() bool { return len(b.sent()) >= len(want) })
	pause(100 * time.Millisecond) // nothing more may come
	if got := b.sent(); !reflect.DeepEqual(got, want) {
		t.Fatalf("edges = %v, want %v", got, want)
	}
}

func TestHoldWithMouse(t *testing.T) {
	b, p := open(t)
	x, y := p.center("#press")
	p.mouse("mousePressed", x, y)
	wantEdges(t, b, true)
	p.wait(`document.querySelector("#press").getAttribute("aria-pressed") === "true"`)
	p.mouse("mouseMoved", x+400, y-300) // the pointer may slide off: a hold lasts as long as it is down
	wantEdges(t, b, true)
	p.mouse("mouseReleased", x+400, y-300)
	wantEdges(t, b, true, false)
	p.wait(`document.querySelector("#press").getAttribute("aria-pressed") === "false"`)

	// The button in the drawing is the same button.
	x, y = p.center("#boot-hit")
	p.mouse("mousePressed", x, y)
	p.mouse("mouseReleased", x, y)
	wantEdges(t, b, true, false, true, false)
	p.clean()
}

func TestHoldWithSpace(t *testing.T) {
	b, p := open(t)
	p.eval(`document.querySelector("#swap").focus()`) // space must not click the key that has the focus
	p.key("keyDown", " ", "Space", 32, false)
	p.key("keyDown", " ", "Space", 32, true)
	p.key("keyDown", " ", "Space", 32, true)
	wantEdges(t, b, true)
	p.key("keyUp", " ", "Space", 32, false)
	wantEdges(t, b, true, false)
	if got := b.posted(); len(got) != 0 {
		t.Fatalf("the space bar sent %v", got)
	}
	// In a text field it is a character.
	p.eval(`document.querySelector("#ambient").focus()`)
	p.key("keyDown", " ", "Space", 32, false)
	p.key("keyUp", " ", "Space", 32, false)
	wantEdges(t, b, true, false)
	p.clean()
}

func TestLostFocusReleases(t *testing.T) {
	b, p := open(t)
	x, y := p.center("#press")
	p.mouse("mousePressed", x, y)
	wantEdges(t, b, true)
	p.eval(`window.dispatchEvent(new Event("blur"))`)
	wantEdges(t, b, true, false)
	p.mouse("mouseReleased", x, y)
	wantEdges(t, b, true, false)
	p.clean()
}

func TestRefusedPress(t *testing.T) {
	b, p := open(t)
	b.set(func() { b.busy = true })
	x, y := p.center("#press")
	p.mouse("mousePressed", x, y)
	p.wait(`document.querySelector("#message").textContent === "the button is down already"`)
	p.mouse("mouseReleased", x, y)
	b.set(func() { b.busy = false })
	wantEdges(t, b)
	p.mouse("mousePressed", x, y)
	p.mouse("mouseReleased", x, y)
	wantEdges(t, b, true, false)
	p.clean()
}

func TestLostLinkWhileHolding(t *testing.T) {
	b, p := open(t)
	x, y := p.center("#press")
	p.mouse("mousePressed", x, y)
	wantEdges(t, b, true)
	b.drop(true)
	p.wait(`document.querySelector("#link").textContent !== "LIVE"`)

	// Nothing may look live now.
	p.wait(`document.body.classList.contains("stale") && !document.querySelector("#nolink").hidden`)
	p.wait(`[...document.querySelectorAll(".ch-top output")].every((e) => e.textContent.startsWith("\u2013"))`)
	p.wait(`document.querySelector("#press").disabled && document.querySelector("#swap").disabled && document.querySelector("#sequences button").disabled`)
	p.wait(`document.querySelector("#press").getAttribute("aria-pressed") !== "true"`)

	at := p.eval(`asil.scope.ring.last`).(float64)
	b.set(func() { b.now += 2_000_000 }) // time went on meanwhile
	b.drop(false)
	p.wait(live + ` && asil.scope.ring.last > ` + jsNumber(at+2))
	p.mouse("mouseReleased", x, y)
	wantEdges(t, b, true) // the hold ended with the link; no stray edge on the new one
	// The history filled the gap: no step above the sample time, and time only grows.
	if got := p.eval(`(() => { const t = asil.scope.ring.t; let m = 0; for (let i = 1; i < t.length; i++) { m = Math.max(m, t[i] - t[i - 1]); if (t[i] <= t[i - 1]) return -1; } return m; })()`).(float64); got <= 0 || got > 0.021 {
		t.Errorf("largest step between samples = %v s", got)
	}
	p.clean("WebSocket", "503")
}

func TestSilentLinkIsDead(t *testing.T) {
	b, p := open(t)
	b.set(func() { b.mute = true })
	p.wait(`document.querySelector("#link").textContent === "NO LINK" || document.querySelector("#link").textContent === "CONNECTING"`)
	b.set(func() { b.mute = false })
	p.wait(live)
	p.clean("WebSocket")
}

func TestNewSessionClearsTheScope(t *testing.T) {
	b, p := open(t)
	p.eval(`asil.scope.ring.head[0] = 999`)
	b.drop(true)
	b.set(func() { b.session, b.now = "s2", 2_500_000 })
	b.drop(false)
	p.wait(live + ` && asil.state.session === "s2"`)
	if p.eval(`asil.scope.ring.head.includes(999)`) == true {
		t.Error("samples of the old session are still there")
	}
	p.clean("WebSocket", "503")
}

func TestSwapCell(t *testing.T) {
	b, p := open(t)
	p.eval(`(() => { document.querySelector("#cell-type").value = "other-18650"; document.querySelector("#cell-soc").value = "40"; })()`)
	p.click("#swap")
	p.wait(`document.querySelector("#section").textContent.includes("other-18650") && document.querySelector("#section").textContent.includes("40.0 %")`)
	if got, want := b.posted(), []string{`cell {"battery":"other-18650","soc":0.4}`}; !reflect.DeepEqual(got, want) {
		t.Errorf("posts = %v, want %v", got, want)
	}
	// A charge that is none is not sent.
	p.eval(`document.querySelector("#cell-soc").value = "140"`)
	p.click("#swap")
	p.wait(`document.querySelector("#message").classList.contains("error")`)
	if n := len(b.posted()); n != 1 {
		t.Errorf("%d posts, want 1", n)
	}
	p.click("#tail-open")
	p.wait(`document.querySelector("#firmware").textContent === "NO POWER" && document.querySelector("#tail-open").getAttribute("aria-pressed") === "true"`)
	p.clean()
}

func TestKeysAndErrors(t *testing.T) {
	b, p := open(t)
	p.click("#sequences button:nth-child(3)")
	p.click("#sim-stop")
	p.click("#speeds button:nth-child(2)")
	p.click("#ambient-set")
	p.wait(`document.querySelector("#message").textContent === "ambient is out of range"`)
	want := []string{`press {"seq":"3C","press_ms":60,"gap_ms":120,"hold_ms":800}`, `pause {}`, `speed {"speed":5}`, `set {"values":[["ambient",23]]}`}
	if got := b.posted(); !reflect.DeepEqual(got, want) {
		t.Errorf("posts = %v, want %v", got, want)
	}
	p.wait(`document.querySelector("#clicks li").textContent.startsWith("3C")`)
	p.clean("400")
}

const pickD4 = `(() => { const s = document.querySelector("#light"); s.value = "hank/emisar-d4v2"; s.dispatchEvent(new Event("change")); })()`

func TestChangeLight(t *testing.T) {
	b, p := open(t)
	other := openPage(t, b.url()) // a second page follows without having asked
	other.wait(live)
	p.eval(`document.querySelector("#ref-pick").value = "r1"; document.querySelector("#ref-pick").dispatchEvent(new Event("change"))`)
	p.wait(`asil.scope.refOn`)

	// It is asked first, and CANCEL changes nothing. The space bar answers and does not press the light.
	p.eval(pickD4)
	p.wait(`document.querySelector("#switch").open && document.querySelector("#switch").textContent.includes("Emisar D4v2 (FET+1)")`)
	p.key("keyDown", " ", "Space", 32, false)
	p.key("keyUp", " ", "Space", 32, false)
	p.wait(`!document.querySelector("#switch").open && document.querySelector("#light").value === "hank/emisar-d1v2/nofet"`)
	if got := b.posted(); len(got) != 0 {
		t.Fatalf("CANCEL sent %v", got)
	}
	wantEdges(t, b)

	p.eval(pickD4)
	p.click("#switch-yes")
	for _, q := range []*page{p, other} {
		q.wait(`document.querySelector("#notice").textContent.includes("Building firmware for Emisar D4v2 (FET+1)") && document.querySelector("#light").disabled && document.querySelector("#light").value === "hank/emisar-d4v2"`)
	}
	if got, want := b.posted(), []string{`light {"target":"hank/emisar-d4v2"}`}; !reflect.DeepEqual(got, want) {
		t.Errorf("posts = %v, want %v", got, want)
	}
	// The light goes on and can be used while the firmware is built.
	x, y := p.center("#press")
	p.mouse("mousePressed", x, y)
	p.mouse("mouseReleased", x, y)
	wantEdges(t, b, true, false)

	p.eval(`asil.scope.ring.head[0] = 999`)
	b.goOn("hank/emisar-d4v2")
	for _, q := range []*page{p, other} {
		q.wait(`document.querySelector("#link").textContent === "STARTING" && document.querySelector("#nolink").textContent === "Starting Emisar D4v2 (FET+1)."`)
		if s := q.text("#message"); s != "" {
			t.Errorf("an announced restart is called an error: %q", s)
		}
	}
	pause(3 * time.Second) // longer than the growing pauses take to grow
	b.set(func() {
		b.session, b.now, b.target, b.switchTo = "s2", 2_500_000, "hank/emisar-d4v2", nil
	})
	b.drop(false)
	back := clk.Now()
	for _, q := range []*page{p, other} {
		q.wait(live + ` && asil.state.session === "s2" && asil.catalog.light.id === "emisar-d4v2" && document.querySelector("#light").value === "hank/emisar-d4v2" && document.querySelector("#notice").hidden`)
	}
	if d := clk.Now() - back; d > 1500*time.Millisecond {
		t.Errorf("found again after %v", d)
	}
	if p.eval(`asil.scope.ring.head.includes(999) || asil.scope.ref !== null || document.querySelector("#ref-pick").value !== ""`) == true {
		t.Error("something of the old light is still on the scope")
	}
	p.clean("WebSocket", "503")
	other.clean("WebSocket", "503")
}

func TestChangeLightFails(t *testing.T) {
	b, p := open(t)
	p.eval(pickD4)
	p.click("#switch-yes")
	p.wait(`document.querySelector("#light").disabled`)
	b.set(func() {
		b.switchTo = nil
		b.switchEr = map[string]any{"target": "hank/emisar-d4v2", "code": "build_failed", "message": "make ended with status 2"}
	})
	p.wait(`document.querySelector("#notice").textContent.includes("Changing to Emisar D4v2 (FET+1) failed: make ended with status 2") && document.querySelector("#light").value === "hank/emisar-d1v2/nofet" && !document.querySelector("#light").disabled`)
	p.click("#notice-ok")
	p.wait(`document.querySelector("#notice").hidden`)
	p.clean()
}

func TestSimpleUIAndPace(t *testing.T) {
	b, p := open(t)
	p.wait(`document.querySelector("#ui").textContent === "advanced UI" && document.querySelector("#sequences button:nth-child(8)").textContent === "2Hturbo, held"`)
	b.set(func() { b.ui, b.speed, b.rate = "simple", 20, 14.2 })
	p.wait(`document.querySelector("#ui").textContent === "simple UI" && document.querySelector("#seq-note").textContent.includes("no turbo") && !document.querySelector("#sequences").textContent.includes("turbo")`)
	p.wait(`document.querySelector("#actual").textContent === "x14.2 of x20"`)
	b.set(func() { b.ui = nil })
	p.wait(`document.querySelector("#ui").textContent === ""`)
	p.clean()
}

func TestLumensAreAnEstimate(t *testing.T) {
	b, p := open(t)
	p.wait(`document.querySelector("#section .est").textContent === "EST" && document.querySelector("#hundred").textContent.includes("lm EST")`)
	said := `document.querySelector("#estimate").open && document.querySelector("#estimate-text").textContent.includes("a bench test of the LED, less 15 % for the optic")`
	p.eval(`document.querySelector("#section .est").focus()`)
	p.key("keyDown", "Enter", "Enter", 13, false)
	p.key("keyUp", "Enter", "Enter", 13, false)
	p.wait(said)
	p.click("#estimate-ok")
	p.wait(`!document.querySelector("#estimate").open`)
	p.phone(390, 844)
	x, y := p.center("#section .est .hit")
	p.touch("touchStart", x, y)
	p.touch("touchEnd")
	p.wait(said)
	wantEdges(t, b) // none of it pressed the light
	p.clean()
}

func TestSensorError(t *testing.T) {
	b, p := open(t)
	p.wait(`document.querySelector("#sensor-ideal").getAttribute("aria-pressed") === "true" && document.querySelector("#sensor-now").textContent === "0.0 \u00b0C"`)
	p.click("#sensor-real")
	p.wait(`document.querySelector("#sensor-real").getAttribute("aria-pressed") === "true" && document.querySelector("#sensor-now").textContent === "\u22128.1 \u00b0C"`)
	if got, want := b.posted(), []string{`set {"values":[["sensor_offset",-8.1]]}`}; !reflect.DeepEqual(got, want) {
		t.Errorf("posts = %v, want %v", got, want)
	}
	p.clean()
}

func TestUnknownValuesAreDashes(t *testing.T) {
	b := startBench(t)
	b.nulls = true
	p := openPage(t, b.url())
	p.wait(live)
	p.wait(`[...document.querySelectorAll(".ch-top output")].every((e) => e.textContent.startsWith("\u2013"))`)
	for _, want := range []string{"\u2013 lm", "\u2013 \u00b0C", "\u2013 V", "\u2013 A", "\u2013 %"} {
		if s := p.text("#section"); !strings.Contains(s, want) {
			t.Errorf("the drawing does not show %q: %s", want, s)
		}
	}
	p.clean()
}

func TestCursors(t *testing.T) {
	_, p := open(t)
	p.click("#disp-stop")
	p.click("#time-down") // 2 s/div
	p.click("#time-down") // 1 s/div
	p.click("#cursors")
	p.wait(`!document.querySelector("#cursor-table").hidden`)
	p.wait(`asil.scope.g.x0 + asil.scope.g.w + 12 === document.querySelector("#screen").clientWidth`) // redrawn beside the table
	p.eval(`asil.scope.cursors.x = [0.1, 0.95]`)                                                      // apart from both targets: the mouse takes the nearer one
	// Put both cursors where they belong with the mouse: a at 1 s (off), b at 3 s (800 of 1600 lm).
	for i, at := range []string{"1", "3"} {
		pt := p.eval(`(() => { const s = asil.scope, r = document.querySelector("#plot").getBoundingClientRect(); return [r.x + s.toX(` + at + `), r.y + 100, r.x + s.g.x0 + s.cursors.x[` + []string{"0", "1"}[i] + `] * s.g.w]; })()`).([]any)
		p.mouse("mousePressed", pt[2].(float64), pt[1].(float64))
		p.mouse("mouseMoved", pt[0].(float64), pt[1].(float64))
		p.mouse("mouseReleased", pt[0].(float64), pt[1].(float64))
	}
	p.wait(`document.querySelector("#cursor-table tbody tr:nth-child(2)").textContent === "10 %50.0 %+50.0 %"`)
	got := p.eval(`asil.scope.cursorTime(1) - asil.scope.cursorTime(0)`).(float64)
	if got < 1.97 || got > 2.03 {
		t.Errorf("distance of the cursors = %v s, want 2", got)
	}
	before := p.eval(`asil.scope.cursors.x[1]`).(float64)
	p.eval(`document.querySelector("#plot").focus()`)
	p.key("keyDown", "ArrowRight", "ArrowRight", 39, false)
	p.wait(`asil.scope.cursors.x[1] > ` + jsNumber(before))
	p.clean()
}

func TestSetHundredPercent(t *testing.T) {
	_, p := open(t)
	p.wait(`document.querySelector(".ch1 .ch-top output").textContent === "50.0 %"`)
	p.click("#hundred")
	p.wait(`document.querySelector(".ch1 .ch-top output").textContent === "100 %" && document.querySelector("#hundred").textContent === "100 % = 800 lm EST, set"`)
	p.click("#hundred")
	p.wait(`document.querySelector(".ch1 .ch-top output").textContent === "50.0 %"`)
	p.clean()
}

func TestLowLightOnAFreshInstance(t *testing.T) {
	b := startBench(t)
	b.peak = nil
	p := openPage(t, b.url())
	p.wait(live)
	p.wait(`document.querySelector(".ch1 .ch-top output").textContent === "80.0 %" && document.querySelector("#hundred").textContent === "100 % = 1000 lm EST until it is brighter"`)
	p.clean()
}

func TestDisplayStop(t *testing.T) {
	_, p := open(t)
	p.click("#disp-stop")
	right := p.eval(`asil.scope.right`).(float64)
	p.wait(`asil.scope.ring.last > ` + jsNumber(right+0.3)) // sim time and recording go on
	if got := p.eval(`asil.scope.right`).(float64); got != right {
		t.Errorf("the stopped screen moved from %v to %v", right, got)
	}
	p.click("#disp-run")
	p.wait(`asil.scope.right > ` + jsNumber(right+0.3))
	p.clean()
}

func TestRefTrace(t *testing.T) {
	_, p := open(t)
	p.eval(`(() => { const s = document.querySelector("#ref-pick"); s.value = "r1"; s.dispatchEvent(new Event("change")); })()`)
	p.wait(`asil.scope.refOn`)
	// Its start lies where the light reached level 130, and 100 % is the light 1 s later.
	if got := p.eval(`asil.scope.ref.shift`).(float64); got != 2 {
		t.Errorf("start of the recording at %v s, want 2", got)
	}
	if got := p.eval(`asil.scope.hundred`).(float64); got != 800 {
		t.Errorf("100 %% = %v lm, want 800", got)
	}
	// The trace is on the screen: switching it off changes the picture.
	p.click("#disp-stop")
	p.eval(`new Promise((r) => setTimeout(r, 200))`)
	with := p.eval(`document.querySelector("#plot").toDataURL()`)
	p.click("#ref-on")
	p.eval(`new Promise((r) => setTimeout(r, 200))`)
	if p.eval(`document.querySelector("#plot").toDataURL()`) == with {
		t.Error("the REF trace is not drawn")
	}
	p.clean()
}

func TestRefFile(t *testing.T) {
	_, p := open(t)
	csv := "t_s,lux,head_c,ambient_c,marker\n0.1,0.5,,,\n10,0.5,23.5,23,\n10.5,200,23.6,23,on\n11,,23.7,23,\n12,190,24,23,\n"
	file := filepath.Join(t.TempDir(), "run.csv")
	if err := os.WriteFile(file, []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Root struct {
			NodeID int `json:"nodeId"`
		} `json:"root"`
	}
	p.call("DOM.getDocument", nil, &doc)
	var node struct {
		NodeID int `json:"nodeId"`
	}
	p.call("DOM.querySelector", map[string]any{"nodeId": doc.Root.NodeID, "selector": "#ref-file"}, &node)
	p.call("DOM.setFileInputFiles", map[string]any{"files": []string{file}, "nodeId": node.NodeID}, nil)
	p.wait(`asil.scope.ref && asil.scope.ref.name === "run.csv"`)
	got := p.eval(`[asil.scope.ref.start, asil.scope.ref.light[2], asil.scope.ref.light[3], asil.scope.ref.head[0]]`)
	if want := []any{10.5, 100.0, nil, nil}; !reflect.DeepEqual(got, want) {
		t.Errorf("start, light, gaps = %v, want %v", got, want)
	}
	p.clean()
}

func TestDemoNeedsNoBench(t *testing.T) {
	b := startBench(t)
	b.drop(true)
	p := openPage(t, b.url()+"?demo")
	p.wait(`document.querySelector("#link").textContent === "DEMO DATA" && asil.scope.ring.length > 1000`)
	p.clean()
}

func jsNumber(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
