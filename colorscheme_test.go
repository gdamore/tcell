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

package tcell

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3/color"
	"github.com/gdamore/tcell/v3/vt"
)

func initColorSchemeScreen(t *testing.T, term string, tty Tty, setup ...func(*tScreen)) Screen {
	t.Helper()
	t.Setenv("TERM", term)
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("TCELL_NEGOTIATE", "")

	s, err := NewTerminfoScreenFromTty(tty, OptAltScreen(false))
	if err != nil {
		t.Fatalf("NewTerminfoScreenFromTty: %v", err)
	}
	for _, fn := range setup {
		fn(s.(*baseScreen).screenImpl.(*tScreen))
	}
	if err := s.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	t.Cleanup(s.Fini)
	return s
}

func waitColorSchemeEvent(t *testing.T, s Screen) *EventColorScheme {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		select {
		case ev := <-s.EventQ():
			if cs, ok := ev.(*EventColorScheme); ok {
				return cs
			}
		case <-deadline:
			t.Fatal("timeout waiting for *EventColorScheme")
			return nil
		}
	}
}

func assertNoColorSchemeEvent(t *testing.T, s Screen, d time.Duration) {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case ev := <-s.EventQ():
			if cs, ok := ev.(*EventColorScheme); ok {
				t.Fatalf("unexpected *EventColorScheme: %+v", cs)
			}
		case <-deadline:
			return
		}
	}
}

func TestColorSchemeString(t *testing.T) {
	for _, tc := range []struct {
		cs   ColorScheme
		want string
	}{
		{ColorSchemeUnknown, "unknown"},
		{ColorSchemeDark, "dark"},
		{ColorSchemeLight, "light"},
		{ColorScheme(99), "unknown"},
	} {
		if got := tc.cs.String(); got != tc.want {
			t.Fatalf("ColorScheme(%d).String() = %q, want %q", tc.cs, got, tc.want)
		}
	}
}

func TestColorSchemeStartupAndUpdates(t *testing.T) {
	mt := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24})
	s := initColorSchemeScreen(t, "xterm-256color", mt)

	cs, ok := s.(ColorSchemer)
	if !ok {
		t.Fatalf("%T does not implement ColorSchemer", s)
	}
	if got := cs.ColorScheme(); got != ColorSchemeDark {
		t.Fatalf("initial ColorScheme() = %v, want %v", got, ColorSchemeDark)
	}
	wantInitFg := color.NewRGBColor(0xc0, 0xc0, 0xc0) // color.Silver
	wantInitBg := color.NewRGBColor(0x00, 0x00, 0x00) // color.Black
	if fg, bg := cs.DefaultColors(); fg != wantInitFg || bg != wantInitBg {
		t.Fatalf("initial DefaultColors() = (%v, %v), want (%v, %v)", fg, bg, wantInitFg, wantInitBg)
	}

	// Startup DSR 996 reply must be captured during Init, not posted to EventQ.
	assertNoColorSchemeEvent(t, s, 50*time.Millisecond)

	for _, step := range []struct {
		dark       bool
		wantScheme ColorScheme
		fg, bg     color.Color
	}{
		{false, ColorSchemeLight, color.NewRGBColor(0x1e, 0x1e, 0x2e), color.NewRGBColor(0xfd, 0xf6, 0xe3)},
		{true, ColorSchemeDark, color.NewRGBColor(0xe5, 0xe5, 0xe5), color.NewRGBColor(0x1e, 0x1e, 0x2e)},
	} {
		mt.SetColorScheme(step.dark, step.fg, step.bg)
		ev := waitColorSchemeEvent(t, s)
		if ev.Scheme != step.wantScheme || ev.Fg != step.fg || ev.Bg != step.bg {
			t.Fatalf("event = (%v, %v, %v), want (%v, %v, %v)", ev.Scheme, ev.Fg, ev.Bg, step.wantScheme, step.fg, step.bg)
		}
		if got := cs.ColorScheme(); got != step.wantScheme {
			t.Fatalf("ColorScheme() = %v, want %v", got, step.wantScheme)
		}
		if fg, bg := cs.DefaultColors(); fg != step.fg || bg != step.bg {
			t.Fatalf("DefaultColors() = (%v, %v), want (%v, %v)", fg, bg, step.fg, step.bg)
		}
	}
}

