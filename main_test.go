package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestDebugOptionsWithoutPath proves the flag creates nothing when it is absent.
func TestDebugOptionsWithoutPath(t *testing.T) {
	options, closeLog, err := debugOptions("")
	if err != nil {
		t.Fatalf("debugOptions(\"\"): %v", err)
	}
	if len(options) != 0 {
		t.Errorf("got %d mail options without a path, want none", len(options))
	}

	closeLog() // must be safe to call with nothing open.
}

// TestDebugOptionsCreatesPrivateFile pins the mode: the log carries the account's
// mail traffic, so it must not be world-readable.
func TestDebugOptionsCreatesPrivateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chute.log")

	options, closeLog, err := debugOptions(path)
	if err != nil {
		t.Fatalf("debugOptions: %v", err)
	}
	defer closeLog()

	if len(options) != 1 {
		t.Fatalf("got %d mail options, want one writer", len(options))
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("mode = %o, want 600", perm)
	}
}

// TestDebugOptionsTruncates proves an earlier run's log cannot be read as this
// run's evidence: a stale MOVE line from yesterday would otherwise look like
// today's.
func TestDebugOptionsTruncates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chute.log")
	if err := os.WriteFile(path, []byte("A1 UID MOVE stale\r\n"), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}

	_, closeLog, err := debugOptions(path)
	if err != nil {
		t.Fatalf("debugOptions: %v", err)
	}
	closeLog()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(data) != 0 {
		t.Errorf("log still holds %q, want an empty file", data)
	}
}

// TestDebugOptionsReportsAnUnopenablePath proves a bad path fails loudly instead of
// silently running without the log the user asked for.
func TestDebugOptionsReportsAnUnopenablePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "chute.log")

	if _, _, err := debugOptions(path); err == nil {
		t.Fatal("debugOptions accepted a path under a directory that does not exist")
	}
}

// TestWheelOptionEnablesOnlyTheWheel pins the mouse request: wheel reporting is switched
// on and the full mouse modes are not, so the terminal keeps its own click-to-select and
// text selection and chute asks the mouse for nothing else.
func TestWheelOptionEnablesOnlyTheWheel(t *testing.T) {
	var out syncBuffer
	live := make(chan bool, 2)

	apply := wheelOption(&out, live)
	apply(nil)

	for _, want := range []string{"?1000h", "?1006h"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("wheel option wrote %q, want it to enable %s", out.String(), want)
		}
	}
	for _, unwanted := range []string{"?1002h", "?1003h"} {
		if strings.Contains(wheelMotion, unwanted) {
			t.Errorf("wheel motion %q also enables %s, which takes the terminal's selection", wheelMotion, unwanted)
		}
	}

	// A resize asks for reporting again, and the exit asks for it off. The pulse is a
	// goroutine writing to the same stream, so wait for each write to land.
	live <- true
	waitFor(t, &out, func(s string) bool { return strings.Count(s, wheelMotion) == 2 })

	live <- false
	waitFor(t, &out, func(s string) bool { return strings.Contains(s, wheelMotionOff) })
}

// syncBuffer is a bytes.Buffer that can be read while a goroutine writes to it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// waitFor polls a syncBuffer until it matches, so a test need not sleep a fixed time for a
// goroutine.
func waitFor(t *testing.T, buf *syncBuffer, match func(string) bool) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if match(buf.String()) {
			return
		}
		time.Sleep(time.Millisecond)
	}

	t.Fatalf("the pulse never wrote what the test waited for: %q", buf.String())
}
