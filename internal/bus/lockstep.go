// SPDX-License-Identifier: GPL-3.0-or-later

package bus

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Chan is one entry of the firmware's channel manifest.
type Chan struct {
	Name string // e.g. "reg.porta_out", "sleep", "button"
	Dir  string // "in" or "out"
	Type string // "f32", or "str" for a string channel (dbg.state)
}

// Hello is what the firmware announced in the handshake.
type Hello struct {
	Proto  int64
	Name   string // target, e.g. "hank/emisar-d3aa"
	Commit string // fork commit the firmware was built from
	Chans  []Chan
}

// Out is one output change: the channel's new value at sim time T (µs).
// A string channel (dbg.state) carries S and leaves V zero.
type Out struct {
	Ch string
	V  float32
	T  int64
	S  string
}

// End is how the firmware process ended.
type End struct {
	Reason string // from the end frame: bye, error, peer_error, wall_limit, no_progress, reset; "" if none came
	T      int64  // sim time of the end frame, µs
	Status int    // process exit status (-1 if killed by a signal)
	Stderr string // what the firmware wrote to stderr, when Options.Stderr was nil
}

// EndedError is returned by RunUntil when the firmware ended its run inside
// the grant (no_progress, reset, wall_limit, ...). Stop returns the full End.
type EndedError struct {
	Reason string
	T      int64
}

func (e *EndedError) Error() string {
	return fmt.Sprintf("bus: firmware ended with %s at %d us", e.Reason, e.T)
}

// PeerError is an err frame from the firmware, or one this side sent.
type PeerError struct {
	Msg  string
	Sent bool // true: this side detected the problem and sent err
}

func (e *PeerError) Error() string {
	if e.Sent {
		return "bus: sent err to the firmware: " + e.Msg
	}
	return "bus: err from the firmware: " + e.Msg
}

// Options configure a Session.
type Options struct {
	// Proto is the protocol version this side accepts; 0 means Proto.
	Proto int
	// HandshakeTimeout bounds connect and hello; 0 means 10 s.
	HandshakeTimeout time.Duration
	// Stderr receives the firmware's stderr; nil captures it into End.Stderr.
	Stderr io.Writer
}

type pendingIn struct {
	ch string
	v  float64
}

// Session is the simulator side of one lockstep sim-bus session with one
// firmware process. It is not safe for concurrent use.
type Session struct {
	opt     Options
	dir     string
	ln      net.Listener
	conn    net.Conn
	rd      *bufio.Reader
	cmd     *exec.Cmd
	stderr  *bytes.Buffer
	exited  chan struct{}
	waitErr error
	hello   Hello
	pending []pendingIn
	now     int64 // µs of the last done
	ended   *EndedError
	final   *End // set once the process has been waited for
	closed  bool // err sent or connection gone
	stopCtx func() bool
}

// NewSession returns a session that has not started yet.
func NewSession(opt Options) *Session {
	if opt.Proto == 0 {
		opt.Proto = Proto
	}
	if opt.HandshakeTimeout == 0 {
		opt.HandshakeTimeout = 10 * time.Second
	}
	return &Session{opt: opt}
}

// Hello returns the firmware's announcement (after Start).
func (s *Session) Hello() Hello { return s.hello }

// Now returns the sim time of the last done, in µs.
func (s *Session) Now() int64 { return s.now }

// Set queues an input change. Before Start it becomes part of the snapshot;
// after Start it is sent before the next run and takes effect at Now().
// Changes are sent in call order.
func (s *Session) Set(ch string, v float64) {
	s.pending = append(s.pending, pendingIn{ch, v})
}

