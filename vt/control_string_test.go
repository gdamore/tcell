// Copyright 2026 The TCell Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package vt

import (
	"strings"
	"testing"
)

// writeAll feeds s to the terminal, retrying partial writes.
func writeAll(t *testing.T, term MockTerm, s string) {
	t.Helper()
	b := []byte(s)
	for len(b) != 0 {
		n, err := term.Write(b)
		if err != nil {
			t.Fatalf("write %q: %v", string(b), err)
		}
		if n == 0 {
			t.Fatalf("write %q made no progress", string(b))
		}
		b = b[n:]
	}
}

func newTestTerm(t *testing.T) (*mockTerm, *emulator) {
	t.Helper()
	term := NewMockTerm(MockOptSize{X: 80, Y: 24}, MockOptColors(256))
	if err := term.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	mt := term.(*mockTerm)
	return mt, mt.em.(*emulator)
}

// An OSC string shorter than the limit is still delivered to the screen.
func TestControlStringUnderLimit(t *testing.T) {
	mt, _ := newTestTerm(t)
	writeAll(t, mt, "\x1b]0;"+strings.Repeat("x", 1024)+"\x07")
	writeAll(t, mt, "AB")
	if got := mt.GetCell(Coord{X: 0, Y: 0}).C; got != "A" {
		t.Fatalf("cell 0 after a short OSC = %q, want A", got)
	}
	if got := mt.GetCell(Coord{X: 1, Y: 0}).C; got != "B" {
		t.Fatalf("cell 1 after a short OSC = %q, want B", got)
	}
}

// A string that never terminates must not grow the input buffer without bound.
func TestControlStringOverLimitOSC(t *testing.T) {
	mt, em := newTestTerm(t)
	writeAll(t, mt, "\x1b]0;")
	chunk := strings.Repeat("x", 64<<10)
	for sent := 0; sent < 4<<20; sent += len(chunk) {
		writeAll(t, mt, chunk)
		if got := em.inBuf.Len(); got > ControlStringLimit {
			t.Fatalf("inBuf grew to %d bytes, limit is %d", got, ControlStringLimit)
		}
	}
	if !em.discardString {
		t.Fatalf("over-limit OSC did not start discarding")
	}
	// The terminator ends the discarded string, and output works again.
	writeAll(t, mt, "\x07")
	writeAll(t, mt, "AB")
	if got := mt.GetCell(Coord{X: 0, Y: 0}).C; got != "A" {
		t.Fatalf("cell 0 after the discarded OSC = %q, want A", got)
	}
	if got := mt.GetCell(Coord{X: 1, Y: 0}).C; got != "B" {
		t.Fatalf("cell 1 after the discarded OSC = %q, want B", got)
	}
}

// A DCS string shares the same buffer and must be bounded too.
func TestControlStringOverLimitDCS(t *testing.T) {
	mt, em := newTestTerm(t)
	writeAll(t, mt, "\x1bP1;2;3")
	chunk := strings.Repeat("y", 64<<10)
	for sent := 0; sent < 2<<20; sent += len(chunk) {
		writeAll(t, mt, chunk)
		if got := em.inBuf.Len(); got > ControlStringLimit {
			t.Fatalf("inBuf grew to %d bytes, limit is %d", got, ControlStringLimit)
		}
	}
	writeAll(t, mt, "\x1b\\")
	writeAll(t, mt, "AB")
	if got := mt.GetCell(Coord{X: 0, Y: 0}).C; got != "A" {
		t.Fatalf("cell 0 after the discarded DCS = %q, want A", got)
	}
}

// The escape-backslash terminator still ends an over-limit string, because the
// parser remembers the ESC even though the bytes are being discarded.
func TestControlStringOverLimitEndsOnST(t *testing.T) {
	mt, em := newTestTerm(t)
	writeAll(t, mt, "\x1b]0;")
	chunk := strings.Repeat("z", 64<<10)
	for sent := 0; sent < 2<<20; sent += len(chunk) {
		writeAll(t, mt, chunk)
	}
	if !em.discardString {
		t.Fatalf("expected the OSC to be discarded")
	}
	writeAll(t, mt, "\x1b\\")
	if em.discardString {
		t.Fatalf("ST did not end the discarded OSC")
	}
	writeAll(t, mt, "AB")
	if got := mt.GetCell(Coord{X: 0, Y: 0}).C; got != "A" {
		t.Fatalf("cell 0 after ST = %q, want A", got)
	}
}

// A CSI that never ends grows the same buffer, so the cap has to cover it too.
func TestControlStringOverLimitCSI(t *testing.T) {
	mt, em := newTestTerm(t)
	writeAll(t, mt, "\x1b[")
	digits := strings.Repeat("1", 64<<10)
	for sent := 0; sent < 2<<20; sent += len(digits) {
		writeAll(t, mt, digits)
		if got := em.inBuf.Len(); got > ControlStringLimit {
			t.Fatalf("inBuf grew to %d bytes, limit is %d", got, ControlStringLimit)
		}
	}
	if !em.discardString {
		t.Fatalf("over-limit CSI did not start discarding")
	}
	writeAll(t, mt, "m")
	writeAll(t, mt, "AB")
	if got := mt.GetCell(Coord{X: 0, Y: 0}).C; got != "A" {
		t.Fatalf("cell 0 after the discarded CSI = %q, want A", got)
	}
}