func TestColorSchemeSuspendResume(t *testing.T) {
	tty := &spyTty{MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24})}
	s := initColorSchemeScreen(t, "xterm-256color", tty)

	if !strings.Contains(tty.Output(), vt.PmColorSchemeReports.Enable()) {
		t.Fatalf("Init did not enable PmColorSchemeReports")
	}
	if err := s.Suspend(); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	if !strings.Contains(tty.Output(), vt.PmColorSchemeReports.Disable()) {
		t.Fatalf("Suspend did not disable PmColorSchemeReports")
	}

	// Changing scheme while suspended should not emit an event until Resume.
	lightFg := color.NewRGBColor(0x11, 0x11, 0x11)
	lightBg := color.NewRGBColor(0xee, 0xee, 0xee)
	tty.SetColorScheme(false, lightFg, lightBg)
	assertNoColorSchemeEvent(t, s, 50*time.Millisecond)

	if err := s.Resume(); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	ev := waitColorSchemeEvent(t, s)
	if ev.Scheme != ColorSchemeLight || ev.Fg != lightFg || ev.Bg != lightBg {
		t.Fatalf("resume refresh event = (%v, %v, %v), want (%v, %v, %v)", ev.Scheme, ev.Fg, ev.Bg, ColorSchemeLight, lightFg, lightBg)
	}
	cs := s.(ColorSchemer)
	if got := cs.ColorScheme(); got != ColorSchemeLight {
		t.Fatalf("ColorScheme() after resume = %v, want %v", got, ColorSchemeLight)
	}
	if fg, bg := cs.DefaultColors(); fg != lightFg || bg != lightBg {
		t.Fatalf("DefaultColors() after resume = (%v, %v), want (%v, %v)", fg, bg, lightFg, lightBg)
	}

	// Suspending and resuming without a theme change must not emit a duplicate event.
	if err := s.Suspend(); err != nil {
		t.Fatalf("second Suspend: %v", err)
	}
	if err := s.Resume(); err != nil {
		t.Fatalf("second Resume: %v", err)
	}
	assertNoColorSchemeEvent(t, s, 50*time.Millisecond)

	darkFg := color.NewRGBColor(0xdd, 0xdd, 0xdd)
	darkBg := color.NewRGBColor(0x22, 0x22, 0x22)
	tty.SetColorScheme(true, darkFg, darkBg)
	ev = waitColorSchemeEvent(t, s)
	if ev.Scheme != ColorSchemeDark || ev.Fg != darkFg || ev.Bg != darkBg {
		t.Fatalf("post-resume event = (%v, %v, %v), want (%v, %v, %v)", ev.Scheme, ev.Fg, ev.Bg, ColorSchemeDark, darkFg, darkBg)
	}
}

func TestColorSchemeUnsupportedAndNoOSC(t *testing.T) {
	tty := &spyTty{MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptNoColorScheme{})}
	s := initColorSchemeScreen(t, "xterm-256color", tty)

	cs := s.(ColorSchemer)
	if got := cs.ColorScheme(); got != ColorSchemeUnknown {
		t.Fatalf("ColorScheme() = %v, want %v", got, ColorSchemeUnknown)
	}
	if fg, bg := cs.DefaultColors(); fg != color.Default || bg != color.Default {
		t.Fatalf("DefaultColors() = (%v, %v), want (Default, Default)", fg, bg)
	}
	if strings.Contains(tty.Output(), vt.PmColorSchemeReports.Enable()) {
		t.Fatalf("unsupported terminal should not receive %q", vt.PmColorSchemeReports.Enable())
	}

	// If a terminal sends ?997 without supporting OSC 10/11, deliver immediately
	// with color.Default and without issuing OSC color queries.
	before := len(tty.Output())
	start := time.Now()
	tty.SendRaw([]byte("\x1b[?997;2n"))

	ev := waitColorSchemeEvent(t, s)
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("event without OSC colors took %v, expected immediate delivery", elapsed)
	}
	if ev.Scheme != ColorSchemeLight || ev.Fg != color.Default || ev.Bg != color.Default {
		t.Fatalf("event = (%v, %v, %v), want (light, Default, Default)", ev.Scheme, ev.Fg, ev.Bg)
	}
	after := tty.Output()[before:]
	if strings.Contains(after, queryFgColor) || strings.Contains(after, queryBgColor) {
		t.Fatalf("unexpected OSC color requery when startup had no OSC color support: %q", after)
	}
}

