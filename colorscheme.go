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
	"time"

	"github.com/gdamore/tcell/v3/color"
)

// ColorScheme describes whether a terminal uses a dark or light color scheme.
type ColorScheme int

const (
	// ColorSchemeUnknown indicates the terminal did not report a color scheme.
	ColorSchemeUnknown ColorScheme = iota
	// ColorSchemeDark indicates a dark color scheme (DSR 997;1).
	ColorSchemeDark
	// ColorSchemeLight indicates a light color scheme (DSR 997;2).
	ColorSchemeLight
)

// String returns a human-readable name for the color scheme.
func (cs ColorScheme) String() string {
	switch cs {
	case ColorSchemeDark:
		return "dark"
	case ColorSchemeLight:
		return "light"
	default:
		return "unknown"
	}
}

// ColorSchemer is an optional interface that a Screen may implement to report
// the terminal's color scheme (dark or light, via DSR 996 / DEC mode 2031)
// and default foreground and background colors (via OSC 10 and OSC 11).
type ColorSchemer interface {
	// ColorScheme returns the terminal's reported color scheme, or
	// ColorSchemeUnknown if the terminal did not report one.
	ColorScheme() ColorScheme

	// DefaultColors returns the terminal's default foreground and background
	// colors if known. If either color is unknown, color.Default is returned
	// in its place.
	DefaultColors() (fg, bg color.Color)
}

// EventColorScheme is sent when the terminal reports a color scheme change
// (DEC private mode 2031 / DSR 997).
type EventColorScheme struct {
	EventTime

	// Scheme is the new color scheme (ColorSchemeDark or ColorSchemeLight).
	Scheme ColorScheme

	// Fg and Bg are the terminal's updated default foreground and background
	// colors, or color.Default if unknown.
	Fg color.Color
	Bg color.Color
}

// NewEventColorScheme returns a new EventColorScheme.
func NewEventColorScheme(scheme ColorScheme, fg, bg color.Color) *EventColorScheme {
	ev := &EventColorScheme{
		Scheme: scheme,
		Fg:     fg,
		Bg:     bg,
	}
	ev.SetEventNow()
	return ev
}

const defaultColorSchemeQueryTimeout = time.Second

type colorSchemeQuery struct {
	gen    uint64
	seq    uint64
	needFg bool
	needBg bool
}

type colorSchemeSent struct {
	gen uint64
	seq uint64
}

// colorSchemeTracker tracks startup and mid-session color scheme and OSC 10/11
// updates from the single filterEvents goroutine.
type colorSchemeTracker struct {
	screen      *tScreen
	haveFg      bool
	haveBg      bool
	pending     ColorScheme
	queryGen    uint64
	querySeq    uint64
	waitFg      bool
	waitBg      bool
	dirty       bool
	resumeProbe bool
	fg          color.Color
	bg          color.Color
	timer       *time.Timer
	timeout     <-chan time.Time
}

func (c *colorSchemeTracker) stop() {
	if c.timer == nil {
		return
	}
	if !c.timer.Stop() {
		select {
		case <-c.timer.C:
		default:
		}
	}
	c.timer = nil
	c.timeout = nil
}

func (c *colorSchemeTracker) reset() {
	c.stop()
	c.pending = ColorSchemeUnknown
	c.queryGen = 0
	c.waitFg, c.waitBg = false, false
	c.dirty = false
	c.resumeProbe = false
}

func (c *colorSchemeTracker) emit(scheme ColorScheme, fg, bg color.Color) {
	c.reset()
	c.screen.colorScheme.Store(int32(scheme))
	c.screen.fgColor.Store(uint32(fg))
	c.screen.bgColor.Store(uint32(bg))
	select {
	case c.screen.eventQ <- NewEventColorScheme(scheme, fg, bg):
	case <-c.screen.quit:
	}
}

func (c *colorSchemeTracker) syncGen() (uint64, bool) {
	gen, engaged := c.screen.colorSchemeGen()
	if c.pending != ColorSchemeUnknown && (!engaged || c.queryGen != gen) {
		c.reset()
	}
	return gen, engaged
}

