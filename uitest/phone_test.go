//go:build uitest

// SPDX-License-Identifier: GPL-3.0-or-later

package uitest

import (
	"fmt"
	"testing"
	"time"
)

// The phone tests run in the device emulation of Chrome, with touch events. No real phone is involved:
// Safari, its magnifier and its moving address bar are not covered.
var phones = [][2]int{{390, 844}, {360, 740}, {360, 640}, {430, 932}, {844, 390}, {667, 375}}

func (p *page) phone(w, h int) {
	p.t.Helper()
	p.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": w, "height": h, "deviceScaleFactor": 2, "mobile": true}, nil)
	p.call("Emulation.setTouchEmulationEnabled", map[string]any{"enabled": true, "maxTouchPoints": 5}, nil)
	p.wait(fmt.Sprintf("innerWidth === %d && innerHeight === %d", w, h))
	p.eval(`new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))`)
}

// touch sends the fingers that are down after the event: x, y pairs, with the index as identity.
func (p *page) touch(typ string, xy ...float64) {
	p.t.Helper()
	points := []any{}
	for i := 0; i+1 < len(xy); i += 2 {
		points = append(points, map[string]any{"x": xy[i], "y": xy[i+1], "id": i / 2})
	}
	p.call("Input.dispatchTouchEvent", map[string]any{"type": typ, "touchPoints": points}, nil)
}

func openPhone(t *testing.T, w, h int) (*bench, *page) {
	t.Helper()
	b, p := open(t)
	p.phone(w, h)
	return b, p
}

func TestPhoneHold(t *testing.T) {
	b, p := openPhone(t, 390, 844)
	p.eval(`window.menus = 0; addEventListener("contextmenu", (e) => e.defaultPrevented || window.menus++)`)
	x, y := p.center("#press")
	p.touch("touchStart", x, y)
	wantEdges(t, b, true)
	pause(1500 * time.Millisecond) // longer than any long press
	p.touch("touchMove", x+4, y-120)
	wantEdges(t, b, true)

	// A second finger, on the key or elsewhere, neither presses again nor lets go.
	p.touch("touchStart", x+4, y-120, x+30, y)
	p.touch("touchEnd", x+4, y-120)
	wantEdges(t, b, true)
	sx, sy := p.center("#simtime")
	p.touch("touchStart", x+4, y-120, sx, sy)
	p.touch("touchEnd", x+4, y-120)
	wantEdges(t, b, true)
	p.touch("touchEnd")
	wantEdges(t, b, true, false)

	if p.eval(`window.menus === 0 && getSelection().toString() === "" && scrollY === 0 && visualViewport.scale === 1`) != true {
		t.Error("the hold opened a menu, selected text, scrolled or zoomed")
	}
	for _, sel := range []string{"#press", "#boot-hit"} {
		if got := p.eval(fmt.Sprintf(`(() => { const s = getComputedStyle(document.querySelector(%q)); return s.touchAction + " " + s.userSelect; })()`, sel)); got != "none none" {
			t.Errorf("%s: touch-action, user-select = %v", sel, got)
		}
	}

	// The button in the drawing takes a finger as well.
	x, y = p.center("#boot-hit")
	p.touch("touchStart", x, y)
	wantEdges(t, b, true, false, true)
	p.touch("touchEnd")
	wantEdges(t, b, true, false, true, false)
	p.clean()
}

func TestPhoneHoldEnds(t *testing.T) {
	b, p := openPhone(t, 390, 844)
	x, y := p.center("#press")
	p.touch("touchStart", x, y)
	wantEdges(t, b, true)
	p.touch("touchCancel") // the system took the finger: a call, a gesture at the edge
	wantEdges(t, b, true, false)

	p.touch("touchStart", x, y)
	wantEdges(t, b, true, false, true)
	p.eval(`dispatchEvent(new PageTransitionEvent("pagehide"))`)
	wantEdges(t, b, true, false, true, false)
	p.touch("touchEnd")

	// Turning the phone builds the drawing anew, with the finger on it.
	x, y = p.center("#boot-hit")
	p.touch("touchStart", x, y)
	wantEdges(t, b, true, false, true, false, true)
	p.phone(844, 390)
	p.touch("touchEnd")
	wantEdges(t, b, true, false, true, false, true, false)

	// With the link gone the bench has let go; the finger that is still there starts nothing on the new link.
	x, y = p.center("#press")
	p.touch("touchStart", x, y)
	wantEdges(t, b, true, false, true, false, true, false, true)
	b.drop(true)
	p.wait(`document.querySelector("#press").disabled && document.querySelector("#press").getAttribute("aria-pressed") !== "true"`)
	b.drop(false)
	p.wait(live)
	p.touch("touchEnd")
	wantEdges(t, b, true, false, true, false, true, false, true)
	p.clean("WebSocket", "503")
}