type scriptedColorTty struct {
	vt.MockTerm
	mu       sync.Mutex
	fgQueue  []string
	bgQueue  []string
	fgWrites int
	bgWrites int
	wroteCh  chan struct{}
}

func (t *scriptedColorTty) Write(b []byte) (int, error) {
	t.mu.Lock()
	var replies []string
	queried := false
	if bytes.Contains(b, []byte(queryFgColor)) {
		t.fgWrites++
		queried = true
		if len(t.fgQueue) > 0 {
			if r := t.fgQueue[0]; r != "" {
				replies = append(replies, r)
			}
			t.fgQueue = t.fgQueue[1:]
		}
	}
	if bytes.Contains(b, []byte(queryBgColor)) {
		t.bgWrites++
		queried = true
		if len(t.bgQueue) > 0 {
			if r := t.bgQueue[0]; r != "" {
				replies = append(replies, r)
			}
			t.bgQueue = t.bgQueue[1:]
		}
	}
	t.mu.Unlock()
	if queried && t.wroteCh != nil {
		select {
		case t.wroteCh <- struct{}{}:
		default:
		}
	}
	for _, r := range replies {
		t.SendRaw([]byte(r))
	}
	return t.MockTerm.Write(b)
}

func (t *scriptedColorTty) waitWrites(tb *testing.T, wantFg, wantBg int) {
	tb.Helper()
	deadline := time.After(time.Second)
	for {
		t.mu.Lock()
		done := t.fgWrites >= wantFg && t.bgWrites >= wantBg
		t.mu.Unlock()
		if done {
			return
		}
		select {
		case <-t.wroteCh:
		case <-deadline:
			tb.Fatalf("timeout waiting for color queries (want fg>=%d, bg>=%d)", wantFg, wantBg)
		}
	}
}

func TestColorSchemeBackgroundOnlyRequery(t *testing.T) {
	tty := &scriptedColorTty{
		MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptNoColorScheme{}),
		bgQueue: []string{
			"\x1b]11;rgb:1010/1010/1010\x1b\\", // startup
			"\x1b]11;rgb:f0f0/f0f0/f0f0\x1b\\", // mid-session requery
		},
	}
	s := initColorSchemeScreen(t, "xterm-256color", tty)

	tty.mu.Lock()
	initFgWrites := tty.fgWrites
	tty.mu.Unlock()

	tty.SendRaw([]byte("\x1b[?997;2n"))
	ev := waitColorSchemeEvent(t, s)
	wantBg := color.NewRGBColor(0xf0, 0xf0, 0xf0)
	if ev.Scheme != ColorSchemeLight || ev.Fg != color.Default || ev.Bg != wantBg {
		t.Fatalf("event = (%v, %v, %v), want (light, Default, %v)", ev.Scheme, ev.Fg, ev.Bg, wantBg)
	}

	tty.mu.Lock()
	afterFgWrites := tty.fgWrites
	tty.mu.Unlock()
	if afterFgWrites != initFgWrites {
		t.Fatalf("expected no OSC 10 requery on bg-only terminal, got %d extra writes", afterFgWrites-initFgWrites)
	}
}

func TestColorSchemeRequeryTimeout(t *testing.T) {
	tty := &scriptedColorTty{
		MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptNoColorScheme{}),
		fgQueue:  []string{"\x1b]10;rgb:eeee/eeee/eeee\x1b\\"}, // startup only; mid-session unanswered
		bgQueue:  []string{"\x1b]11;rgb:1111/1111/1111\x1b\\"}, // startup only; mid-session unanswered
	}
	s := initColorSchemeScreen(t, "xterm-256color", tty, func(ts *tScreen) {
		ts.colorSchemeQueryTimeout = 30 * time.Millisecond
	})

	tty.SendRaw([]byte("\x1b[?997;2n"))
	ev := waitColorSchemeEvent(t, s)
	if ev.Scheme != ColorSchemeLight || ev.Fg != color.Default || ev.Bg != color.Default {
		t.Fatalf("timeout event = (%v, %v, %v), want (light, Default, Default)", ev.Scheme, ev.Fg, ev.Bg)
	}
	if fg, bg := s.(ColorSchemer).DefaultColors(); fg != color.Default || bg != color.Default {
		t.Fatalf("DefaultColors() after timeout = (%v, %v), want (Default, Default)", fg, bg)
	}
}

