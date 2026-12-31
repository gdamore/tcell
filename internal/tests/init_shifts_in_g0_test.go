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

package tests

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

// TestInitShiftsInToG0 checks that Init shifts in to G0.
// The terminal may have been left shifted out, say by cat of a binary file.
// G1 is line drawing, so text would come out as box characters.
func TestInitShiftsInToG0(t *testing.T) {
	t.Parallel()
	tty := &SpyTty{MockTerm: vt.NewMockTerm()}
	s, err := tcell.NewTerminfoScreenFromTty(tty)
	if err != nil {
		t.Fatalf("failed to get screen: %v", err)
	}
	if err := s.Init(); err != nil {
		t.Fatalf("failed to initialize screen: %v", err)
	}
	s.Fini()

	out := tty.Output()
	g1 := strings.Index(out, "\x1b)0")
	if g1 < 0 {
		t.Fatalf("G1 was not designated as DEC line drawing")
	}
	if !strings.HasPrefix(out[g1:], "\x1b)0\x0f") {
		t.Fatalf("Shift-In was not emitted after designating G1")
	}
}