func TestPhoneLayout(t *testing.T) {
	_, p := open(t)
	p.eval(`asil.scope.setCursors(true)`)
	p.layouts()
	p.clean()
}

// layouts checks the layout with the fonts of this machine and with one that is not narrow: most phones have none of
// the narrow ones that the page asks for.
func (p *page) layouts() {
	p.t.Helper()
	p.layout("")
	p.t.Log("this machine has no narrow font: ", p.eval(`asil.section.brief`))
	p.eval(`document.documentElement.style.setProperty("--narrow", "Roboto, 'Liberation Sans', Arial, sans-serif"); dispatchEvent(new Event("resize"))`)
	p.layout("wide font, ")
}

// layout goes through all sizes and softkeys: nothing is cut, covered or too small, and the page does not scroll.
func (p *page) layout(font string) {
	p.t.Helper()
	for _, size := range phones {
		p.phone(size[0], size[1])
		for _, view := range []string{"light", "scope", "keys", "cell", "sim"} {
			key := `#softkeys [data-view="` + view + `"]`
			if p.eval(fmt.Sprintf(`document.querySelector(%q).offsetWidth > 0`, key)) == true {
				x, y := p.center(key)
				p.touch("touchStart", x, y)
				p.touch("touchEnd")
			} else if view == "light" {
				p.eval(`document.body.dataset.view = "light"`)
			}
			p.wait(fmt.Sprintf(`document.body.dataset.view === %q`, view))
			p.eval(`new Promise((r) => setTimeout(r, 120))`)
			problems := p.eval(`(() => {
				// the longest words of the lamps and the longest mark at the LED, whatever they do just now; no frame comes between this and the checks
				asil.section.show({ state: { ...asil.state, aux: { r: "high", g: "off", b: "high", pwm: null }, aux1: asil.state.aux1 && "high",
					light: { ...asil.state.light, leds: [{ ...asil.state.light.leds[0], per_led_a: 16.87, rated_a: 2.2, over_rated: true }] } }, catalog: asil.catalog, stale: false });
				const out = [], W = innerWidth, H = innerHeight, name = (e) => e.id || e.className || e.textContent || e.tagName;
				if (document.documentElement.scrollWidth > W || scrollX || scrollY) out.push("the page scrolls");
				const seen = (e) => e.checkVisibility() && e.getBoundingClientRect().width > 0;
				const inside = (r) => r.left >= -0.5 && r.right <= W + 0.5 && r.top >= -0.5 && r.bottom <= H + 0.5;
				for (const e of document.querySelectorAll("body *:not(svg *)")) {
					const r = e.getBoundingClientRect();
					if (seen(e) && (r.right > W + 0.5 || r.left < -0.5)) out.push(name(e) + " reaches out of the screen");
				}
				for (const panel of document.querySelectorAll("#scope-panel, #strip > section, #header")) {
					const R = panel.getBoundingClientRect().right + 0.5;
					for (const e of panel.querySelectorAll("*")) if (seen(panel) && seen(e) && e.getBoundingClientRect().right > R) out.push(name(e) + " is cut by its panel");
				}
				const keys = [...document.querySelectorAll("button, select, input")].filter(seen);
				for (const a of keys) for (const b of keys) {
					if (a === b || a.closest("#scope-panel") || b.closest("#scope-panel")) continue; // that one scrolls under its screen
					const p = a.getBoundingClientRect(), q = b.getBoundingClientRect();
					if (Math.min(p.right, q.right) - Math.max(p.left, q.left) > 1.5 && Math.min(p.bottom, q.bottom) - Math.max(p.top, q.top) > 1.5) out.push(name(a) + " lies on " + name(b));
				}
				for (const e of document.querySelectorAll("button, select, input")) {
					const r = e.getBoundingClientRect();
					if (!seen(e) || e.id === "hundred") continue; // that one has a larger area around it
					if (r.height < 43.5 || r.width < 43.5) out.push(name(e) + " is " + r.width.toFixed() + "x" + r.height.toFixed());
					if (e.tagName !== "BUTTON" && parseFloat(getComputedStyle(e).fontSize) < 16) out.push(name(e) + " would zoom");
				}
				for (const e of document.querySelectorAll("#softkeys button, .group-cell button, #sequences button")) {
					if (seen(e) && (e.scrollWidth > e.clientWidth || e.scrollHeight > e.clientHeight + 1)) out.push(name(e) + " does not hold its text");
				}
				// Each name in the lists of lights and LEDs fits, and starts with the brand or the maker.
				for (const [s, all] of [[document.querySelector("#light"), asil.catalog.lights.map((l) => [l.target, l.brand, l.name, l.target === asil.state.target ? asil.catalog.leds.find((m) => m.id === asil.state.light.leds[0].model).tier : l.tier])], [document.querySelector("#led"), asil.catalog.leds.map((l) => [l.id, l.maker, l.maker + " " + l.type, l.tier])]]) {
					if (!seen(s)) continue;
					const face = s.nextElementSibling, c = s.cloneNode(false), texts = [...s.options].map((o) => o.textContent);
					c.style.cssText = "position: fixed; visibility: hidden; width: max-content; min-width: 0; flex: none";
					s.after(c);
					// A handheld has the name on the face, the tier below it, and the whole of both in the open list.
					const two = seen(face);
					for (const o of s.options) {
						const [, first, full, tier] = all.find((l) => l[0] === o.value), shown = two ? o.dataset.name : o.textContent;
						c.replaceChildren(new Option(shown));
						if (c.offsetWidth > s.offsetWidth) out.push(shown + " needs " + c.offsetWidth + " of " + s.offsetWidth);
						if (two ? o.textContent !== full + ", " + tier : !o.textContent.endsWith(", " + tier)) out.push(o.textContent + " is not " + full + ", " + tier);
						if (!shown.startsWith(first + " ") || !full.startsWith(first + " ")) out.push(shown + " does not start with " + first);
						if (two && o.selected && [...face.children].map((e) => e.textContent).join("|") !== shown + "|" + tier) out.push("the face says " + face.textContent);
					}
					if (two && (face.scrollWidth > face.clientWidth || face.scrollHeight > face.clientHeight)) out.push(face.textContent + " does not fit its list");
					c.remove();
					if (new Set(texts).size < texts.length) out.push("two names are the same: " + texts.join("|"));
				}
				const edge = document.querySelector("#section").getBoundingClientRect();
				for (const e of document.querySelectorAll("#section text")) {
					const r = e.getBoundingClientRect();
					if (seen(e) && e.textContent && (!inside(r) || r.left < edge.left || r.right > edge.right)) out.push("drawing: " + e.textContent + " is cut");
				}
				const rects = [...document.querySelectorAll("#section text")].filter((e) => seen(e) && e.textContent).map((e) => [e.textContent, e.getBoundingClientRect()]);
				for (let i = 0; i < rects.length; i++) for (let j = 0; j < i; j++) {
					const a = rects[i][1], b = rects[j][1];
					if (Math.min(a.right, b.right) - Math.max(a.left, b.left) > 2 && Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > 6) out.push("drawing: " + rects[i][0] + " on " + rects[j][0]);
				}
				const below = (e) => [...document.querySelectorAll("#section .cap")].map((c) => c.getBoundingClientRect()).filter((c) => c.top > e.top && Math.min(c.right, e.right) > Math.max(c.left, e.left));
				for (const e of document.querySelectorAll("#section .sub")) {
					const r = e.getBoundingClientRect(), gap = Math.min(...below(r).map((c) => c.top - r.bottom));
					if (seen(e) && e.textContent && gap < 4) out.push("drawing: " + e.textContent + " is only " + gap.toFixed(1) + " above the next heading");
					if (e.hasAttribute("textLength")) out.push("drawing: " + e.textContent + " is squeezed");
				}
				const press = document.querySelector("#press"), r = press.getBoundingClientRect();
				if (!inside(r) || r.height < 64) out.push("PRESS " + r.height + " high");
				if (!press.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2))) out.push("PRESS is covered");
				const d = document.querySelector("#light-panel").getBoundingClientRect();
				const scopeOnly = document.body.dataset.view === "scope" && H > W;
				if (!scopeOnly && (d.height < 150 || !inside(d))) out.push("the drawing is " + d.height + " high");
				// What the scope writes on its canvas: nothing is cut, and the texts above and below keep clear of each other.
				const cv = document.querySelector("#screen canvas");
				if (seen(cv)) {
					const proto = CanvasRenderingContext2D.prototype, fill = proto.fillText, texts = [];
					proto.fillText = function (txt, x, y) {
						const w = this.measureText(txt).width, l = x - (this.textAlign === "right" ? w : this.textAlign === "center" ? w / 2 : 0);
						texts.push({ txt, l, r: l + w, y });
						fill.call(this, txt, x, y);
					};
					try { asil.scope.draw(); } finally { proto.fillText = fill; }
					const box = cv.getBoundingClientRect(), g = asil.scope.g, b = document.querySelector("#hundred").getBoundingClientRect();
					const above = texts.filter((t) => t.y < g.y0).concat({ txt: "the 100 % key", l: b.left - box.left, r: b.right - box.left });
					for (const t of texts.concat(above)) if (t.l < 0 || t.r > box.width) out.push("scope: " + t.txt + " is cut");
					for (const row of [above, texts.filter((t) => t.y > g.y0 + g.h + 34)]) {
						row.sort((a, b) => a.l - b.l).forEach((t, i) => i && t.l < row[i - 1].r + 4 && out.push("scope: " + row[i - 1].txt + " runs into " + t.txt));
					}
					if (texts.length < 5) out.push("scope: only " + texts.length + " texts");
				}
				return out;
			})()`).([]any)
			for _, s := range problems {
				p.t.Errorf("%s%dx%d, %s: %v", font, size[0], size[1], view, s)
			}
		}
	}
}

