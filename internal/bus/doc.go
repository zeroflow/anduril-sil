// SPDX-License-Identifier: GPL-3.0-or-later

// Package bus implements the sim-bus between the simulator and one host
// firmware process: flat NDJSON frames over a Unix socket, in lockstep.
// The wire contract is protocol/PROTOCOL.md; the line grammar is pinned by
// protocol/vectors/frames.tsv, which codec_test.go and the fork's C codec
// test both read.
//
// # Codec
//
// [Frame], [NewFrame], [Encode] and [Decode] are the esphome-sil codec,
// copied unchanged apart from the package path. A [DecodeError] carries the
// error class that the receiver sends back in an err frame before it closes.
//
// # Lockstep session
//
// A [Session] owns one firmware process. The simulator owns sim time: it
// grants time explicitly, and the firmware runs exactly up to the granted
// time, reports its output changes with their sim times, and answers done.
//
//	s := bus.NewSession(bus.Options{})
//	s.Set("vbat", 3.7) // before Start: part of the input snapshot
//	s.Set("temp", 25)
//	if err := s.Start(ctx, exec.Command(firmware, "--eeprom", file)); err != nil {
//		...
//	}
//	outs, err := s.RunUntil(8_000_000) // µs; outs are in the order they happened
//	s.Set("button", 1)                 // takes effect at s.Now() = 8 s
//	outs, err = s.RunUntil(8_100_000)
//	end, err := s.Stop() // bye; end.Reason "bye", end.Status 0
//
// Start creates the socket in a fresh 0700 directory, appends --bus PATH to
// the command, and completes the handshake ([Session.Hello] holds the
// target, the fork commit and the channel manifest). Inputs set with
// [Session.Set] are sent before the next run, in call order, and take effect
// at the time of the last done, so the outputs do not depend on how time is
// split into grants.
//
// Errors: RunUntil returns an [*EndedError] when the firmware ended its run
// inside the grant (no_progress, reset, wall_limit; [Session.Stop] then
// gives the process status), and a [*PeerError] for an err frame in either
// direction. When the firmware sends a line that does not decode, the
// session sends err with the error class and closes. Cancelling the context
// given to Start kills the firmware.
package bus
