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

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

func TestSetTitleStripsOSCControls(t *testing.T) {
	t.Parallel()
	mt := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24})
	scr, err := tcell.NewTerminfoScreenFromTty(mt)
	if err != nil {
		t.Fatalf("failed to get terminal: %v", err)
	}

	scr.SetTitle("good\x07title\x1b\\end")
	if err := scr.Init(); err != nil {
		t.Fatalf("failed to initialize screen: %v", err)
	}
	defer scr.Fini()

	if got := mt.GetTitle(); got != "goodtitle\\end" {
		t.Fatalf("title not sanitized: %q", got)
	}
}
