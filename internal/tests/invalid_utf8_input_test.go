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
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

func TestInvalidUTF8Input(t *testing.T) {
	t.Parallel()
	mt := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24})
	s, err := tcell.NewTerminfoScreenFromTty(mt, tcell.OptCharset("UTF-8"))
	if err != nil {
		t.Fatalf("failed to get mock screen: %v", err)
	}
	if err := s.Init(); err != nil {
		t.Fatalf("failed to initialize: %v", err)
	}

	for _, step := range []struct{ input, want string }{
		{"caf\xe9 ", "caf "},       // a Latin-1 byte
		{"\xe2\x82x\xe2\x82", "x"}, // a rune without its last byte, then the start of a rune
		{"\xac", "€"},              // the rest of that rune, sent after x has arrived
	} {
		mt.SendRaw([]byte(step.input))
		for got := ""; got != step.want; {
			select {
			case ev := <-s.EventQ():
				if key, ok := ev.(*tcell.EventKey); ok {
					got += key.Str()
				}
			case <-time.After(time.Second):
				t.Fatalf("input %q: got %q, want %q", step.input, got, step.want)
			}
		}
	}
	s.Fini()
}