func TestColorSchemeRapidToggleCoalescing(t *testing.T) {
	// Startup answers OSC 10/11. Mid-session: query #1 returns stale light
	// colors; the follow-up query (triggered because a second ?997 arrived while
	// query #1 was in flight) returns the final dark colors.
	tty := &scriptedColorTty{
		MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptNoColorScheme{}),
		wroteCh:  make(chan struct{}, 8),
		fgQueue: []string{
			"\x1b]10;rgb:eeee/eeee/eeee\x1b\\",
			"", // answered manually below for query #1
			"\x1b]10;rgb:d0d0/d1d1/d2d2\x1b\\",
		},
		bgQueue: []string{
			"\x1b]11;rgb:1111/1111/1111\x1b\\",
			"", // answered manually below for query #1
			"\x1b]11;rgb:2020/2121/2222\x1b\\",
		},
	}
	s := initColorSchemeScreen(t, "xterm-256color", tty)

	tty.SendRaw([]byte("\x1b[?997;2n"))
	tty.waitWrites(t, 2, 2)

	tty.SendRaw([]byte(
		"\x1b[?997;1n" +
			"\x1b]10;rgb:0101/0202/0303\x1b\\" +
			"\x1b]11;rgb:f1f1/f2f2/f3f3\x1b\\",
	))

	ev := waitColorSchemeEvent(t, s)
	wantFg := color.NewRGBColor(0xd0, 0xd1, 0xd2)
	wantBg := color.NewRGBColor(0x20, 0x21, 0x22)
	if ev.Scheme != ColorSchemeDark || ev.Fg != wantFg || ev.Bg != wantBg {
		t.Fatalf("coalesced event = (%v, %v, %v), want (dark, %v, %v)", ev.Scheme, ev.Fg, ev.Bg, wantFg, wantBg)
	}
	assertNoColorSchemeEvent(t, s, 50*time.Millisecond)
}

func TestColorSchemeTimeoutRunsDirtyFollowUp(t *testing.T) {
	// Query #1 (light) receives only fg before a dark report arrives and bg
	// times out; timeout must run the dark follow-up query instead of emitting
	// dark with light's stale fg.
	tty := &scriptedColorTty{
		MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptNoColorScheme{}),
		wroteCh:  make(chan struct{}, 8),
		fgQueue: []string{
			"\x1b]10;rgb:eeee/eeee/eeee\x1b\\", // startup
			"\x1b]10;rgb:1111/1111/1111\x1b\\", // query #1 (light)
			"\x1b]10;rgb:dddd/dddd/dddd\x1b\\", // query #2 (dark follow-up)
		},
		bgQueue: []string{
			"\x1b]11;rgb:1010/1010/1010\x1b\\", // startup
			"",                                 // query #1 bg drops -> triggers timeout
			"\x1b]11;rgb:2222/2222/2222\x1b\\", // query #2 (dark follow-up)
		},
	}
	s := initColorSchemeScreen(t, "xterm-256color", tty, func(ts *tScreen) {
		ts.colorSchemeQueryTimeout = 40 * time.Millisecond
	})

	tty.SendRaw([]byte("\x1b[?997;2n"))
	tty.waitWrites(t, 2, 2)
	tty.SendRaw([]byte("\x1b[?997;1n"))

	ev := waitColorSchemeEvent(t, s)
	wantFg := color.NewRGBColor(0xdd, 0xdd, 0xdd)
	wantBg := color.NewRGBColor(0x22, 0x22, 0x22)
	if ev.Scheme != ColorSchemeDark || ev.Fg != wantFg || ev.Bg != wantBg {
		t.Fatalf("event = (%v, %v, %v), want (dark, %v, %v)", ev.Scheme, ev.Fg, ev.Bg, wantFg, wantBg)
	}
	assertNoColorSchemeEvent(t, s, 80*time.Millisecond)
}

