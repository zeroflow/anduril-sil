// SPDX-License-Identifier: GPL-3.0-or-later

package events

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

func drain(s *Sub, n int) []Event {
	var out []Event
	for i := 0; i < n; i++ {
		select {
		case ev, ok := <-s.C():
			if !ok {
				return out
			}
			out = append(out, ev)
		default:
			return out
		}
	}
	return out
}

func TestPublishAssignsIncreasingSeq(t *testing.T) {
	b := NewBroker()
	for want := uint64(1); want <= 3; want++ {
		if got := b.Publish(Event{K: "out"}); got != want {
			t.Fatalf("Publish #%d returned seq %d", want, got)
		}
	}
	if b.Seq() != 3 {
		t.Fatalf("Seq() = %d, want 3", b.Seq())
	}
	s, err := b.Subscribe(nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Start() != 3 {
		t.Fatalf("Start() = %d, want 3 (the seq at the moment of subscription)", s.Start())
	}
	b.Publish(Event{K: "out", Ch: "x", V: 1.0})
	ev := <-s.C()
	if ev.Seq != 4 || ev.K != "out" {
		t.Fatalf("got %+v, want seq 4 duty", ev)
	}
}

func TestSlowSubscriberNeverBlocksAndLagsOnce(t *testing.T) {
	b := newBroker(4)
	slow, _ := b.Subscribe(nil)
	fast, _ := b.Subscribe(nil)
	for i := 0; i < 4; i++ {
		b.Publish(Event{K: "out"})
		<-fast.C()
	}
	// slow never read: its buffer (4) is full. Five more are dropped; Publish must not block.
	for i := 0; i < 5; i++ {
		b.Publish(Event{K: "in"})
		<-fast.C()
	}
	if got := drain(slow, 2); len(got) != 2 || got[0].Seq != 1 || got[1].Seq != 2 {
		t.Fatalf("drained %+v, want the first two events", got)
	}
	// Room for two (the lagged marker and the event): 4 buffered, 2 read, 2 free.
	b.Publish(Event{K: "in", Ch: "button", V: 1}) // seq 10
	rest := drain(slow, 10)
	if len(rest) != 4 {
		t.Fatalf("got %d events after the drain, want 2 buffered + lagged + event: %+v", len(rest), rest)
	}
	if rest[2].K != "lagged" || rest[2].Dropped != 5 {
		t.Fatalf("rest[2] = %+v, want one lagged marker with dropped 5", rest[2])
	}
	if rest[3].K != "in" || rest[3].Ch != "button" || rest[3].Seq != 10 {
		t.Fatalf("rest[3] = %+v, want the button event seq 10 right after the marker", rest[3])
	}
	if !(rest[1].Seq < rest[2].Seq && rest[2].Seq < rest[3].Seq) {
		t.Fatalf("seqs must keep increasing across the marker: %+v", rest)
	}
}

// Events lost right before Close are still reported: the stream ends with
// a lagged marker (asil-watch "Slow readers and stream end").
func TestLaggedAtClose(t *testing.T) {
	b := newBroker(2)
	s, _ := b.Subscribe(nil)
	for i := 0; i < 5; i++ {
		b.Publish(Event{T: int64(i), K: "out"})
	}
	b.Close()
	var got []Event
	for ev := range s.C() {
		got = append(got, ev)
	}
	if len(got) != 3 || got[2].K != "lagged" || got[2].Dropped != 3 || got[2].Seq != 5 || got[2].T != 4 {
		t.Fatalf("got %+v, want two events and lagged(3) at seq 5", got)
	}
}

func TestKindFilterNeverDropsLagged(t *testing.T) {
	b := newBroker(2)
	s, err := b.Subscribe([]string{"out"})
	if err != nil {
		t.Fatal(err)
	}
	b.Publish(Event{K: "in"})
	b.Publish(Event{K: "boot"})
	if got := drain(s, 5); len(got) != 0 {
		t.Fatalf("filtered kinds were delivered: %+v", got)
	}
	b.Publish(Event{K: "out"})
	b.Publish(Event{K: "out"})
	b.Publish(Event{K: "out"}) // dropped (buffer 2)
	got := drain(s, 5)
	if len(got) != 2 || got[0].K != "out" || got[1].K != "out" {
		t.Fatalf("got %+v, want two duty events", got)
	}
	b.Publish(Event{K: "out"})
	got = drain(s, 5)
	if len(got) != 2 || got[0].K != "lagged" || got[0].Dropped != 1 || got[1].K != "out" {
		t.Fatalf("got %+v, want lagged(1) then duty", got)
	}
}

func TestUnknownKind(t *testing.T) {
	if k := UnknownKind([]string{"out", "nope", "x"}); k != "nope" {
		t.Fatalf("UnknownKind = %q, want nope", k)
	}
	if k := UnknownKind(Kinds); k != "" {
		t.Fatalf("UnknownKind(Kinds) = %q, want none", k)
	}
	b := NewBroker()
	if _, err := b.Subscribe([]string{"nope"}); err == nil {
		t.Fatal("Subscribe accepted an unknown kind")
	}
}

func TestCloseClosesSubscribers(t *testing.T) {
	b := NewBroker()
	s1, _ := b.Subscribe(nil)
	s2, _ := b.Subscribe(nil)
	b.Publish(Event{K: "out"})
	b.Close()
	b.Close() // idempotent
	for _, s := range []*Sub{s1, s2} {
		if ev, ok := <-s.C(); !ok || ev.K != "out" {
			t.Fatalf("a buffered event must survive Close: %+v %v", ev, ok)
		}
		if _, ok := <-s.C(); ok {
			t.Fatal("channel still open after Close")
		}
	}
	if _, err := b.Subscribe(nil); !errors.Is(err, ErrClosed) {
		t.Fatalf("Subscribe after Close: %v, want ErrClosed", err)
	}
	b.Publish(Event{K: "out"}) // must not panic
	s1.Close()                 // after Broker.Close: no-op
}

func TestSubscriberCap(t *testing.T) {
	b := NewBroker()
	var subs []*Sub
	for i := 0; i < MaxSubscribers; i++ {
		s, err := b.Subscribe(nil)
		if err != nil {
			t.Fatalf("subscriber %d: %v", i+1, err)
		}
		subs = append(subs, s)
	}
	if _, err := b.Subscribe(nil); !errors.Is(err, ErrTooMany) {
		t.Fatalf("the %dth Subscribe: %v, want ErrTooMany", MaxSubscribers+1, err)
	}
	subs[3].Close()
	subs[3].Close() // twice is fine
	if _, ok := <-subs[3].C(); ok {
		t.Fatal("a closed subscriber's channel is still open")
	}
	if _, err := b.Subscribe(nil); err != nil {
		t.Fatalf("Subscribe after a slot was freed: %v", err)
	}
}

func TestConcurrentUse(t *testing.T) {
	b := NewBroker()
	var wg sync.WaitGroup
	for p := 0; p < 4; p++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 2000; i++ {
				b.Publish(Event{K: "in", V: float64(i)})
			}
		}()
	}
	for c := 0; c < 4; c++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				s, err := b.Subscribe([]string{"in"})
				if err != nil {
					continue
				}
				drain(s, 10)
				s.Close()
			}
		}()
	}
	wg.Wait()
	if b.Seq() != 8000 {
		t.Fatalf("Seq() = %d, want 8000", b.Seq())
	}
}

