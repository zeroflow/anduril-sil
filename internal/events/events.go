// SPDX-License-Identifier: GPL-3.0-or-later

// Package events is the supervisor-owned broker behind `asil watch`: the
// driver publishes typed change events, every watcher gets its own bounded
// queue, and nobody ever blocks the driver.
//
// Copied from esphome-sil internal/events at commit 5e52905, without the
// sample ring and the fault history, with the kinds of anduril-sil (design
// D6) and a fixed JSON layout: an in, out or end line is the scenario
// trace's line with "seq" after "k".
package events

import (
	"encoding/json"
	"errors"
	"strconv"
	"sync"
)

const (
	// MaxSubscribers is how many streams one instance serves at once.
	MaxSubscribers = 16
	// SubscriberBuffer is the size of each subscriber's queue. One manual
	// step of 10 s with the dbg.* channels publishes over 1000 events.
	SubscriberBuffer = 8192
)

// Kinds are the change events the driver publishes. The stream also carries
// snapshot, lagged and stopped lines, which are not kinds a watcher can
// select.
var Kinds = []string{"in", "out", "boot", "end", "phase"}

// Event is one change. T is instance sim time in µs, Seq a strictly
// increasing number per broker. The fields used depend on K:
//
//	in, out  Ch, V                    {"t","k","seq","ch","v"}
//	out      Ch, S (string channel)   {"t","k","seq","ch","s"}
//	end      Reason, Status           {"t","k","seq","reason","status"}
//	boot     Boots, Target, Commit    {"t","k","seq","boots","target","commit"}
//	phase    Phase                    {"t","k","seq","phase"}
//	lagged   Dropped                  {"t","k","seq","dropped"}
type Event struct {
	T       int64   `json:"t"`
	K       string  `json:"k"`
	Seq     uint64  `json:"seq"`
	Ch      string  `json:"ch,omitempty"`
	V       float64 `json:"v,omitempty"`
	S       string  `json:"s,omitempty"`
	Reason  string  `json:"reason,omitempty"`
	Status  int     `json:"status,omitempty"`
	Boots   int     `json:"boots,omitempty"`
	Target  string  `json:"target,omitempty"`
	Commit  string  `json:"commit,omitempty"`
	Phase   string  `json:"phase,omitempty"`
	Dropped uint64  `json:"dropped,omitempty"`
}

// FormatV writes a value the way the wire and the scenario trace do: the
// shortest text of its float32 value.
func FormatV(v float64) string { return strconv.FormatFloat(float64(float32(v)), 'g', -1, 32) }

// MarshalJSON writes the fixed layout of the kind (see Event).
func (e Event) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, 96)
	b = append(b, `{"t":`...)
	b = strconv.AppendInt(b, e.T, 10)
	b = append(b, `,"k":`...)
	b = appendStr(b, e.K)
	b = append(b, `,"seq":`...)
	b = strconv.AppendUint(b, e.Seq, 10)
	switch e.K {
	case "in", "out":
		b = append(b, `,"ch":`...)
		b = appendStr(b, e.Ch)
		if e.S != "" {
			b = append(b, `,"s":`...)
			b = appendStr(b, e.S)
			break
		}
		b = append(b, `,"v":`...)
		b = append(b, FormatV(e.V)...)
	case "end":
		b = append(b, `,"reason":`...)
		b = appendStr(b, e.Reason)
		b = append(b, `,"status":`...)
		b = strconv.AppendInt(b, int64(e.Status), 10)
	case "boot":
		b = append(b, `,"boots":`...)
		b = strconv.AppendInt(b, int64(e.Boots), 10)
		b = append(b, `,"target":`...)
		b = appendStr(b, e.Target)
		b = append(b, `,"commit":`...)
		b = appendStr(b, e.Commit)
	case "phase":
		b = append(b, `,"phase":`...)
		b = appendStr(b, e.Phase)
	case "lagged":
		b = append(b, `,"dropped":`...)
		b = strconv.AppendUint(b, e.Dropped, 10)
	}
	return append(b, '}'), nil
}

func appendStr(b []byte, s string) []byte {
	q, _ := json.Marshal(s)
	return append(b, q...)
}

// Errors of Subscribe.
var (
	ErrTooMany = errors.New("too many event streams")
	ErrClosed  = errors.New("the event broker is closed")
)

