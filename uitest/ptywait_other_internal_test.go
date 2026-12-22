//go:build !windows

package uitest

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"
)

// The program leaves a helper in its group, which holds the write end of a pipe: the pipe's end says the helper is
// gone. The test signals nothing. The helper ends by itself after 60 s, should nothing else end it.
//
// What it costs when this fails: what a program left outlives the run, or Close signals an id that is another's.
func TestWaitEndsWhatTheProgramLeftInItsGroup(t *testing.T) {
	t.Parallel()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	// The hangup is ignored, so that the program's exit does not end the helper by itself.
	cmd := exec.CommandContext(t.Context(), "sh", "-c", `trap '' HUP; sleep 60 </dev/null >/dev/null 2>&1 &`)
	cmd.ExtraFiles = []*os.File{w}
	p, err := StartPty(t.Context(), cmd, 60, 10, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if code := p.Wait(); code != 0 {
		t.Fatalf("Wait() = %d, want 0", code)
	}
	if err := r.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("the helper still holds the pipe after Wait: read error %v", err)
	}
	if p.group.id != 0 {
		t.Errorf("Wait left the group %d, want it forgotten", p.group.id)
	}
}

// The context ends a program while Wait watches for its exit. The program ends by itself after 60 s, with code 0.
func TestWaitReturnsWhenTheContextEnds(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p, err := StartPty(ctx, exec.CommandContext(ctx, "sleep", "60"), 60, 10, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	go cancel()
	if code := p.Wait(); code != -1 {
		t.Errorf("Wait() = %d, want -1", code)
	}
}