func TestPhoneCursors(t *testing.T) {
	_, p := openPhone(t, 390, 844)
	p.eval(`document.querySelector("#softkeys [data-view=scope]").click(); document.querySelector("#disp-stop").click(); document.querySelector("#cursors").click()`)
	p.wait(`!document.querySelector("#cursor-table").hidden && asil.scope.drawnWidth === document.querySelector("#screen").clientWidth`)
	p.eval(`new Promise((r) => setTimeout(r, 200))`)
	at := `(() => { const g = asil.scope.g, r = document.querySelector("#plot").getBoundingClientRect(); return [r.x + g.x0 + asil.scope.cursors.x[1] * g.w, r.y + g.y0 + g.h / 2, g.w]; })()`
	v := p.eval(at).([]any)
	x, y, w := v[0].(float64), v[1].(float64), v[2].(float64)
	p.touch("touchStart", x+15, y) // a finger is not as exact as a mouse
	p.touch("touchMove", x-w*0.1, y+40)
	// A second finger does not take the cursor away.
	p.touch("touchStart", x-w*0.1, y+40, x-w*0.5, y)
	p.touch("touchMove", x-w*0.2, y+40, x-w*0.4, y)
	p.touch("touchEnd")
	got := p.eval(`asil.scope.cursors.x`).([]any)
	if a, b := got[0].(float64), got[1].(float64); a != 0.3 || b < 0.47 || b > 0.53 {
		t.Errorf("cursors at %v, want 0.3 and 0.5", got)
	}
	p.clean()
}

// The desk layout has no part of the handheld one.
func TestDeskLayoutFrom1280(t *testing.T) {
	_, p := open(t)
	p.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": 1280, "height": 800, "deviceScaleFactor": 1, "mobile": false}, nil)
	p.wait(`innerWidth === 1280`)
	if p.eval(`!document.querySelector("#softkeys").checkVisibility() && ["#light-panel", "#scope-panel", "#sequences", "#swap", "#ambient", "#speeds"].every((s) => document.querySelector(s).checkVisibility())`) != true {
		t.Error("the desk layout is not complete")
	}
	p.clean()
}
