// Copyright 2026 The TCell Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package tests

import (
	"testing"

	"github.com/gdamore/tcell/v3/vt"
)

func TestMouse1006(t *testing.T) {
	term := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptColors(0))
	defer MustClose(t, term)

	MustStart(t, term)

	WriteF(t, term, "\x1b[?1006$p")
	result := ReadF(t, term)
	want := "\x1b[?1006;2$y"
	VerifyF(t, result == want, "wrong mode report: %q != %q", result, want)

	// turn on mouse reports
	WriteF(t, term, "\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h")

	// simple mouse click
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 2, Y: 3},
		Button:   vt.Button1,
		Down:     true,
		Motion:   false,
		Mod:      vt.ModNone,
	})
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 2, Y: 3},
		Button:   vt.Button1,
		Down:     false,
		Motion:   false,
		Mod:      vt.ModNone,
	})

	result = ReadF(t, term)
	want = "\x1b[<0;3;4M\x1b[<0;3;4m"
	VerifyF(t, result == want, "wrong mouse event: %q != %q", result, want)

	// modified drag (10x10 square)
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 2, Y: 3},
		Button:   vt.Button2,
		Down:     true,
		Motion:   false,
		Mod:      vt.ModLShift,
	})
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 12, Y: 13},
		Button:   vt.Button2,
		Down:     false,
		Motion:   true,
		Mod:      vt.ModRShift,
	})

	result = ReadF(t, term)
	want = "\x1b[<6;3;4M\x1b[<38;13;14m"
	VerifyF(t, result == want, "wrong mouse event: %q != %q", result, want)
}

func TestMouseX10(t *testing.T) {
	term := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptColors(0))
	defer MustClose(t, term)

	MustStart(t, term)

	WriteF(t, term, "\x1b[?9$p")
	result := ReadF(t, term)
	want := "\x1b[?9;2$y"
	VerifyF(t, result == want, "wrong mode report: %q != %q", result, want)

	// turn on mouse reports
	WriteF(t, term, "\x1b[?9h")

	// simple mouse click
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 2, Y: 3},
		Button:   vt.Button1,
		Down:     true,
		Motion:   false,
		Mod:      vt.ModNone,
	})
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 2, Y: 3},
		Button:   vt.Button1,
		Down:     false,
		Motion:   false,
		Mod:      vt.ModNone,
	})

	result = ReadF(t, term)
	want = "\x1b[M #$"
	VerifyF(t, result == want, "wrong mouse event: %q != %q", result, want)

	// button 3 mouse click
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 2, Y: 3},
		Button:   vt.Button3,
		Down:     true,
		Motion:   false,
		Mod:      vt.ModNone,
	})
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 2, Y: 3},
		Button:   vt.Button3,
		Down:     false,
		Motion:   false,
		Mod:      vt.ModNone,
	})

	result = ReadF(t, term)
	want = "\x1b[M!#$"
	VerifyF(t, result == want, "wrong mouse event: %q != %q", result, want)

	// modified drag (10x10 square) - we only see the start
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 2, Y: 3},
		Button:   vt.Button2,
		Down:     true,
		Motion:   false,
		Mod:      vt.ModLShift,
	})
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 12, Y: 13},
		Button:   vt.Button2,
		Down:     false,
		Motion:   true,
		Mod:      vt.ModLShift,
	})

	result = ReadF(t, term)
	want = "\x1b[M\"#$"
	VerifyF(t, result == want, "wrong mouse event: %q != %q", result, want)
}