// Start listens on a socket in a fresh 0700 directory, starts cmd with
// "--bus PATH" appended, and completes the handshake: hello, the channel
// manifest and sync from the firmware; welcome, the input snapshot and sync
// from this side. The firmware is then at sim time 0 and waits for a run.
// ctx bounds the whole session: when it is done the firmware is killed.
func (s *Session) Start(ctx context.Context, cmd *exec.Cmd) error {
	dir, err := os.MkdirTemp("", "asil-bus-")
	if err != nil {
		return fmt.Errorf("bus: socket dir: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		os.RemoveAll(dir)
		return fmt.Errorf("bus: socket dir: %w", err)
	}
	s.dir = dir
	path := filepath.Join(dir, "bus")
	if len(path) > 107 {
		s.cleanup()
		return fmt.Errorf("bus: socket path longer than 107 bytes: %s", path)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		s.cleanup()
		return fmt.Errorf("bus: listen: %w", err)
	}
	s.ln = ln

	cmd.Args = append(cmd.Args, "--bus", path)
	if s.opt.Stderr != nil {
		cmd.Stderr = s.opt.Stderr
	} else {
		s.stderr = &bytes.Buffer{}
		cmd.Stderr = s.stderr
	}
	if err := cmd.Start(); err != nil {
		s.cleanup()
		return fmt.Errorf("bus: start firmware: %w", err)
	}
	s.cmd = cmd
	s.exited = make(chan struct{})
	go func() {
		s.waitErr = cmd.Wait()
		close(s.exited)
	}()
	s.stopCtx = context.AfterFunc(ctx, func() {
		_ = cmd.Process.Kill()
		if c := s.conn; c != nil {
			_ = c.SetDeadline(time.Unix(1, 0))
		}
	})

	if err := s.accept(); err != nil {
		s.kill()
		return err
	}
	if err := s.handshake(); err != nil {
		// the firmware sees err or EOF and ends by itself; Stop reports how
		s.wait()
		return err
	}
	return nil
}

func (s *Session) accept() error {
	type res struct {
		c   net.Conn
		err error
	}
	ch := make(chan res, 1)
	go func() {
		c, err := s.ln.Accept()
		ch <- res{c, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return fmt.Errorf("bus: accept: %w", r.err)
		}
		s.conn = r.c
		s.rd = bufio.NewReaderSize(r.c, MaxLine+1)
		return nil
	case <-s.exited:
		s.ln.Close()
		return fmt.Errorf("bus: firmware exited before it connected (status %d)%s", s.cmd.ProcessState.ExitCode(), s.stderrTail())
	case <-time.After(s.opt.HandshakeTimeout):
		s.ln.Close()
		return fmt.Errorf("bus: firmware did not connect within %v", s.opt.HandshakeTimeout)
	}
}

func (s *Session) handshake() error {
	_ = s.conn.SetDeadline(time.Now().Add(s.opt.HandshakeTimeout))
	defer s.conn.SetDeadline(time.Time{})
	f, err := s.expect("hello")
	if err != nil {
		return err
	}
	proto, ok1 := f.GetInt("proto")
	name, ok2 := f.GetStr("name")
	commit, ok3 := f.GetStr("commit")
	n, ok4 := f.GetInt("chans")
	if !ok1 || !ok2 || !ok3 || !ok4 || n < 0 {
		return s.fail("hello needs proto, name, commit and chans")
	}
	if proto != int64(s.opt.Proto) {
		return s.fail(fmt.Sprintf("proto mismatch: sim %d, firmware %d", s.opt.Proto, proto))
	}
	h := Hello{Proto: proto, Name: name, Commit: commit}
	for i := int64(0); i < n; i++ {
		c, err := s.expect("chan")
		if err != nil {
			return err
		}
		ch, ok1 := c.GetStr("ch")
		dir, ok2 := c.GetStr("dir")
		typ, ok3 := c.GetStr("type")
		if !ok1 || !ok2 || !ok3 || (dir != "in" && dir != "out") {
			return s.fail("chan needs ch, dir (in/out) and type")
		}
		h.Chans = append(h.Chans, Chan{ch, dir, typ})
	}
	sync, err := s.expect("sync")
	if err != nil {
		return err
	}
	if t, ok := sync.GetInt("t"); !ok || t != 0 {
		return s.fail("sync needs t 0")
	}
	s.hello = h

	var buf bytes.Buffer
	buf.Write(Encode(NewFrame("welcome").Int("proto", int64(s.opt.Proto)).Int("t", 0)))
	s.writeInputs(&buf)
	buf.Write(Encode(NewFrame("sync").Int("t", 0)))
	return s.write(buf.Bytes())
}

// RunUntil grants sim time up to until (µs) and returns the output changes
// the firmware reported in that grant, in order. Pending inputs are sent
// first. If the firmware ends its run inside the grant, RunUntil returns the
// changes so far and an *EndedError.
func (s *Session) RunUntil(until int64) ([]Out, error) {
	if s.ended != nil {
		return nil, s.ended
	}
	if s.closed {
		return nil, errors.New("bus: session is closed")
	}
	var buf bytes.Buffer
	s.writeInputs(&buf)
	buf.Write(Encode(NewFrame("run").Int("until", until)))
	if err := s.write(buf.Bytes()); err != nil {
		return nil, err
	}
	var outs []Out
	for {
		f, err := s.read()
		if err != nil {
			return outs, err
		}
		switch f.Kind() {
		case "out":
			ch, ok1 := f.GetStr("ch")
			v, ok2 := f.GetF32("v")
			t, ok3 := f.GetInt("t")
			str, okS := f.GetStr("s")
			if !ok1 || !(ok2 || okS) || !ok3 {
				return outs, s.fail("out needs ch, v (or s) and t")
			}
			outs = append(outs, Out{Ch: ch, V: v, T: t, S: str})
		case "done":
			t, ok := f.GetInt("t")
			if !ok || t != until {
				return outs, s.fail(fmt.Sprintf("done t %d, want %d", t, until))
			}
			s.now = until
			return outs, nil
		case "end":
			return outs, s.gotEnd(f)
		case "err":
			return outs, s.gotErr(f)
		default:
			return outs, s.fail("unexpected " + f.Kind())
		}
	}
}

// Stop ends the session: it sends bye if the run has not ended, reads the
// end frame, waits for the process and removes the socket directory.
func (s *Session) Stop() (End, error) {
	var stopErr error
	if s.final == nil && s.ended == nil && !s.closed && s.conn != nil {
		if err := s.write(Encode(NewFrame("bye"))); err != nil {
			stopErr = err
		} else {
			_ = s.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
			for {
				f, err := s.read()
				if err != nil {
					stopErr = err
					break
				}
				if f.Kind() == "end" {
					_ = s.gotEnd(f)
					break
				}
				if f.Kind() != "out" {
					stopErr = fmt.Errorf("bus: unexpected %s after bye", f.Kind())
					break
				}
			}
		}
	}
	end := s.wait()
	if stopErr == nil && end.Reason == "" {
		stopErr = errors.New("bus: firmware ended without an end frame")
	}
	return end, stopErr
}

// ---------------------------------------------------------------- internals

func (s *Session) writeInputs(buf *bytes.Buffer) {
	for _, in := range s.pending {
		buf.Write(Encode(NewFrame("in").Str("ch", in.ch).Num("v", in.v).Int("t", s.now)))
	}
	s.pending = nil
}

func (s *Session) write(b []byte) error {
	if _, err := s.conn.Write(b); err != nil {
		s.closed = true
		return fmt.Errorf("bus: write: %w", err)
	}
	return nil
}

// sendRaw writes bytes as they are (tests: garbage, protocol violations).
func (s *Session) sendRaw(b []byte) error { return s.write(b) }

func (s *Session) read() (Frame, error) {
	line, err := s.rd.ReadSlice('\n')
	if err == bufio.ErrBufferFull {
		return Frame{}, s.fail(ClassTooLong)
	}
	if err != nil {
		s.closed = true
		if errors.Is(err, io.EOF) {
			return Frame{}, fmt.Errorf("bus: firmware closed the connection%s", s.stderrTail())
		}
		return Frame{}, fmt.Errorf("bus: read: %w", err)
	}
	f, err := Decode(line[:len(line)-1])
	if err != nil {
		var de *DecodeError
		if errors.As(err, &de) {
			return Frame{}, s.fail(de.Class)
		}
		return Frame{}, s.fail(err.Error())
	}
	return f, nil
}

func (s *Session) expect(kind string) (Frame, error) {
	f, err := s.read()
	if err != nil {
		return f, err
	}
	if f.Kind() == "err" {
		return f, s.gotErr(f)
	}
	if f.Kind() != kind {
		return f, s.fail(fmt.Sprintf("expected %s, got %s", kind, f.Kind()))
	}
	return f, nil
}

// fail sends err with msg and closes the connection.
func (s *Session) fail(msg string) error {
	if !s.closed && s.conn != nil {
		_, _ = s.conn.Write(Encode(NewFrame("err").Str("msg", msg)))
		s.closed = true
		_ = s.conn.Close()
	}
	return &PeerError{Msg: msg, Sent: true}
}

func (s *Session) gotErr(f Frame) error {
	msg, _ := f.GetStr("msg")
	s.closed = true
	return &PeerError{Msg: msg}
}

func (s *Session) gotEnd(f Frame) error {
	reason, _ := f.GetStr("reason")
	t, _ := f.GetInt("t")
	s.ended = &EndedError{Reason: reason, T: t}
	return s.ended
}

func (s *Session) stderrTail() string {
	if s.stderr == nil || s.stderr.Len() == 0 {
		return ""
	}
	b := bytes.TrimSpace(s.stderr.Bytes())
	if len(b) > 512 {
		b = b[len(b)-512:]
	}
	return ": " + string(b)
}

func (s *Session) kill() {
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	s.wait()
}

// wait waits for the process (killing it after 10 s) and cleans up.
func (s *Session) wait() End {
	if s.final != nil {
		return *s.final
	}
	var end End
	if s.ended != nil {
		end.Reason, end.T = s.ended.Reason, s.ended.T
	}
	if s.cmd != nil && s.exited != nil {
		select {
		case <-s.exited:
		case <-time.After(10 * time.Second):
			_ = s.cmd.Process.Kill()
			<-s.exited
		}
		end.Status = s.cmd.ProcessState.ExitCode()
	}
	if s.stderr != nil {
		end.Stderr = s.stderr.String()
	}
	s.cleanup()
	s.final = &end
	return end
}

func (s *Session) cleanup() {
	if s.stopCtx != nil {
		s.stopCtx()
		s.stopCtx = nil
	}
	if s.conn != nil {
		_ = s.conn.Close()
	}
	if s.ln != nil {
		_ = s.ln.Close()
	}
	if s.dir != "" {
		_ = os.RemoveAll(s.dir)
		s.dir = ""
	}
}
