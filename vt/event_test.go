// Copyright 2026 The TCell Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use file except in compliance with the License.
// You may obtain a copy of the license at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package vt

import "testing"

// The Modifier predicates had no test at all: flipping any of their
// comparisons ("!= 0" to "== 0") left the whole vt suite green, which means a
// left and right modifier could have swapped meaning unnoticed.
func TestModifierPredicates(t *testing.T) {
	tests := []struct {
		name string
		mod  Modifier
		want map[string]bool
	}{
		{"none", ModNone, map[string]bool{}},
		{"left shift", ModLShift, map[string]bool{"shift": true, "capitals": true}},
		{"right shift", ModRShift, map[string]bool{"shift": true, "capitals": true}},
		{"left ctrl", ModLCtrl, map[string]bool{"ctrl": true}},
		{"right ctrl", ModRCtrl, map[string]bool{"ctrl": true}},
		{"left alt", ModLAlt, map[string]bool{"alt": true}},
		{"right alt", ModRAlt, map[string]bool{"alt": true}},
		{"left meta", ModLMeta, map[string]bool{"meta": true}},
		{"right meta", ModRMeta, map[string]bool{"meta": true}},
		{"left hyper", ModLHyper, map[string]bool{"hyper": true}},
		{"right hyper", ModRHyper, map[string]bool{"hyper": true}},
		{"num lock", ModNumLock, map[string]bool{"numlock": true}},
		{"caps lock", ModCapsLock, map[string]bool{"capslock": true, "capitals": true}},
		{"caps lock and shift", ModCapsLock | ModLShift, map[string]bool{
			"capslock": true, "shift": true, "capitals": false,
		}},
		{"ctrl and alt", ModLCtrl | ModRAlt, map[string]bool{
			"ctrl": true, "alt": true, "altgr": true,
		}},
		{"ctrl only", ModLCtrl, map[string]bool{"ctrl": true, "altgr": false}},
		{"shift and ctrl", ModLShift | ModLCtrl, map[string]bool{"shift": true, "ctrl": true, "capitals": true}},
	}
	predicates := []struct {
		key string
		got func(Modifier) bool
	}{
		{"shift", Modifier.IsShift},
		{"ctrl", Modifier.IsCtrl},
		{"alt", Modifier.IsAlt},
		{"meta", Modifier.IsMeta},
		{"hyper", Modifier.IsHyper},
		{"numlock", Modifier.IsNumLock},
		{"capslock", Modifier.IsCapsLock},
		{"capitals", Modifier.IsCapitals},
		{"altgr", Modifier.IsAltGr},
	}
	for _, tc := range tests {
		for _, p := range predicates {
			want := tc.want[p.key]
			if got := p.got(tc.mod); got != want {
				t.Errorf("%s: %s() = %v, want %v (mod %d)", tc.name, p.key, got, want, tc.mod)
			}
		}
	}
}

// A single bit must not leak between predicates: each one reads only its own
// modifiers.
func TestModifierPredicatesAreIndependent(t *testing.T) {
	bits := map[string]Modifier{
		"shift":    ModLShift,
		"ctrl":     ModLCtrl,
		"alt":      ModLAlt,
		"meta":     ModLMeta,
		"hyper":    ModLHyper,
		"numlock":  ModNumLock,
		"capslock": ModCapsLock,
	}
	for name, bit := range bits {
		m := bit
		others := 0
		for other, otherBit := range bits {
			if other == name {
				continue
			}
			switch other {
			case "shift":
				if m.IsShift() {
					others++
				}
			case "ctrl":
				if m.IsCtrl() {
					others++
				}
			case "alt":
				if m.IsAlt() {
					others++
				}
			case "meta":
				if m.IsMeta() {
					others++
				}
			case "hyper":
				if m.IsHyper() {
					others++
				}
			case "numlock":
				if m.IsNumLock() {
					others++
				}
			case "capslock":
				if m.IsCapsLock() {
					others++
				}
			}
			_ = otherBit
		}
		if others != 0 {
			t.Errorf("%s bit also reports %d other modifiers", name, others)
		}
	}
}