// TestMouse1000 tests basic mouse mode (VT200, no tracking)
func TestMouse1000(t *testing.T) {
	term := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptColors(0))
	defer MustClose(t, term)

	MustStart(t, term)

	WriteF(t, term, "\x1b[?1000$p")
	result := ReadF(t, term)
	want := "\x1b[?1000;2$y"
	VerifyF(t, result == want, "wrong mode report: %q != %q", result, want)

	// turn on mouse reports
	WriteF(t, term, "\x1b[?1000h")

	// simple mouse click
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 2, Y: 3},
		Button:   vt.Button1,
		Down:     true,
		Motion:   false,
		Mod:      vt.ModNone,
	})
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 2, Y: 3},
		Button:   vt.Button1,
		Down:     false,
		Motion:   false,
		Mod:      vt.ModNone,
	})

	result = ReadF(t, term)
	want = "\x1b[M #$\x1b[M##$"
	VerifyF(t, result == want, "wrong mouse event: %q != %q", result, want)

	// modified drag (10x10 square) - we only see the start
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 2, Y: 3},
		Button:   vt.Button2,
		Down:     true,
		Motion:   false,
		Mod:      vt.ModLShift,
	})
	term.MouseEvent(vt.MouseEvent{ // should be suppressed
		Position: Coord{X: 11, Y: 12},
		Button:   vt.NoButton,
		Down:     false,
		Motion:   true,
		Mod:      vt.ModLShift,
	})
	term.MouseEvent(vt.MouseEvent{
		Position: Coord{X: 12, Y: 13},
		Button:   vt.Button2,
		Down:     false,
		Motion:   true,
		Mod:      vt.ModRShift,
	})

	result = ReadF(t, term)
	want = "\x1b[M&#$\x1b[M'-."
	VerifyF(t, result == want, "wrong mouse event: %q != %q", result, want)
}

// The SGR encoder's table was only half exercised: Button1 and Button2 were
// pinned, and every other arm of the switch (Button3, the wheel directions,
// Button4 through Button7, and the default for anything higher) was never run.
// The modifier additions for alt and ctrl were never run either. A wrong value
// in any of those arms still sends a well-formed report, so nothing downstream
// fails loudly; the app just sees the wrong button. The numbers below are the
// xterm button codes, and the test exists so a change to one has to be a
// deliberate one.
func TestMouseButtonsSGR(t *testing.T) {
	term := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptColors(0))
	defer MustClose(t, term)

	MustStart(t, term)

	// buttons, drag and motion reporting, in SGR form
	WriteF(t, term, "\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h")

	tests := []struct {
		name string
		ev   vt.MouseEvent
		want string
	}{
		{"button3", vt.MouseEvent{Button: vt.Button3, Down: true}, "\x1b[<1;3;4M"},
		{"wheel up", vt.MouseEvent{Button: vt.WheelUp, Down: true}, "\x1b[<64;3;4M"},
		{"wheel down", vt.MouseEvent{Button: vt.WheelDown, Down: true}, "\x1b[<65;3;4M"},
		{"wheel left", vt.MouseEvent{Button: vt.WheelLeft, Down: true}, "\x1b[<66;3;4M"},
		{"wheel right", vt.MouseEvent{Button: vt.WheelRight, Down: true}, "\x1b[<67;3;4M"},
		{"button4", vt.MouseEvent{Button: vt.Button4, Down: true}, "\x1b[<128;3;4M"},
		{"button5", vt.MouseEvent{Button: vt.Button5, Down: true}, "\x1b[<129;3;4M"},
		{"button6", vt.MouseEvent{Button: vt.Button6, Down: true}, "\x1b[<130;3;4M"},
		{"button7", vt.MouseEvent{Button: vt.Button7, Down: true}, "\x1b[<131;3;4M"},
		{"button8 falls back to no button", vt.MouseEvent{Button: vt.Button8, Down: true}, "\x1b[<3;3;4M"},
		{"ctrl and alt", vt.MouseEvent{Button: vt.Button1, Down: true, Mod: vt.ModLCtrl | vt.ModLAlt}, "\x1b[<24;3;4M"},
		{"shift ctrl and meta", vt.MouseEvent{Button: vt.Button1, Down: true, Mod: vt.ModLShift | vt.ModLCtrl | vt.ModLMeta}, "\x1b[<28;3;4M"},
		{"motion with no button", vt.MouseEvent{Button: vt.NoButton, Down: true, Motion: true}, "\x1b[<35;3;4M"},
	}

	for _, tc := range tests {
		tc.ev.Position = Coord{X: 2, Y: 3}
		term.MouseEvent(tc.ev)
		result := ReadF(t, term)
		VerifyF(t, result == tc.want, "%s: wrong report: %q != %q", tc.name, result, tc.want)
	}
}