func (c *colorSchemeTracker) finishPending(scheme ColorScheme, fg, bg color.Color) {
	unchanged := c.resumeProbe &&
		scheme == ColorScheme(c.screen.colorScheme.Load()) &&
		fg == color.Color(c.screen.fgColor.Load()) &&
		bg == color.Color(c.screen.bgColor.Load())
	if unchanged {
		c.reset()
		return
	}
	c.emit(scheme, fg, bg)
}

func (c *colorSchemeTracker) startRequery(gen uint64, scheme ColorScheme, needFg, needBg, resumeProbe bool) {
	c.stop()
	c.querySeq++
	c.pending = scheme
	c.queryGen = gen
	c.waitFg = needFg
	c.waitBg = needBg
	c.dirty = false
	c.resumeProbe = resumeProbe
	c.fg = color.Default
	c.bg = color.Default
	// The response timeout is armed in onSent once the worker has written the
	// queries, so lock contention on t.Lock() cannot expire it early.
	c.screen.enqueueColorSchemeQuery(colorSchemeQuery{
		gen:    gen,
		seq:    c.querySeq,
		needFg: needFg,
		needBg: needBg,
	})
}

func (c *colorSchemeTracker) onSent(sent colorSchemeSent) {
	_, engaged := c.syncGen()
	if !engaged || c.pending == ColorSchemeUnknown || c.queryGen != sent.gen || c.querySeq != sent.seq || c.timer != nil {
		return
	}
	c.timer = time.NewTimer(c.screen.colorSchemeTimeout())
	c.timeout = c.timer.C
}

func (c *colorSchemeTracker) handleColor(code int, col color.Color) {
	gen, engaged := c.syncGen()
	initDone := c.screen.initDone.Load()
	if !initDone || c.pending == ColorSchemeUnknown {
		if initDone && !engaged {
			return
		}
		// Store directly instead of via initQ so a burst of color replies
		// cannot fill initQ and displace DA1. Keep the first reply per code,
		// including a delayed startup reply that arrives after initDone.
		switch code {
		case 10:
			if !c.haveFg {
				c.haveFg = true
				c.screen.fgColor.Store(uint32(col))
			}
		case 11:
			if !c.haveBg {
				c.haveBg = true
				c.screen.bgColor.Store(uint32(col))
			}
		}
		return
	}
	switch code {
	case 10:
		if c.waitFg {
			c.fg = col
			c.waitFg = false
		}
	case 11:
		if c.waitBg {
			c.bg = col
			c.waitBg = false
		}
	}
	if !c.waitFg && !c.waitBg {
		if c.dirty {
			// Scheme changed again while this query was in flight; issue one
			// follow-up query before emitting.
			c.startRequery(gen, c.pending, c.haveFg, c.haveBg, false)
		} else {
			c.finishPending(c.pending, c.fg, c.bg)
		}
	}
}

func (c *colorSchemeTracker) handleReport(scheme ColorScheme) {
	if !c.screen.initDone.Load() {
		c.screen.colorScheme.CompareAndSwap(int32(ColorSchemeUnknown), int32(scheme))
		return
	}
	gen, engaged := c.syncGen()
	if !engaged {
		return
	}
	resumeProbe := c.screen.csResumeProbe.Swap(false)
	if !c.haveFg && !c.haveBg {
		if resumeProbe && scheme == ColorScheme(c.screen.colorScheme.Load()) {
			return
		}
		c.emit(scheme, color.Default, color.Default)
		return
	}
	if c.pending != ColorSchemeUnknown {
		c.pending = scheme
		c.dirty = true
		c.resumeProbe = false
		return
	}
	c.startRequery(gen, scheme, c.haveFg, c.haveBg, resumeProbe)
}

func (c *colorSchemeTracker) onTimeout() {
	if c.pending == ColorSchemeUnknown {
		return
	}
	gen, engaged := c.syncGen()
	if !engaged || c.pending == ColorSchemeUnknown {
		return
	}
	if c.dirty {
		c.startRequery(gen, c.pending, c.haveFg, c.haveBg, false)
		return
	}
	c.finishPending(c.pending, c.fg, c.bg)
}
