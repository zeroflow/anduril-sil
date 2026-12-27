// SPDX-License-Identifier: GPL-3.0-or-later

package bus

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zeroflow/anduril-sil/internal/fwtest"
)

// The fake firmware's script is documented in the fork's arch/host/test/fake_fw.c:
// PORTA strobes at 100 ms, a 10 ms busy-wait, strobes at 110 ms, then
// power-down sleep woken by the switch.

func startFake(t *testing.T, opt Options) *Session {
	t.Helper()
	fw := fwtest.FakeFW(t) // may build, or wait for another package's build: not on the clock
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	s := NewSession(opt)
	if err := s.Start(ctx, exec.Command(fw, "--wall-limit", "10")); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return s
}

func stopBye(t *testing.T, s *Session) {
	t.Helper()
	end, err := s.Stop()
	if err != nil {
		t.Fatalf("Stop: %v (stderr %q)", err, end.Stderr)
	}
	if end.Reason != "bye" || end.Status != 0 || end.T != s.Now() {
		t.Fatalf("end = %+v, want reason bye, status 0, t %d", end, s.Now())
	}
}

func TestHandshake(t *testing.T) {
	s := startFake(t, Options{})
	h := s.Hello()
	if h.Proto != Proto || h.Name != "fake" || h.Commit == "" {
		t.Fatalf("hello = %+v", h)
	}
	if len(h.Chans) == 0 {
		t.Fatal("empty channel manifest")
	}
	idx := map[string]int{}
	for i, c := range h.Chans {
		if c.Type != "f32" {
			t.Errorf("chan %s type %q", c.Name, c.Type)
		}
		idx[c.Name+"/"+c.Dir] = i
	}
	for _, want := range []string{"reg.porta_out/out", "reg.porta_dir/out", "reg.dac0_data/out", "sleep/out",
		"button/in", "vbat/in", "temp/in"} {
		if _, ok := idx[want]; !ok {
			t.Errorf("manifest has no %s", want)
		}
	}
	if idx["sleep/out"] > idx["button/in"] {
		t.Error("outputs must come before inputs in the manifest")
	}
	// a zero-length grant answers done at once, with the boot writes at t 0
	outs, err := s.RunUntil(0)
	if err != nil || s.Now() != 0 {
		t.Fatalf("RunUntil(0) = %v, now %d", err, s.Now())
	}
	for _, o := range outs {
		if o.T != 0 {
			t.Errorf("out %+v after a zero-length grant", o)
		}
	}
	stopBye(t, s)
}

func find(outs []Out, ch string) []Out {
	var r []Out
	for _, o := range outs {
		if o.Ch == ch {
			r = append(r, o)
		}
	}
	return r
}

func TestGrantEndsInsideDelay(t *testing.T) {
	s := startFake(t, Options{})
	outs, err := s.RunUntil(105_000)
	if err != nil {
		t.Fatal(err)
	}
	got := find(outs, "reg.porta_out")
	if len(got) != 1 || got[0] != (Out{Ch: "reg.porta_out", V: 1, T: 100_000}) {
		t.Fatalf("first grant porta_out = %+v, want 1 at 100000", got)
	}
	if s.Now() != 105_000 {
		t.Fatalf("done at %d, want 105000", s.Now())
	}
	outs, err = s.RunUntil(120_000)
	if err != nil {
		t.Fatal(err)
	}
	want := []Out{{Ch: "reg.porta_out", V: 3, T: 110_000}, {Ch: "reg.porta_out", V: 2, T: 110_000}}
	got = find(outs, "reg.porta_out")
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("second grant porta_out = %+v, want %+v (delay ends at 110 ms)", got, want)
	}
	if sl := find(outs, "sleep"); len(sl) != 1 || sl[0] != (Out{Ch: "sleep", V: 3, T: 110_000}) {
		t.Fatalf("sleep = %+v, want power-down at 110000", sl)
	}
	stopBye(t, s)
}

func TestInputAtGrantBoundary(t *testing.T) {
	s := startFake(t, Options{})
	if _, err := s.RunUntil(200_000); err != nil {
		t.Fatal(err)
	}
	s.Set("button", 1)
	outs, err := s.RunUntil(300_000)
	if err != nil {
		t.Fatal(err)
	}
	want := []Out{{Ch: "sleep", V: 0, T: 200_000}, {Ch: "reg.porta_out", V: 6, T: 200_000}, {Ch: "reg.porta_out", V: 14, T: 205_000},
		{Ch: "sleep", V: 3, T: 205_000}}
	if len(outs) != len(want) {
		t.Fatalf("outs = %+v, want %+v", outs, want)
	}
	for i := range want {
		if outs[i] != want[i] {
			t.Fatalf("outs = %+v, want %+v", outs, want)
		}
	}
	stopBye(t, s)
}

func TestProtoMismatch(t *testing.T) {
	fw := fwtest.FakeFW(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s := NewSession(Options{Proto: 2})
	err := s.Start(ctx, exec.Command(fw))
	var pe *PeerError
	if !errors.As(err, &pe) || !pe.Sent || pe.Msg != "proto mismatch: sim 2, firmware 1" {
		t.Fatalf("Start = %v, want a sent err naming both versions", err)
	}
	end, _ := s.Stop()
	if end.Status == 0 || end.Status == -1 {
		t.Fatalf("firmware status %d, want a non-zero exit of its own", end.Status)
	}
}

func TestNoSimulator(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nobody-listens")
	cmd := exec.Command(fwtest.FakeFW(t), "--bus", path, "--wall-limit", "1")
	b, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() == 0 {
		t.Fatalf("firmware without a simulator: %v, want a non-zero exit", err)
	}
	if !strings.Contains(string(b), path) {
		t.Fatalf("message %q does not name the socket path", b)
	}
}

func TestGrantInThePast(t *testing.T) {
	s := startFake(t, Options{})
	if _, err := s.RunUntil(50_000); err != nil {
		t.Fatal(err)
	}
	_, err := s.RunUntil(10_000)
	var pe *PeerError
	if !errors.As(err, &pe) || pe.Sent || !strings.Contains(pe.Msg, "past") {
		t.Fatalf("RunUntil into the past = %v, want an err from the firmware", err)
	}
	end, _ := s.Stop()
	if end.Status != 2 {
		t.Fatalf("status %d, want 2 (peer_error)", end.Status)
	}
}

func TestGarbageFromSimulator(t *testing.T) {
	s := startFake(t, Options{})
	if _, err := s.RunUntil(1_000); err != nil {
		t.Fatal(err)
	}
	if err := s.sendRaw([]byte("this is not json\n")); err != nil {
		t.Fatal(err)
	}
	f, err := s.read()
	if err != nil || f.Kind() != "err" {
		t.Fatalf("after garbage: %v %v, want err", f, err)
	}
	if msg, _ := f.GetStr("msg"); msg != ClassNotObject {
		t.Fatalf("err msg %q, want the error class %q", msg, ClassNotObject)
	}
	end, _ := s.Stop()
	if end.Status != 2 {
		t.Fatalf("status %d, want 2 (peer_error)", end.Status)
	}
}