// The JSON of an in, out or end event is the scenario trace's line with
// "seq" after "k"; the other kinds have their fixed layout.
func TestEventJSON(t *testing.T) {
	cases := []struct {
		ev   Event
		want string
	}{
		{Event{T: 8000000, K: "in", Seq: 7, Ch: "button", V: 1}, `{"t":8000000,"k":"in","seq":7,"ch":"button","v":1}`},
		{Event{T: 0, K: "in", Seq: 1, Ch: "vbat", V: 3.7}, `{"t":0,"k":"in","seq":1,"ch":"vbat","v":3.7}`},
		{Event{T: 5, K: "out", Seq: 2, Ch: "reg.dac0_data", V: 0}, `{"t":5,"k":"out","seq":2,"ch":"reg.dac0_data","v":0}`},
		{Event{T: 20000000, K: "end", Seq: 9, Reason: "bye", Status: 0}, `{"t":20000000,"k":"end","seq":9,"reason":"bye","status":0}`},
		{Event{T: 3, K: "boot", Seq: 4, Boots: 2, Target: "fake", Commit: "abc"}, `{"t":3,"k":"boot","seq":4,"boots":2,"target":"fake","commit":"abc"}`},
		{Event{T: 3, K: "phase", Seq: 5, Phase: "halted"}, `{"t":3,"k":"phase","seq":5,"phase":"halted"}`},
		{Event{T: 3, K: "lagged", Seq: 6, Dropped: 12}, `{"t":3,"k":"lagged","seq":6,"dropped":12}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.ev)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("got  %s\nwant %s", b, c.want)
		}
		var back Event
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatal(err)
		}
		if back.K != c.ev.K || back.Seq != c.ev.Seq || back.Ch != c.ev.Ch || float32(back.V) != float32(c.ev.V) {
			t.Errorf("round trip of %s gave %+v", b, back)
		}
	}
}
