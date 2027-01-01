// Copyright 2025 The TCell Authors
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
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3/vt"
)

// A terminal that changes width while the screen is suspended comes back with
// a cell buffer sized for the transient width. The remembered width and height
// must follow it: otherwise a later resize back to the original size compares
// equal to the stale values, returns early, and leaves the last column outside
// the buffer, where it can neither be written nor drawn. See #1220.
func TestResumeKeepsCellBufferInStep(t *testing.T) {
	mt, s := NewMockScreen(t, vt.MockOptSize{X: 101, Y: 54})
	defer s.Fini()

	s.Show()

	if err := s.Suspend(); err != nil {
		t.Fatalf("failed to suspend screen: %v", err)
	}
	mt.SetSize(vt.Coord{X: 100, Y: 54})
	if err := s.Resume(); err != nil {
		t.Fatalf("failed to resume screen: %v", err)
	}

	mt.SetSize(vt.Coord{X: 101, Y: 54})
	s.Show()

	if w, h := s.Size(); w != 101 || h != 54 {
		t.Fatalf("size = %dx%d, want 101x54", w, h)
	}

	s.SetContent(100, 53, 'Z', nil, StyleDefault)
	if got, _, _ := s.Get(100, 53); got != "Z" {
		t.Fatalf("bottom right cell = %q, want %q", got, "Z")
	}
}

// lateReadTty delays the start of every Read, and counts the reads that are
// in flight when the terminal is started.
type lateReadTty struct {
	vt.MockTerm
	reads   atomic.Int32
	overlap atomic.Int32
}

func (l *lateReadTty) Start() error {
	if l.reads.Load() != 0 {
		l.overlap.Add(1)
	}
	return l.MockTerm.Start()
}

func (l *lateReadTty) Read(b []byte) (int, error) {
	l.reads.Add(1)
	defer l.reads.Add(-1)
	time.Sleep(5 * time.Millisecond)
	return l.MockTerm.Read(b)
}

// Every read of inputLoop must be finished before Suspend returns, or it runs
// against the terminal being started again by Resume. See #1270.
func TestSuspendWaitsForPendingRead(t *testing.T) {
	tty := &lateReadTty{MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24})}
	s, err := NewTerminfoScreenFromTty(tty)
	if err != nil {
		t.Fatalf("failed to get terminal: %v", err)
	}
	if err = s.Init(); err != nil {
		t.Fatalf("failed to initialize screen: %v", err)
	}
	defer s.Fini()
	// Without an answer to wait for, Suspend stops inputLoop with a read pending.
	s.(*baseScreen).screenImpl.(*tScreen).answersPrimaryDA = false

	for range 20 {
		if err = s.Suspend(); err != nil {
			t.Fatalf("failed to suspend screen: %v", err)
		}
		if n := tty.reads.Load(); n != 0 {
			t.Fatalf("%d reads still pending after Suspend", n)
		}
		if err = s.Resume(); err != nil {
			t.Fatalf("failed to resume screen: %v", err)
		}
	}
	if n := tty.overlap.Load(); n != 0 {
		t.Errorf("%d reads still in flight when the terminal was restarted", n)
	}
}
