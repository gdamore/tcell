package tests

import (
	"bytes"
	"runtime"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

func NewMockScreen(t *testing.T, opts ...vt.MockOpt) (vt.MockTerm, tcell.Screen) {
	t.Helper()
	if runtime.GOOS == "js" {
		t.Skip("not supported on webasm")
		return nil, nil
	}
	mt := vt.NewMockTerm(opts...)
	scr, err := tcell.NewTerminfoScreenFromTty(mt)
	if err != nil {
		t.Fatalf("failed to get terminal: %v", err)
		return nil, nil
	}
	if err = scr.Init(); err != nil {
		t.Fatalf("failed to initialize screen: %v", err)
		return nil, nil
	}
	return mt, scr
}

// SpyTty is like a tty, but it allows inspection of the
// byte stream (output only) for test cases.
type SpyTty struct {
	vt.MockTerm
	writes bytes.Buffer
}

func (t *SpyTty) Write(b []byte) (int, error) {
	_, _ = t.writes.Write(b)
	return t.MockTerm.Write(b)
}

func (t *SpyTty) Output() string {
	return t.writes.String()
}
