package vt

import "testing"

func TestKeyboardLayoutComposition(t *testing.T) {
	l := &Layout{
		Maps: []ModifierMap{{Map: map[Key]rune{KeyA: 'a', KeyQ: DeadRune + 1}}},
		DeadKeys: map[rune]DeadKey{
			DeadRune + 1: {Next: map[rune]DeadKey{'a': {U: 'ä'}}},
		},
	}
	ks := &KeyboardState{}
	ks.SetLayout(l)

	if ev := ks.Pressed(KeyQ); ev.Utf != "" {
		t.Errorf("dead key press: Utf = %q, want empty", ev.Utf)
	}
	if ev := ks.Pressed(KeyA); ev.Utf != "ä" {
		t.Errorf("composed press: Utf = %q, want %q", ev.Utf, "ä")
	}
	if ev := ks.Pressed(KeyA); ev.Utf != "a" {
		t.Errorf("press after a composition: Utf = %q, want %q", ev.Utf, "a")
	}
}