// UnknownKind returns the first of kinds that is not in Kinds, or "".
func UnknownKind(kinds []string) string {
	for _, k := range kinds {
		known := false
		for _, want := range Kinds {
			if k == want {
				known = true
				break
			}
		}
		if !known {
			return k
		}
	}
	return ""
}

// Broker fans events out to subscribers. All methods are safe for
// concurrent use.
type Broker struct {
	buf int

	mu     sync.Mutex
	seq    uint64
	subs   map[*Sub]struct{}
	closed bool
}

// NewBroker returns an empty broker whose subscribers buffer
// SubscriberBuffer events.
func NewBroker() *Broker { return newBroker(SubscriberBuffer) }

func newBroker(buf int) *Broker {
	return &Broker{buf: buf, subs: map[*Sub]struct{}{}}
}

// Sub is one subscription. Read events from C; call Close when done.
type Sub struct {
	b     *Broker
	ch    chan Event
	kinds map[string]bool // nil = every kind
	start uint64

	// Guarded by b.mu.
	dropped     uint64 // events lost since the last delivered one
	lastDropSeq uint64
	lastDropT   int64
	closed      bool
}

// Publish stamps ev with the next seq and offers it to every subscriber
// whose filter accepts it. It never blocks: a subscriber whose queue is full
// loses the event and is told with a lagged event before its next delivered
// one. After Close it does nothing.
func (b *Broker) Publish(ev Event) uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return b.seq
	}
	b.seq++
	ev.Seq = b.seq
	for s := range b.subs {
		s.offer(ev)
	}
	return ev.Seq
}

// offer queues ev for s. The broker's lock is held.
func (s *Sub) offer(ev Event) {
	if s.kinds != nil && !s.kinds[ev.K] {
		return
	}
	need := 1
	if s.dropped > 0 {
		need = 2 // the lagged marker and the event
	}
	// the last slot of the queue is reserved for the lagged marker at Close
	if cap(s.ch)-1-len(s.ch) < need {
		s.dropped++
		s.lastDropSeq, s.lastDropT = ev.Seq, ev.T
		return
	}
	if s.dropped > 0 {
		s.ch <- Event{T: s.lastDropT, K: "lagged", Seq: s.lastDropSeq, Dropped: s.dropped}
		s.dropped = 0
	}
	s.ch <- ev
}

// Seq is the seq of the last published event (0 before the first).
func (b *Broker) Seq() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.seq
}

// Subscribe registers a subscriber for kinds (empty = all). It fails with
// ErrTooMany at MaxSubscribers, ErrClosed after Close and with an error for
// a kind that is not in Kinds.
func (b *Broker) Subscribe(kinds []string) (*Sub, error) {
	if k := UnknownKind(kinds); k != "" {
		return nil, errors.New("unknown event kind " + k)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, ErrClosed
	}
	if len(b.subs) >= MaxSubscribers {
		return nil, ErrTooMany
	}
	s := &Sub{b: b, ch: make(chan Event, b.buf+1), start: b.seq} // +1: the reserved slot (offer)
	if len(kinds) > 0 {
		s.kinds = make(map[string]bool, len(kinds))
		for _, k := range kinds {
			s.kinds[k] = true
		}
	}
	b.subs[s] = struct{}{}
	return s, nil
}

// Close ends every subscription (their channels close after the buffered
// events) and makes later Subscribe calls fail. Idempotent.
func (b *Broker) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	for s := range b.subs {
		s.closed = true
		if s.dropped > 0 { // events lost at the end are reported too (the reserved slot)
			s.ch <- Event{T: s.lastDropT, K: "lagged", Seq: s.lastDropSeq, Dropped: s.dropped}
		}
		close(s.ch)
	}
	b.subs = map[*Sub]struct{}{}
}

// C delivers the subscriber's events; it is closed by Broker.Close or
// Sub.Close.
func (s *Sub) C() <-chan Event { return s.ch }

// Start is the broker seq at the moment of subscription: every event with a
// higher seq that passes the filter reaches C (or is counted by a lagged
// event).
func (s *Sub) Start() uint64 { return s.start }

// Close ends this subscription and frees its slot. Idempotent.
func (s *Sub) Close() {
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	delete(s.b.subs, s)
	close(s.ch)
}