// PM and APC strings share the buffer with OSC and DCS.
func TestControlStringOverLimitPMandAPC(t *testing.T) {
	for _, start := range []string{"\x1b^", "\x1b_"} {
		mt, em := newTestTerm(t)
		writeAll(t, mt, start)
		chunk := strings.Repeat("q", 64<<10)
		for sent := 0; sent < 2<<20; sent += len(chunk) {
			writeAll(t, mt, chunk)
			if got := em.inBuf.Len(); got > ControlStringLimit {
				t.Fatalf("%q: inBuf grew to %d bytes, limit is %d", start, got, ControlStringLimit)
			}
		}
		writeAll(t, mt, "\x07")
		writeAll(t, mt, "AB")
		if got := mt.GetCell(Coord{X: 0, Y: 0}).C; got != "A" {
			t.Fatalf("%q: cell 0 after the discarded string = %q, want A", start, got)
		}
	}
}

// A UTF-8 encoded C1 byte inside a string goes through the same buffer: the
// first 0xc2 is held as a prefix, the second is stored as a string byte.
func TestControlStringUTF8C1Byte(t *testing.T) {
	mt, em := newTestTerm(t)
	writeAll(t, mt, "\x1b]0;abc\xc2")
	before := em.inBuf.Len()
	writeAll(t, mt, "\xc2")
	if got := em.inBuf.Len(); got != before+1 {
		t.Fatalf("inBuf = %d bytes after a doubled 0xc2, want %d", got, before+1)
	}
	writeAll(t, mt, "\x07")
	writeAll(t, mt, "AB")
	if got := mt.GetCell(Coord{X: 0, Y: 0}).C; got != "A" {
		t.Fatalf("cell 0 after the UTF-8 C1 byte = %q, want A", got)
	}
}

// Every terminator the parser accepts must end its string, including the 8-bit
// C1 form, so the state machine returns to normal input either way.
func TestControlStringTerminators(t *testing.T) {
	cases := []struct {
		name string
		opts []MockOpt
		seq  string
	}{
		{"OSC BEL", nil, "\x1b]0;title\x07"},
		{"OSC ST", nil, "\x1b]0;title\x1b\\"},
		{"OSC 8-bit ST", []MockOpt{MockOpt8BitControls{}}, "\x1b]0;title\x9c"},
		{"DCS ST", nil, "\x1bP1;2;3payload\x1b\\"},
		{"PM BEL", nil, "\x1b^payload\x07"},
		{"APC ST", nil, "\x1b_payload\x1b\\"},
		{"CSI complete", nil, "\x1b[31m"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			opts := append([]MockOpt{MockOptSize{X: 80, Y: 24}, MockOptColors(256)}, c.opts...)
			term := NewMockTerm(opts...)
			if err := term.Start(); err != nil {
				t.Fatalf("start: %v", err)
			}
			writeAll(t, term, c.seq)
			writeAll(t, term, "AB")
			if got := term.GetCell(Coord{X: 0, Y: 0}).C; got != "A" {
				t.Fatalf("cell 0 after %q = %q, want A", c.seq, got)
			}
			if got := term.GetCell(Coord{X: 1, Y: 0}).C; got != "B" {
				t.Fatalf("cell 1 after %q = %q, want B", c.seq, got)
			}
		})
	}
}

// The remaining terminator and non-terminator bytes the string states accept,
// so every branch of the state machine is exercised at least once.
func TestControlStringByteCoverage(t *testing.T) {
	cases := []struct {
		name string
		opts []MockOpt
		seq  string
	}{
		{"CSI intermediate", nil, "\x1b[1 q"},
		{"OSC lone backslash", nil, "\x1b]0;a\\b\x07"},
		{"PM UTF-8 C1 prefix", nil, "\x1b^a\xc2b\x07"},
		{"PM 8-bit ST", []MockOpt{MockOpt8BitControls{}}, "\x1b^abc\x9c"},
		{"PM lone backslash", nil, "\x1b^a\\b\x07"},
		{"OSC 8-bit ST via UTF-8", []MockOpt{MockOpt8BitControls{}}, "\x1b]0;x\xc2\x9c"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			opts := append([]MockOpt{MockOptSize{X: 80, Y: 24}, MockOptColors(256)}, c.opts...)
			term := NewMockTerm(opts...)
			if err := term.Start(); err != nil {
				t.Fatalf("start: %v", err)
			}
			writeAll(t, term, c.seq)
			writeAll(t, term, "AB")
			if got := term.GetCell(Coord{X: 0, Y: 0}).C; got != "A" {
				t.Fatalf("cell 0 after %q = %q, want A", c.seq, got)
			}
		})
	}
}
