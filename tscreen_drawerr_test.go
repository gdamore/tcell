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

package tcell_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

// errDrawWrite is the failure a broken terminal reports.
var errDrawWrite = errors.New("draw write failed")

// drawTty is a mock terminal whose writes can be made to fail.
type drawTty struct {
	vt.MockTerm
	mu   sync.Mutex
	fail bool
}

func (d *drawTty) setFail(fail bool) {
	d.mu.Lock()
	d.fail = fail
	d.mu.Unlock()
}

func (d *drawTty) Write(b []byte) (int, error) {
	d.mu.Lock()
	fail := d.fail
	d.mu.Unlock()
	if fail {
		return 0, errDrawWrite
	}
	return d.MockTerm.Write(b)
}

// drainErrors counts EventError values that arrive within a short window.
func drainErrors(scr tcell.Screen, wait time.Duration) []error {
	var errs []error
	deadline := time.After(wait)
	for {
		select {
		case ev := <-scr.EventQ():
			if e, ok := ev.(*tcell.EventError); ok {
				errs = append(errs, e)
			}
		case <-deadline:
			return errs
		}
	}
}

// A terminal that cannot be written to must report the failure once per frame,
// not once per cell and not silently.
func TestDrawReportsWriteErrorsOncePerFrame(t *testing.T) {
	tty := &drawTty{MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 20, Y: 5}, vt.MockOptColors(8))}
	scr, err := tcell.NewTerminfoScreenFromTty(tty, tcell.OptColors(8), tcell.OptTerm("ansi"))
	if err != nil {
		t.Fatalf("screen: %v", err)
	}
	if err := scr.Init(); err != nil {
		t.Fatalf("init: %v", err)
	}
	defer scr.Fini()

	tty.setFail(true)
	scr.SetContent(0, 0, 'x', nil, tcell.StyleDefault)
	scr.SetContent(1, 0, 'y', nil, tcell.StyleDefault)
	scr.Show()
	if got := drainErrors(scr, 200*time.Millisecond); len(got) != 1 {
		t.Fatalf("first Show with a failing write reported %d errors, want 1 (%v)", len(got), got)
	} else if !errors.Is(got[0], errDrawWrite) {
		t.Fatalf("reported error = %v, want %v", got[0], errDrawWrite)
	}

	// A second broken frame reports exactly one more.
	scr.SetContent(2, 0, 'z', nil, tcell.StyleDefault)
	scr.Show()
	if got := drainErrors(scr, 200*time.Millisecond); len(got) != 1 {
		t.Fatalf("second Show with a failing write reported %d errors, want 1", len(got))
	}

	// Once the terminal works again nothing is reported.
	tty.setFail(false)
	scr.SetContent(3, 0, 'w', nil, tcell.StyleDefault)
	scr.Show()
	if got := drainErrors(scr, 200*time.Millisecond); len(got) != 0 {
		t.Fatalf("healthy Show reported %d errors, want 0 (%v)", len(got), got)
	}

	// And a later failure is reported again, so the state re-arms.
	tty.setFail(true)
	scr.SetContent(4, 0, 'v', nil, tcell.StyleDefault)
	scr.Show()
	if got := drainErrors(scr, 200*time.Millisecond); len(got) != 1 {
		t.Fatalf("re-armed Show reported %d errors, want 1", len(got))
	}
}