func TestColorSchemeSuspendCancelsPendingRequery(t *testing.T) {
	tty := &scriptedColorTty{
		MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptNoColorScheme{}),
		wroteCh:  make(chan struct{}, 8),
		fgQueue:  []string{"\x1b]10;rgb:eeee/eeee/eeee\x1b\\"},
		bgQueue:  []string{"\x1b]11;rgb:1111/1111/1111\x1b\\"},
	}
	s := initColorSchemeScreen(t, "xterm-256color", tty, func(ts *tScreen) {
		ts.colorSchemeQueryTimeout = 40 * time.Millisecond
	})

	tty.SendRaw([]byte("\x1b[?997;2n"))
	tty.waitWrites(t, 2, 2)

	if err := s.Suspend(); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	assertNoColorSchemeEvent(t, s, 100*time.Millisecond)

	wantFg := color.NewRGBColor(0xee, 0xee, 0xee)
	wantBg := color.NewRGBColor(0x11, 0x11, 0x11)
	if fg, bg := s.(ColorSchemer).DefaultColors(); fg != wantFg || bg != wantBg {
		t.Fatalf("DefaultColors() after suspended timeout = (%v, %v), want (%v, %v)", fg, bg, wantFg, wantBg)
	}
}

func TestColorSchemeDelayedStartupColors(t *testing.T) {
	tty := &scriptedColorTty{
		MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptNoColorScheme{}),
		fgQueue: []string{
			"",                                 // startup delayed
			"\x1b]10;rgb:1212/3434/5656\x1b\\", // mid-session requery
		},
		bgQueue: []string{
			"",                                 // startup delayed
			"\x1b]11;rgb:f0f0/e0e0/d0d0\x1b\\", // mid-session requery
		},
	}
	s := initColorSchemeScreen(t, "xterm-256color", tty)

	cs := s.(ColorSchemer)
	if fg, bg := cs.DefaultColors(); fg != color.Default || bg != color.Default {
		t.Fatalf("initial DefaultColors() = (%v, %v), want (Default, Default)", fg, bg)
	}

	// Delayed startup replies arrive after Init completed.
	tty.SendRaw([]byte("\x1b]10;rgb:aaaa/bbbb/cccc\x1b\\\x1b]11;rgb:0101/0202/0303\x1b\\a"))
	deadline := time.After(time.Second)
	for {
		select {
		case ev := <-s.EventQ():
			if kev, ok := ev.(*EventKey); ok && kev.Str() == "a" {
				goto checkedDelayed
			}
		case <-deadline:
			t.Fatal("timeout waiting for sentinel key after delayed startup colors")
		}
	}
checkedDelayed:
	wantInitFg := color.NewRGBColor(0xaa, 0xbb, 0xcc)
	wantInitBg := color.NewRGBColor(0x01, 0x02, 0x03)
	if fg, bg := cs.DefaultColors(); fg != wantInitFg || bg != wantInitBg {
		t.Fatalf("delayed DefaultColors() = (%v, %v), want (%v, %v)", fg, bg, wantInitFg, wantInitBg)
	}

	// A subsequent scheme report should now requery OSC 10/11.
	tty.SendRaw([]byte("\x1b[?997;2n"))
	ev := waitColorSchemeEvent(t, s)
	wantFg := color.NewRGBColor(0x12, 0x34, 0x56)
	wantBg := color.NewRGBColor(0xf0, 0xe0, 0xd0)
	if ev.Scheme != ColorSchemeLight || ev.Fg != wantFg || ev.Bg != wantBg {
		t.Fatalf("event = (%v, %v, %v), want (light, %v, %v)", ev.Scheme, ev.Fg, ev.Bg, wantFg, wantBg)
	}
}

