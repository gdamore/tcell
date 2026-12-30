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

// colorSchemeTracker tracks startup and mid-session color scheme and OSC 10/11
// updates from the single filterEvents goroutine.
type colorSchemeTracker struct {
	screen  *tScreen
	haveFg  bool
	haveBg  bool
	pending ColorScheme
	waitFg  bool
	waitBg  bool
	dirty   bool
	fg      color.Color
	bg      color.Color
	timer   *time.Timer
	timeout <-chan time.Time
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
	c.waitFg, c.waitBg = false, false
	c.dirty = false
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

func (c *colorSchemeTracker) startRequery(scheme ColorScheme, needFg, needBg bool) {
	if !c.screen.requeryDefaultColors(needFg, needBg) {
		c.reset()
		return
	}
	c.pending = scheme
	c.waitFg = needFg
	c.waitBg = needBg
	c.dirty = false
	c.fg = color.Default
	c.bg = color.Default
	c.stop()
	c.timer = time.NewTimer(c.screen.colorSchemeTimeout())
	c.timeout = c.timer.C
}

func (c *colorSchemeTracker) handleColor(code int, col color.Color) {
	if !c.screen.initDone.Load() {
		// Store directly instead of via initQ so a burst of color replies
		// cannot fill initQ and displace DA1. Keep the first reply per code.
		switch code {
		case 10:
			if c.screen.fgColor.CompareAndSwap(0, uint32(col)) {
				c.haveFg = true
			}
		case 11:
			if c.screen.bgColor.CompareAndSwap(0, uint32(col)) {
				c.haveBg = true
			}
		}
		return
	}
	if c.pending == ColorSchemeUnknown {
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
			c.startRequery(c.pending, c.haveFg, c.haveBg)
		} else {
			c.emit(c.pending, c.fg, c.bg)
		}
	}
}

func (c *colorSchemeTracker) handleReport(scheme ColorScheme) {
	if !c.screen.initDone.Load() {
		c.screen.colorScheme.CompareAndSwap(int32(ColorSchemeUnknown), int32(scheme))
		return
	}
	if !c.haveFg && !c.haveBg {
		c.emit(scheme, color.Default, color.Default)
		return
	}
	if c.pending != ColorSchemeUnknown {
		c.pending = scheme
		c.dirty = true
		return
	}
	c.startRequery(scheme, c.haveFg, c.haveBg)
}

func (c *colorSchemeTracker) onTimeout() {
	if c.pending != ColorSchemeUnknown {
		c.emit(c.pending, c.fg, c.bg)
	}
}
