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
