//go:build uitest

// SPDX-License-Identifier: GPL-3.0-or-later

package uitest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// The tests of the page that runs the light itself (browser/page.sh). They take it from $ASIL_BROWSER_PAGE and skip
// themselves without it. The official firmware is the one that compare.mjs has built, in a catalogue of the same
// form as the web flasher's; the real one is out of reach, as Chrome gets no name but 127.0.0.1 resolved.
type browserPage struct {
	url    string
	images map[string]string // .hex by model number

	mu       sync.Mutex
	requests []string
}

type browserLight struct {
	Target string `json:"target"`
	Model  string `json:"model_number"`
	MCU    string `json:"mcu"`
}

func startBrowserPage(t *testing.T) *browserPage {
	t.Helper()
	dir := os.Getenv("ASIL_BROWSER_PAGE")
	if dir == "" {
		t.Skip("no ASIL_BROWSER_PAGE; make browser-check sets it")
	}
	root := filepath.Join(dir, "..", "..", "..")
	lock, err := os.ReadFile(filepath.Join(root, "anduril.lock"))
	if err != nil {
		t.Fatal(err)
	}
	commit := string(regexp.MustCompile(`(?m)^commit\s*=\s*(\S+)`).FindSubmatch(lock)[1])
	raw, err := os.ReadFile(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Lights []browserLight `json:"lights"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	b := &browserPage{images: map[string]string{}}
	entries := []map[string]string{}
	for _, l := range data.Lights {
		image, err := os.ReadFile(filepath.Join(root, "build", commit, l.Target, "avr.bin"))
		if err != nil {
			image, err = os.ReadFile(filepath.Join(root, "build", commit, l.Target+"@avr", "avr.bin"))
		}
		if err != nil {
			t.Fatal(err)
		}
		text := intelHex(image)
		sum := sha256.Sum256([]byte(text))
		b.images[l.Model] = text
		if l.Model == "0113" {
			for _, other := range []string{"0996", "0997", "0998"} {
				b.images[other] = intelHex(bytes.Replace(image, []byte(l.Model+"."), []byte(other+"."), 1))
			}
		}
		entries = append(entries, map[string]string{"file": l.Model + ".hex", "modelNumber": l.Model, "mcu": l.MCU, "sha256": hex.EncodeToString(sum[:])})
	}
	// models that are not among the lights here: one with a chip of theirs, one with another chip
	entries = append(entries, map[string]string{"modelNumber": "0996", "mcu": "attiny85"}, map[string]string{"modelNumber": "0997", "mcu": "attiny3216"})
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir(dir)))
	mux.HandleFunc("/catalogue/releases.json", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, 200, map[string]any{"releases": []any{map[string]any{"tag": "r-test", "manifest": "releases/r-test/manifest.json"}}})
	})
	mux.HandleFunc("/catalogue/releases/r-test/manifest.json", func(w http.ResponseWriter, _ *http.Request) { answer(w, 200, map[string]any{"entries": entries}) })
	mux.HandleFunc("/catalogue/releases/r-test/hex/{file}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(b.images[strings.TrimSuffix(r.PathValue("file"), ".hex")]))
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		b.requests = append(b.requests, r.Method+" "+r.URL.Path)
		b.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	b.url = srv.URL + "/?catalogue=catalogue/"
	return b
}

func intelHex(image []byte) string {
	var s bytes.Buffer
	for at := 0; at < len(image); at += 16 {
		part := image[at:min(at+16, len(image))]
		rec := append([]byte{byte(len(part)), byte(at >> 8), byte(at), 0}, part...)
		sum := byte(0)
		for _, c := range rec {
			sum += c
		}
		fmt.Fprintf(&s, ":%X%02X\r\n", rec, -sum)
	}
	return s.String() + ":00000001FF\r\n"
}

const browserLive = `window.asil && document.querySelector("#link").textContent === "LIVE" && asil.catalog && !document.querySelector("#press").disabled`

// give puts a file into the dialog, as the file chooser does.
func (p *page) give(name, text string) {
	p.t.Helper()
	p.eval(fmt.Sprintf(`(() => { const d = new DataTransfer(), i = document.querySelector("#fw-file"); d.items.add(new File([%q], %q)); i.files = d.files; i.dispatchEvent(new Event("change")); })()`, text, name))
}

func (p *page) sequence(seq string) {
	p.t.Helper()
	n := p.eval(`asil.state.clicks.at(-1)?.n ?? 0`).(float64)
	p.eval(fmt.Sprintf(`[...document.querySelectorAll("#sequences button")].find((b) => b.firstChild.data === %q).click()`, seq))
	p.wait(fmt.Sprintf(`asil.state.clicks.at(-1)?.n > %v && !asil.state.clicks.at(-1).open && !asil.state.button.down`, n))
	p.rest()
}

// rest lets time pass after a sequence, as a person does: what follows sooner belongs to the same sequence for the
// firmware. That is up to 10 ms after the page shows the sequence as over, and sim time counts: on a busy machine it
// lags behind the wall clock.
func (p *page) rest() {
	p.t.Helper()
	p.wait(`asil.state.t > asil.state.clicks.at(-1).end_t + 900e3`)
}

// Every light with its firmware from the catalogue, on a desk and on a phone, up to turbo. The lumens are those
// of the same sequence in asil; the levels of the D4K and the 0273 come from the PWM registers here.
func TestBrowserLights(t *testing.T) {
	b := startBrowserPage(t)
	for _, l := range []struct {
		model  string
		lumens float64
	}{{"0125", 1901}, {"0113", 3959}, {"0273", 2093}, {"0151", 2052}, {"0131", 3417}, {"0161", 1539}, {"0461", 2495}} {
		for _, form := range []string{"desk", "phone"} {
			t.Run(l.model+"-"+form, func(t *testing.T) {
				t.Parallel()
				p := openPage(t, b.url+"&light="+l.model)
				p.wait(browserLive)
				if form == "phone" {
					p.phone(390, 844)
				}
				x, y := p.center("#press")
				if form == "phone" {
					p.touch("touchStart", x, y)
					pause(80 * time.Millisecond)
					p.touch("touchEnd")
				} else {
					p.mouse("mousePressed", x, y)
					pause(80 * time.Millisecond)
					p.mouse("mouseReleased", x, y)
				}
				p.wait(`asil.state.clicks.length === 1 && !asil.state.clicks[0].open && asil.state.light.lumens > 1`) // the first press counts
				if got := p.eval(`asil.state.clicks[0].seq`); got != "1C" {
					t.Errorf("the first click is %v", got)
				}
				p.rest()
				p.sequence("1C")
				p.wait(`asil.state.light.lumens === 0`)
				p.sequence("10H") // advanced UI
				p.wait(`asil.state.light.lumens === 0`)
				p.sequence("2C")
				p.sequence("2C")
				p.wait(fmt.Sprintf(`asil.state.light.lumens_peak > %v`, l.lumens*0.98))
				if got := p.eval(`asil.state.light.lumens_peak`).(float64); got > l.lumens*1.02 {
					t.Errorf("turbo has %v lm, want about %v", got, l.lumens)
				}
				if got := p.text("#backend") + p.text("#firmware"); got != "r-testlevel, state unknown" {
					t.Errorf("image and firmware = %q", got)
				}
				if form == "phone" && p.eval(`(() => {
					const c = (s) => { const r = document.querySelector(s).getBoundingClientRect(); return (r.top + r.bottom) / 2; };
					return !document.querySelector("#firmware").checkVisibility() && Math.abs(c("#simtime") - c("#header")) < 3;
				})()`) != true {
					t.Error("the time is not in the middle of the header")
				}
				p.clean()
			})
		}
	}
}

func TestBrowserHoldRamps(t *testing.T) {
	b := startBrowserPage(t)
	p := openPage(t, b.url)
	p.wait(browserLive)
	p.phone(390, 844)
	x, y := p.center("#press")
	p.touch("touchStart", x, y)
	p.wait(`asil.state.button.down && asil.state.clicks.at(-1).seq === "1H"`)
	pause(1500 * time.Millisecond)
	p.touch("touchEnd")
	p.wait(`!asil.state.button.down && asil.state.light.lumens > 1`)
	if p.eval(`getSelection().toString() === "" && scrollY === 0 && visualViewport.scale === 1`) != true {
		t.Error("the hold selected text, scrolled or zoomed")
	}
	p.clean()
}

func TestBrowserChangeLight(t *testing.T) {
	b := startBrowserPage(t)
	p := openPage(t, b.url)
	p.wait(browserLive)
	p.click("#sim-stop")
	p.wait(`asil.state.paused`)
	p.eval(`(() => { const l = document.querySelector("#light"); l.value = "hank/emisar-d4s"; l.dispatchEvent(new Event("change")); })()`)
	p.click("#switch-yes")
	p.wait(`asil.state.target === "hank/emisar-d4s" && asil.catalog?.light.target === asil.state.target`)
	if p.eval(`asil.state.paused && location.search.includes("light=0131")`) != true {
		t.Error("the pause or the address did not follow")
	}
	at := p.eval(`asil.state.t`)
	pause(300 * time.Millisecond)
	if p.eval(`asil.state.t`) != at {
		t.Error("time goes on")
	}
	p.click("#sim-run")
	p.wait(fmt.Sprintf(`asil.state.t > %v`, at))
	p.clean()
}

// Another LED in the light of this page: the same light and settings, cold; it gives what asil gives for that LED.
func TestBrowserChangeLED(t *testing.T) {
	b := startBrowserPage(t)
	p := openPage(t, b.url+"&light=0113")
	p.wait(browserLive)
	p.phone(390, 844)
	if got := p.eval(`[...document.querySelectorAll("#light optgroup")].map((g) => g.label + ": " + [...g.children].map((o) => o.textContent).join("; ")).join(" | ")`); got != "Emisar: Emisar D1 (linear), measured; Emisar D3AA, estimated; Emisar D4K (3 channels), derived; Emisar D4S, derived; Emisar D4v2 (FET+1), measured; Emisar D4v2 (boost), measured | FireFlies: FireFlies X4 Stellar, measured" {
		t.Errorf("lights: %v", got)
	}
	if got := p.eval(`asil.catalog.leds.map((l) => l.maker + " " + l.type + " " + l.tier).join(", ")`); got != "Luminus SST-20 measured, FireFlies FFL351A derived, Luminus SFT-25R derived, Luminus SFT-40 derived, Nichia 519A derived, Osram W1 (CSLNM1.TG) derived" {
		t.Errorf("LEDs: %v", got)
	}
	p.sequence("10H") // advanced UI, kept in the EEPROM
	p.wait(`asil.state.light.lumens === 0`)
	p.eval(`asil.source.op("cell", { body: { soc: 0.9 } })`)
	p.eval(`(() => { const l = document.querySelector("#led"); l.value = "nichia-519a-5000k-r9080"; l.dispatchEvent(new Event("change")); })()`)
	p.click("#switch-yes")
	p.wait(`asil.state.light.leds[0].model === "nichia-519a-5000k-r9080" && asil.catalog?.light.led.model === "nichia-519a-5000k-r9080" && ` + browserLive)
	if p.eval(`asil.state.target === "hank/emisar-d4v2" && asil.state.cell.soc > 0.89 && asil.state.cell.soc < 0.91 && asil.catalog.recordings.length === 0 && asil.catalog.light.lumens.basis.includes("not measured with this LED") && location.search.includes("led=nichia-519a-5000k-r9080")`) != true {
		t.Error("light, charge, recordings, basis or address are wrong")
	}
	p.wait(`asil.state.t > 2e6`)
	p.sequence("2C")
	p.sequence("2C") // turbo, in the advanced UI only
	p.wait(`asil.state.light.i_led_a > 15 && asil.state.light.leds[0].over_rated && document.querySelector("#section .sub.over") !== null`)
	p.sequence("1C")

	// The address brings the LED back, another firmware keeps it, and its own LED goes back into the address as nothing.
	p.call("Page.reload", map[string]any{}, nil)
	p.wait(browserLive + ` && asil.state.light.leds[0].model === "nichia-519a-5000k-r9080"`)
	p.eval(`document.querySelector("#fw-key").click()`) // on a phone it is behind SIM
	p.give("mine.hex", b.images["0113"])
	p.wait(`document.querySelector("#fw-run").checkVisibility()`)
	p.click("#fw-run")
	p.wait(`asil.state.backend === "mine.hex" && asil.state.light.leds[0].model === "nichia-519a-5000k-r9080" && !document.querySelector("#fw").open && ` + browserLive)
	p.eval(`asil.source.op("light", { body: { led: asil.catalog.leds[0].id } })`)
	p.wait(`asil.catalog?.recordings.length > 0 && !location.search.includes("led=")`)
	p.clean()
}

func TestBrowserOwnFile(t *testing.T) {
	b := startBrowserPage(t)
	p := openPage(t, b.url)
	p.wait(browserLive)
	p.click("#fw-key")
	good := b.images["0113"]
	for _, f := range [][3]string{
		{"text.hex", "hello", "not an Intel HEX file"},
		{"cut.hex", good[:4000], "not an Intel HEX record"},
		{"noend.hex", strings.Replace(good, ":00000001FF\r\n", "", 1), "cut off"},
		{"bit.hex", good[:60] + string(good[60]^1) + good[61:], "checksum is wrong"},
	} {
		p.give(f[0], f[1])
		p.wait(fmt.Sprintf(`document.querySelector("#fw-error").textContent.includes(%q)`, f[2]))
		if p.eval(`document.querySelector("#fw-run").checkVisibility()`) != false {
			t.Errorf("%s can be run", f[0])
		}
	}
	// for a chip that is not emulated; for a chip that the chosen light does not have
	p.give("chip.hex", b.images["0997"])
	p.wait(`document.querySelector("#fw-error").textContent.includes("model 0997 with the chip attiny3216, which is not emulated")`)
	p.give("t85.hex", b.images["0996"])
	p.wait(`document.querySelector("#fw-about").textContent.includes("model 0996")`)
	p.click("#fw-run")
	p.wait(`document.querySelector("#fw-error").textContent.includes("for the chip attiny85. This light has the chip attiny1634")`)
	// too large for its light
	p.give("large.hex", intelHex(append([]byte("\x000131.2026-12-11\x00"), make([]byte, 9000)...)))
	p.wait(`document.querySelector("#fw-error").textContent.includes("8 KB of flash")`)
	if got := p.eval(`document.querySelector("#fw-light").value`); got != "hank/emisar-d1v2/nofet" {
		t.Errorf("after a refused file the dialog is on %v", got)
	}

	// A file without a model number that is no program: it ends on trial.
	p.give("noise.hex", intelHex(bytes.Repeat([]byte{0xff, 0xcf}, 4000)))
	p.wait(`document.querySelector("#fw-about").textContent.includes("no Anduril model number")`)
	t0 := p.eval(`asil.state.t`)
	p.click("#fw-run")
	p.wait(`document.querySelector("#fw-error").textContent.includes("does not run on the attiny1634")`)
	p.wait(fmt.Sprintf(`asil.state.target === "hank/emisar-d1v2/nofet" && asil.state.t > %v`, t0))

	// Another light of these: the page offers the change, and the file runs.
	p.give("mine.hex", good)
	p.wait(`document.querySelector("#fw-run").textContent === "RUN ON EMISAR D4V2 (FET+1)"`)
	p.click("#fw-run")
	p.wait(`asil.state.target === "hank/emisar-d4v2" && asil.state.backend === "mine.hex" && !document.querySelector("#fw").open && ` + browserLive)
	p.sequence("1C")
	p.wait(`asil.state.light.lumens > 1`)
	if p.eval(`asil.state.firmware.level === null && asil.state.firmware.state === null`) != true {
		t.Error("level or state is shown")
	}

	// An unknown model: somebody has to say which light it is for.
	p.click("#fw-key")
	p.give("unknown.hex", b.images["0998"])
	p.wait(`document.querySelector("#fw-about").textContent.includes("model 0998") && !document.querySelector("#fw-light").disabled`)
	p.click("#fw-run")
	p.wait(`asil.state.backend === "unknown.hex" && asil.state.target === "hank/emisar-d4v2" && !document.querySelector("#fw").open`)
	p.sequence("1C")
	p.wait(`asil.state.light.lumens > 1`)
	b.mu.Lock()
	for _, r := range b.requests {
		if !strings.HasPrefix(r, "GET ") || strings.Contains(r, "mine") {
			t.Errorf("request %s", r)
		}
	}
	b.mu.Unlock()
	p.clean()
}

func TestBrowserWithoutCatalogue(t *testing.T) {
	b := startBrowserPage(t)
	p := openPage(t, strings.Split(b.url, "?")[0])
	p.wait(`document.querySelector("#fw")?.open && document.querySelector("#fw-error").textContent.includes("zeroflow.github.io does not answer")`)
	p.click("#fw-official")
	p.wait(`document.querySelector("#fw-error").textContent.includes("does not answer") && !document.querySelector("#fw-official").disabled`)
	p.give("mine.hex", b.images["0151"])
	p.wait(`document.querySelector("#fw-run").checkVisibility()`)
	p.click("#fw-run")
	p.wait(`asil.state?.target === "hank/emisar-d4k-3ch" && ` + browserLive)

	// Another light cannot be loaded: the present one goes on.
	p.eval(`asil.source.op("light", { body: { target: "hank/emisar-d4s" } }).catch(() => {})`)
	p.wait(`document.querySelector("#notice-text").textContent.includes("Changing to Emisar D4S failed: The official firmware cannot be loaded")`)
	p.sequence("1C")
	p.wait(`asil.state.target === "hank/emisar-d4k-3ch" && asil.state.light.lumens > 1`)
	p.clean("ERR_NAME_NOT_RESOLVED")
}

func TestBrowserPhoneLayout(t *testing.T) {
	b := startBrowserPage(t)
	p := openPage(t, b.url) // the D1 has two lamps at its button
	p.wait(browserLive)
	p.layouts()
	p.clean()
}

// The names of all lights and LEDs fit on a desk screen and in the dialog for the firmware, with both fonts.
func TestBrowserNames(t *testing.T) {
	b := startBrowserPage(t)
	p := openPage(t, b.url+"&light=0113")
	p.wait(browserLive)
	p.eval(`document.querySelector("#fw-key").click()`)
	p.give("mine.hex", b.images["0113"])
	p.wait(`document.querySelector("#fw-run").checkVisibility() && document.querySelector("#fw-run").textContent === "RUN ON EMISAR D4V2 (FET+1)"`)
	for _, font := range []string{"", "Roboto, 'Liberation Sans', Arial, sans-serif"} {
		for _, size := range [][2]int{{1240, 720}, {1280, 760}, {1920, 1080}, {360, 640}, {667, 375}} {
			p.phone(size[0], size[1])
			if font != "" {
				p.eval(fmt.Sprintf(`document.documentElement.style.setProperty("--narrow", %q)`, font))
			}
			p.eval(`new Promise((r) => { dispatchEvent(new Event("resize")); setTimeout(r, 200); })`)
			for _, s := range p.eval(`(() => {
				const out = [];
				for (const s of [document.querySelector("#light"), document.querySelector("#led"), document.querySelector("#fw-light")]) {
					if (!s.checkVisibility() || s.nextElementSibling?.matches(".face") && s.nextElementSibling.checkVisibility()) continue; // the face: TestBrowserPhoneLayout
					const c = s.cloneNode(false);
					c.style.cssText = "position: fixed; visibility: hidden; width: max-content; min-width: 0; flex: none";
					s.after(c);
					for (const o of s.options) {
						c.replaceChildren(new Option(o.textContent));
						if (c.offsetWidth > s.offsetWidth) out.push(o.textContent + " needs " + c.offsetWidth + " of " + s.offsetWidth);
					}
					c.remove();
				}
				for (const e of document.querySelectorAll("#header > *, #strip > section *")) {
					const r = e.getBoundingClientRect(), box = e.closest("#header, #strip > section").getBoundingClientRect();
					if (e.checkVisibility() && r.width > 0 && r.right > box.right + 0.5) out.push((e.id || e.className || e.textContent) + " sticks out by " + (r.right - box.right).toFixed(1));
				}
				const run = document.querySelector("#fw-run"), r = run.getBoundingClientRect(), box = document.querySelector("#fw").getBoundingClientRect();
				for (const l of asil.catalog.lights) {
					run.textContent = "RUN ON " + l.name.toUpperCase();
					if (run.scrollWidth > run.clientWidth || run.getBoundingClientRect().right > box.right) out.push(run.textContent + " does not fit");
				}
				if (innerWidth >= 1240) for (const l of asil.catalog.leds) for (const count of [1, 4]) {
					const light = { ...asil.catalog.light, led: { model: l.id, count } };
					asil.section.show({ state: asil.state, catalog: { ...asil.catalog, light }, stale: false });
					const edge = document.querySelector("#section").getBoundingClientRect();
					const texts = [...document.querySelectorAll("#section text")].filter((e) => e.textContent).map((e) => [e.textContent, e.getBoundingClientRect()]);
					const at = texts.find(([t]) => t.includes(l.maker));
					if (!at) { out.push("no caption with " + l.maker); continue; }
					if (at[1].right > edge.right || at[1].left < edge.left) out.push(at[0] + " is cut");
					for (const [t, q] of texts) if (t !== at[0] && Math.min(at[1].right, q.right) - Math.max(at[1].left, q.left) > 1 && Math.min(at[1].bottom, q.bottom) - Math.max(at[1].top, q.top) > 5) out.push(at[0] + " on " + t);
				}
				return out;
			})()`).([]any) {
				t.Errorf("%dx%d %s: %v", size[0], size[1], font, s)
			}
		}
	}
	p.clean()
}
