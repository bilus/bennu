package test

import (
	"fmt"
	"testing"
	"time"
)

// AssertEventually fails the test unless cond turns true within 2 seconds.
// The optional message says what the test waits for; it takes arguments as Printf does.
func AssertEventually(tb testing.TB, cond func() bool, msgAndArgs ...any) {
	tb.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	what, args := "the condition", []any(nil)
	if len(msgAndArgs) > 0 {
		what, args = fmt.Sprint(msgAndArgs[0]), msgAndArgs[1:]
	}
	tb.Fatalf("timed out waiting for "+what, args...)
}
