package test_test

import (
	"fmt"
	"testing"

	"github.com/bilus/bennu/test"
)

// failure keeps the message of a failed assertion in place of ending the test.
type failure struct {
	testing.TB

	message string
}

func (f *failure) Fatalf(format string, args ...any) { f.message = fmt.Sprintf(format, args...) }

func TestAssertEventuallyWaitsForTheConditionAndNamesWhatNeverCame(t *testing.T) {
	t.Parallel()
	polls := 0
	passed := &failure{TB: t, message: ""}
	test.AssertEventually(passed, func() bool { polls++; return polls == 3 }, "the third poll")
	if passed.message != "" || polls != 3 {
		t.Fatalf("after %d polls the assertion failed with %q; want no failure after 3", polls, passed.message)
	}
	cases := map[string][]any{
		"timed out waiting for the condition": nil,
		"timed out waiting for reply 2":       {"reply %d", 2},
	}
	for want, message := range cases {
		t.Run(want, func(t *testing.T) {
			t.Parallel()
			failed := &failure{TB: t, message: ""}
			test.AssertEventually(failed, func() bool { return false }, message...)
			if failed.message != want {
				t.Fatalf("the failure reads %q; want %q", failed.message, want)
			}
		})
	}
}
