// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/zeroflow/anduril-sil/internal/clock"
	"github.com/zeroflow/anduril-sil/internal/fwtest"
	"github.com/zeroflow/anduril-sil/internal/plant"
)

// pageMsg is a message of the page's stream, as far as the test reads it.
type pageMsg struct {
	K     string `json:"k"`
	ID    int    `json:"id"`
	State struct {
		T      int64 `json:"t"`
		Boots  int   `json:"boots"`
		Button struct {
			Down bool `json:"down"`
		} `json:"button"`
		Firmware struct {
			State string   `json:"state"`
			Level *float64 `json:"level"`
		} `json:"firmware"`
		Aux    map[string]any `json:"aux"`
		Aux1   string         `json:"aux1"`
		Clicks []struct {
			Seq  string `json:"seq"`
			Open bool   `json:"open"`
		} `json:"clicks"`
	} `json:"state"`
	Samples [][]any `json:"samples"`
}

// The page's whole path with the real D3AA firmware: a hold over the WebSocket ramps the
// light, a lost connection lets go, and a cell swap over HTTP boots the firmware with the
// aux setting it kept in its EEPROM.
func TestWebPage(t *testing.T) {
	isolateAsil(t)
	up := Up(t, "a", "--web", "--speed", "4")
	url := up["web"].(obj)["url"].(string)
	clk := clock.NewReal()
	ctx, cancel := clock.WithTimeout(context.Background(), clk, 60*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, strings.Replace(url, "http", "ws", 1)+"ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(1 << 20)
	defer conn.CloseNow()
	var lastT float64
	until := func(c *websocket.Conn, what string, ok func(m pageMsg) bool) pageMsg {
		t.Helper()
		for {
			_, raw, err := c.Read(ctx)
			if err != nil {
				t.Fatalf("waiting for %s: %v", what, err)
			}
			var m pageMsg
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatalf("%s: %v", raw, err)
			}
			for _, row := range m.Samples {
				if at := row[0].(float64); at <= lastT && lastT > 0 {
					t.Fatalf("sample at %g after %g", at, lastT)
				} else {
					lastT = at
				}
			}
			if ok(m) {
				return m
			}
		}
	}
	until(conn, "snapshot", func(m pageMsg) bool { return m.K == "snapshot" })
	off := until(conn, "the light to sleep", func(m pageMsg) bool { return m.State.T > 6_000_000 })
	if off.State.Firmware.State != "off_state" || off.State.Aux1 != "low" {
		t.Errorf("after boot: %+v", off.State)
	}
	fresh := off.State.Aux

	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"k":"button","down":true,"id":1}`)); err != nil {
		t.Fatal(err)
	}
	until(conn, "the acknowledgement", func(m pageMsg) bool { return m.K == "ack" && m.ID == 1 })
	m := until(conn, "a ramp", func(m pageMsg) bool { return m.State.Firmware.Level != nil && *m.State.Firmware.Level > 20 })
	if c := m.State.Clicks; len(c) != 1 || c[0].Seq != "1H" || !c[0].Open || !m.State.Button.Down {
		t.Errorf("while held: %+v", m.State)
	}
	_ = conn.CloseNow()
	for inputsOf(Asil(t, 0, "status"))["button"] != 0.0 {
		if clk.Sleep(ctx, 20*time.Millisecond) != nil {
			t.Fatal("the lost connection did not release the button")
		}
	}

	post := func(op, body string) {
		t.Helper()
		res, err := http.Post(url+"api/v1/"+op, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if raw, _ := io.ReadAll(res.Body); res.StatusCode != 200 {
			t.Fatalf("%s: %d %s", op, res.StatusCode, raw)
		}
	}
	Asil(t, 0, "press", "1C") // off
	for stateOf(t) != "off_state" {
		if clk.Sleep(ctx, 20*time.Millisecond) != nil {
			t.Fatal("the light did not turn off")
		}
	}
	_ = clk.Sleep(ctx, 500*time.Millisecond)
	post("press", `{"seq":"7C","press_ms":60,"gap_ms":120,"hold_ms":500}`)
	_ = clk.Sleep(ctx, time.Second)
	post("cell", `{"battery":"nimh-aa","soc":0.9}`)
	_ = clk.Sleep(ctx, 2*time.Second) // 8 s of sim time
	l := Asil(t, 0, "live")
	if l["boots"] != 2.0 || l["cell"].(obj)["id"] != "nimh-aa" || l["last_end"].(obj)["reason"] != "power_cut" {
		t.Errorf("after the swap: %v", l)
	}
	if l["aux1"] != "high" {
		t.Errorf("aux LEDs %v, button LED %v after 7C and a power cut (fresh: %v); want the brighter pattern kept", l["aux"], l["aux1"], fresh)
	}
}

func stateOf(t *testing.T) any {
	t.Helper()
	return Asil(t, 0, "live")["firmware"].(obj)["state"]
}

// Another light in the same instance, at the same address: a page that asks for it over the web
// port meets a new session with the other firmware, and the first light finds its EEPROM again.
func TestWebLightSwitch(t *testing.T) {
	isolateAsil(t)
	up := Up(t, "a", "--web", "--speed", "4")
	url := up["web"].(obj)["url"].(string)
	clk := clock.NewReal()
	ctx, cancel := clock.WithTimeout(context.Background(), clk, time.Minute)
	defer cancel()
	request := func(method, path, body string) (obj, error) {
		req, err := http.NewRequestWithContext(ctx, method, url+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		var v obj
		return v, json.NewDecoder(res.Body).Decode(&v)
	}
	press := func(seq string) {
		t.Helper()
		v, err := request("POST", "api/v1/press", `{"seq":"`+seq+`","press_ms":60,"gap_ms":120,"hold_ms":500}`)
		if err != nil || v["error"] != nil {
			t.Fatalf("press %s: %v, %v", seq, v, err)
		}
	}
	// ready waits for a run other than session
	ready := func(target, session string) obj {
		t.Helper()
		for {
			l, err := request("GET", "api/v1/live", "")
			if err == nil && l["session"] != session && l["phase"] == "ready" && l["switching"] == nil {
				if l["target"] != target || l["switch_error"] != nil {
					t.Fatalf("the light is %v, want %s (%v)", l["target"], target, l["switch_error"])
				}
				return l
			}
			if clk.Sleep(ctx, 20*time.Millisecond) != nil {
				t.Fatalf("no %s: %v, %v", target, l, err)
			}
		}
	}
	const d3aa, d4k = "hank/emisar-d3aa", "hank/emisar-d4k-3ch"
	l := ready(d3aa, "")
	// the aux LEDs go through the colours; the mode shows in how bright they are
	aux := func(l obj) bool {
		a := l["aux"].(obj)
		return a["r"] == "high" || a["g"] == "high" || a["b"] == "high"
	}
	// waitFor polls the state
	waitFor := func(what string, ok func(l obj) bool) {
		t.Helper()
		for {
			l, err := request("GET", "api/v1/live", "")
			if err == nil && ok(l) {
				return
			}
			if clk.Sleep(ctx, 20*time.Millisecond) != nil {
				t.Fatalf("%s: last %v, %v", what, l, err)
			}
		}
	}
	asleep := func(l obj) bool { return l["firmware"].(obj)["sleep"] != 0.0 }
	set := func(l obj) bool { return asleep(l) && aux(l) } // before it sleeps they show the voltage
	waitFor("the light goes to sleep", asleep)
	if l, _ := request("GET", "api/v1/live", ""); aux(l) {
		t.Fatal("the aux LEDs are bright before the change")
	}
	press("7C") // the next aux mode, saved
	waitFor("bright aux LEDs", set)
	session := l["session"].(string)
	for _, target := range []string{d4k, d3aa} {
		if v, err := request("POST", "api/v1/light", `{"target":"`+target+`"}`); err == nil && v["error"] != nil {
			t.Fatalf("light %s: %v", target, v)
		}
		l = ready(target, session)
		session = l["session"].(string)
		if target == d4k {
			press("1C") // it is a light one can use
			waitFor("the other light turns on", func(l obj) bool { return l["light"].(obj)["lumens"] != 0.0 })
		}
	}
	waitFor("the aux LEDs as they were set", set)
	if v, _ := request("POST", "api/v1/light", `{"target":"hank/none"}`); v["error"].(obj)["code"] != "no_light_model" {
		t.Errorf("an unknown light: %v", v)
	}
	if l, _ = request("GET", "api/v1/live", ""); l["session"] != session {
		t.Error("a refused switch started the instance anew")
	}
}

// Another LED in the same light: it starts anew and cold with its EEPROM, cell, charge, room and sensor error, the
// state says what is known of the LED, and the way back is the light's own LED, with its recordings.
func TestWebLEDSwitch(t *testing.T) {
	isolateAsil(t)
	const target, own, other = "hank/emisar-d1v2/nofet", "luminus-sft40-6500k", "nichia-519a-5000k-r9080"
	Up(t, "a", "--target", target, "--soc", "0.8", "--ambient", "20", "--sensor-offset=-3", "--web", "--speed", "10")
	clk := clock.NewReal()
	ctx, cancel := clock.WithTimeout(context.Background(), clk, time.Minute)
	defer cancel()
	ready := func(session string) obj {
		t.Helper()
		for {
			l := Asil(t, 0, "live")
			if l["session"] != session && l["phase"] == "ready" && l["switching"] == nil {
				return l
			}
			if clk.Sleep(ctx, 20*time.Millisecond) != nil {
				t.Fatalf("no new run: %v", l)
			}
		}
	}
	led := func(l obj) obj { return l["light"].(obj)["leds"].([]any)[0].(obj) }
	l := ready("")
	if led(l)["model"] != own || Asil(t, 0, "status")["plant"].(obj)["led"] != own {
		t.Errorf("the LED is %v", led(l))
	}
	if n := len(Asil(t, 0, "catalog")["recordings"].([]any)); n == 0 {
		t.Error("no recordings with the light's own LED")
	}
	until := func(what string, ok func(l obj) bool) obj {
		t.Helper()
		for {
			l := Asil(t, 0, "live")
			if ok(l) {
				return l
			}
			if clk.Sleep(ctx, 20*time.Millisecond) != nil {
				t.Fatalf("%s: %v", what, l)
			}
		}
	}
	ui := func(l obj) any { return l["firmware"].(obj)["ui"] }
	was := ui(l)
	Asil(t, 0, "press", "10H", "--hold", "1200ms") // the other UI, saved in the EEPROM
	until("the other UI", func(l obj) bool { return ui(l) != was && ui(l) != nil })
	Asil(t, 0, "press", "2C") // the ceiling heats the head
	until("a warm head", func(l obj) bool { return l["heat"].(obj)["head_c"].(float64) > 22 })

	if v := Asil(t, 1, "light", "--led", "luminus-sst20-70cri"); v["error"].(obj)["code"] != "led_incompatible" {
		t.Errorf("an LED model of another light: %v", v)
	}
	l = Asil(t, 0, "live")
	if l["switch_error"].(obj)["led"] != "luminus-sst20-70cri" {
		t.Errorf("switch_error: %v", l["switch_error"])
	}
	session, soc := l["session"].(string), l["cell"].(obj)["soc"].(float64)
	if v := Asil(t, 0, "light", "--led", other); v["light"] != "Emisar D1 (linear)" || v["led"] != other || v["led_name"] != "Nichia 519A 5000K R9080" || v["tier"] != "derived" {
		t.Errorf("asil light answers %v", v)
	}
	l = ready(session)
	heat, cell := l["heat"].(obj), l["cell"].(obj)
	if l["target"] != target || l["switch_error"] != nil || ui(l) == was || l["speed"] != 10.0 {
		t.Errorf("after the change: %v", l)
	}
	if heat["head_c"].(float64) > 21 || heat["ambient_c"] != 20.0 || heat["sensor_offset_c"] != -3.0 {
		t.Errorf("heat %v", heat)
	}
	if got := cell["soc"].(float64); got > soc || got < soc-0.01 {
		t.Errorf("charge %v, was %v", got, soc)
	}
	until("the firmware has booted", func(l obj) bool { return l["t"].(float64) > 2e6 })
	Asil(t, 0, "press", "2C")
	l = until("light", func(l obj) bool { return l["light"].(obj)["i_led_a"].(float64) > 3 })
	if m := led(l); m["model"] != other || m["count"] != 1.0 || m["range"] != "tested" || m["over_rated"] != true || m["rated_a"] != 2.2 {
		t.Errorf("one 519A with more than 3 A: %v", m)
	}
	cat := Asil(t, 0, "catalog")
	leds := cat["leds"].([]any)
	if leds[0].(obj)["id"] != own || leds[0].(obj)["default"] != true || len(cat["recordings"].([]any)) != 0 ||
		!strings.Contains(cat["light"].(obj)["lumens"].(obj)["basis"].(string), "not measured with this LED") {
		t.Errorf("catalog with another LED: %v", cat)
	}
	session = l["session"].(string)
	Asil(t, 0, "light", "--led", own)
	if l = ready(session); led(l)["model"] != own || len(Asil(t, 0, "catalog")["recordings"].([]any)) == 0 {
		t.Errorf("back to its own LED: %v", led(l))
	}
}

// Which UI is on, as the page shows it: read from the EEPROM, and confirmed by what the light does.
// Momentary turbo (2H from off) stops at the ceiling of the simple UI and goes above it in the other.
func TestWebWhichUI(t *testing.T) {
	isolateAsil(t)
	lights, err := plant.Library{Root: fwtest.RepoRoot(t)}.Lights()
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range lights {
		t.Run(l.ID, func(t *testing.T) {
			name := fmt.Sprintf("u%d", i)
			Up(t, name, "--target", l.Target, "--web", "--manual")
			Asil(t, 0, "step", "8s", "-i", name)
			look := func() (string, float64) {
				fw := Asil(t, 0, "live", "-i", name)["firmware"].(obj)
				ui, _ := fw["ui"].(string)
				return ui, fw["level"].(float64)
			}
			turbo := func(ui string) float64 {
				t.Helper()
				if got, _ := look(); got != ui {
					t.Errorf("the bench says %q, want %q", got, ui)
				}
				Asil(t, 0, "press", "1C", "-i", name)
				Asil(t, 0, "step", "120ms", "-i", name)
				Asil(t, 0, "set", "button=1", "-i", name)
				Asil(t, 0, "step", "600ms", "-i", name)
				_, level := look()
				Asil(t, 0, "set", "button=0", "-i", name)
				Asil(t, 0, "step", "3s", "-i", name)
				return level
			}
			simple := turbo("simple")
			Asil(t, 0, "press", "10H", "--hold", "1200ms", "-i", name)
			Asil(t, 0, "step", "3s", "-i", name)
			if advanced := turbo("advanced"); simple < 90 || advanced <= simple {
				t.Errorf("momentary turbo: level %g in the simple UI, %g in the other", simple, advanced)
			}
			Asil(t, 0, "press", "10C", "-i", name)
			Asil(t, 0, "step", "3s", "-i", name)
			if again := turbo("simple"); again != simple {
				t.Errorf("after 10C level %g, before %g", again, simple)
			}
		})
	}
}
