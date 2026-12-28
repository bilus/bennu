package actorsys_test

import (
	"errors"
	"testing"

	"github.com/bilus/bennu/internal/actorsys"
)

func TestMessage_Reply_reachesWaitingSender(t *testing.T) {
	t.Parallel()
	failed := errors.New("failed")
	for name, read := range map[string]bool{"before the sender read the first": false, "after the sender read the first": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := actorsys.Message{Name: "Rename", Args: nil}.ExpectReply()
			m.Reply("first", failed)
			if read {
				if got := <-m.Result(); got.Value != "first" || !errors.Is(got.Err, failed) {
					t.Fatalf("result = %v, %v; want first, failed", got.Value, got.Err)
				}
			}
			defer func() {
				if recover() == nil {
					t.Fatal("a second reply did not panic")
				}
				if got, open := <-m.Result(); !read && (got.Value != "first" || !open) {
					t.Fatalf("after the refused second reply the result = %v, %v; want first", got.Value, open)
				}
			}()
			m.Reply("second", nil)
		})
	}
}

func TestMessage_Reply_panicsWithoutWaitingSender(t *testing.T) {
	t.Parallel()
	m := actorsys.Message{Name: "Rename", Args: nil}
	if m.ExpectsReply() {
		t.Fatal("a plain message expects a reply")
	}
	defer func() {
		want := "actorsys: Reply to Rename, whose sender expects no reply"
		if got := recover(); got != want {
			t.Fatalf("panic = %v, want %q", got, want)
		}
	}()
	m.Reply(nil, nil)
}