func TestColorSchemeRequeryNoDeadlockWithScreenLock(t *testing.T) {
	tty := &scriptedColorTty{
		MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptNoColorScheme{}),
		fgQueue: []string{
			"\x1b]10;rgb:eeee/eeee/eeee\x1b\\",
			"\x1b]10;rgb:1111/1111/1111\x1b\\",
		},
		bgQueue: []string{
			"\x1b]11;rgb:1111/1111/1111\x1b\\",
			"\x1b]11;rgb:eeee/eeee/eeee\x1b\\",
		},
	}
	var ts *tScreen
	s := initColorSchemeScreen(t, "xterm-256color", tty, func(screen *tScreen) {
		ts = screen
	})

	// Drain EventQ so only a blocked filterEvents goroutine could back up inQ.
	const burstKeys = 200
	keysSeen := make(chan struct{})
	csEvCh := make(chan *EventColorScheme, 1)
	stopDrain := make(chan struct{})
	defer close(stopDrain)
	go func() {
		count := 0
		for {
			select {
			case ev, ok := <-s.EventQ():
				if !ok {
					return
				}
				switch ev := ev.(type) {
				case *EventKey:
					count++
					if count == burstKeys {
						close(keysSeen)
					}
				case *EventColorScheme:
					csEvCh <- ev
				}
			case <-stopDrain:
				return
			}
		}
	}()

	// Hold ts.Lock() while triggering a color scheme requery and filling inQ
	// beyond its buffer capacity, then acquire input.l (as EnableMouse does).
	ts.Lock()
	tty.SendRaw([]byte("\x1b[?997;2n" + strings.Repeat("a", burstKeys)))
	select {
	case <-keysSeen:
	case <-time.After(time.Second):
		ts.Unlock()
		t.Fatal("filterEvents blocked while screen lock was held")
	}
	ts.input.SetPixelMouse(true)
	ts.Unlock()

	select {
	case ev := <-csEvCh:
		wantFg := color.NewRGBColor(0x11, 0x11, 0x11)
		wantBg := color.NewRGBColor(0xee, 0xee, 0xee)
		if ev.Scheme != ColorSchemeLight || ev.Fg != wantFg || ev.Bg != wantBg {
			t.Fatalf("event = (%v, %v, %v), want (light, %v, %v)", ev.Scheme, ev.Fg, ev.Bg, wantFg, wantBg)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for color scheme event after releasing screen lock")
	}
}

func TestColorSchemeTimeoutWaitsForSend(t *testing.T) {
	tty := &scriptedColorTty{
		MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptNoColorScheme{}),
		fgQueue: []string{
			"\x1b]10;rgb:eeee/eeee/eeee\x1b\\",
			"\x1b]10;rgb:1111/1111/1111\x1b\\",
		},
		bgQueue: []string{
			"\x1b]11;rgb:1111/1111/1111\x1b\\",
			"\x1b]11;rgb:eeee/eeee/eeee\x1b\\",
		},
	}
	var ts *tScreen
	s := initColorSchemeScreen(t, "xterm-256color", tty, func(screen *tScreen) {
		ts = screen
		ts.colorSchemeQueryTimeout = 30 * time.Millisecond
	})

	// Hold ts.Lock() longer than colorSchemeQueryTimeout so the worker cannot
	// write the OSC 10/11 queries yet. The timeout must not fire before send.
	func() {
		ts.Lock()
		defer ts.Unlock()
		tty.SendRaw([]byte("\x1b[?997;2n"))
		assertNoColorSchemeEvent(t, s, 60*time.Millisecond)
	}()

	ev := waitColorSchemeEvent(t, s)
	wantFg := color.NewRGBColor(0x11, 0x11, 0x11)
	wantBg := color.NewRGBColor(0xee, 0xee, 0xee)
	if ev.Scheme != ColorSchemeLight || ev.Fg != wantFg || ev.Bg != wantBg {
		t.Fatalf("event = (%v, %v, %v), want (light, %v, %v)", ev.Scheme, ev.Fg, ev.Bg, wantFg, wantBg)
	}
}

func TestColorSchemeMalformedReports(t *testing.T) {
	mt := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}, vt.MockOptNoColorScheme{})
	s := initColorSchemeScreen(t, "xterm-256color", mt)

	mt.SendRaw([]byte("\x1b[?997;1;3n\x1b[?997;1:3n\x1b[?997;7n\x1b[?997;1$n\x1b[?997;2n"))
	ev := waitColorSchemeEvent(t, s)
	if ev.Scheme != ColorSchemeLight {
		t.Fatalf("got scheme %v after malformed reports, want %v", ev.Scheme, ColorSchemeLight)
	}
	assertNoColorSchemeEvent(t, s, 50*time.Millisecond)
}

func TestColorSchemeLegacyTerminalSkipped(t *testing.T) {
	tty := &spyTty{MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24})}
	initColorSchemeScreen(t, "vt100", tty)

	out := tty.Output()
	for _, seq := range []string{vt.PmColorSchemeReports.Query(), queryColorScheme, vt.PmColorSchemeReports.Enable()} {
		if strings.Contains(out, seq) {
			t.Fatalf("legacy terminal received %q", seq)
		}
	}
}
