// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/zeroflow/anduril-sil/internal/clock"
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
