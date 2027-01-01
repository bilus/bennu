package native_test

import (
	"bytes"
	"fmt"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/internal/message"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/test"
)

var hello = event.Join{View: "p", URL: "http://x/hello", ClientURL: "http://x/hello", Session: nil}

// ctxPage fails its render once its Ctx ends, as a component that checks ctx.Err() does.
type ctxPage struct{ page }

func (p *ctxPage) Render(lv livectx.Ctx, state any) (*tree.Tree, error) {
	if err := lv.Err(); err != nil {
		return nil, fmt.Errorf("ctxPage: %w", err)
	}
	return p.page.Render(lv, state)
}

// checkRejoin joins topic t with first, lets rejoin replace it, and fails on
// a crash in any reply, in the subscriber's OnDown message from t or in the log.
func checkRejoin(t *testing.T, first *ctxPage, rejoin func(*native.Conn[message.Reply])) {
	t.Helper()
	var logged bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logged)
	c := native.NewConn(native.NewActorSystem(), keepReply)
	defer c.Close()
	var replies []message.Reply
	drained := make(chan struct{})
	go func() {
		for r := range c.Replies() {
			replies = append(replies, r)
		}
		close(drained)
	}()
	subscriber := new(page)
	subscriber.infos = make(chan actorsys.Message, 4)
	c.Spawn(interpreter.New(subscriber), joinOf("m", "1", "1", hello))
	c.Spawn(interpreter.New(first), joinOf("t", "2", "2", hello), "m")
	rejoin(c)
	var ended actorsys.Message
	for deadline, found := time.After(2*time.Second), false; !found; {
		select {
		case ended = <-subscriber.infos:
			found = ended.Name == "OnDown"
		case <-deadline:
			t.Fatal("the subscriber got no OnDown message from t")
		}
	}
	c.Close() // ends the replies once every worker has stopped
	<-drained
	for _, r := range replies {
		for _, e := range r.Effects {
			if c, ok := e.(effect.Crash); ok {
				t.Errorf("a reply holds the crash %q", c.Report.Message)
			}
		}
	}
	if crash := crashReport(ended); crash != nil {
		t.Errorf("the subscriber got the crash %q", crash.Message)
	}
	if strings.Contains(logged.String(), "crashed") {
		t.Errorf("the log names a crash:\n%s", logged.String())
	}
}

// REQ(#10)
func TestARejoinDuringTheJoinEndsTheFirstProcessWithoutACrash(t *testing.T) {
	first := new(ctxPage)
	first.gate = make(chan struct{})
	checkRejoin(t, first, func(c *native.Conn[message.Reply]) {
		test.AssertEventually(t, func() bool { return first.inUse.Load() == 1 }, "the first mount")
		c.Spawn(interpreter.New(new(ctxPage)), joinOf("t", "3", "3", hello), "m")
		close(first.gate)
	})
}

// REQ(#10)
func TestARejoinDuringAnEventEndsTheFirstProcessWithoutACrash(t *testing.T) {
	first := new(ctxPage)
	first.wait, first.entered = true, make(chan struct{}, 1)
	checkRejoin(t, first, func(c *native.Conn[message.Reply]) {
		var click event.ClientEvent
		test.AssertEventually(t, func() bool { return first.mountCtx().Context != nil }, "the first render")
		c.Deliver(message.NewMessage("t", "2", "5", click))
		<-first.entered
		c.Spawn(interpreter.New(new(ctxPage)), joinOf("t", "3", "3", hello), "m")
	})
}
