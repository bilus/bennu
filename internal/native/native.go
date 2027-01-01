// Code generated from BOOK.org by make tangle. DO NOT EDIT.

// Package native runs an interpreter goroutine for each process and
// collects their replies in a shared outbox.
package native

import (
	"context"
	"log"
	"reflect"
	"slices"
	"sync"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/mailbox"
	"github.com/bilus/bennu/internal/message"
	"github.com/bilus/bennu/internal/safe"
)

// outboxSize bounds the replies waiting for the connection to write them.
const outboxSize = 64

// EncodeFn converts a reply to the outbox type, such as encoded frames.
// Workers call it under recovery so failures belong to the replying process.
type EncodeFn[T any] func(message.Reply) (T, error)

// NewConn creates an empty connection ready to spawn processes. Its workers
// call encode before queuing replies, keeping encoding failures per process.
func NewConn[T any](actors *ActorSystem, encode EncodeFn[T]) *Conn[T] {
	return &Conn[T]{
		actors:  actors,
		encode:  encode,
		replies: make(chan T, outboxSize),
		done:    make(chan struct{}),
		topics:  map[string]*topicWorker{},
	}
}

// Conn manages the processes attached to a client connection and their
// shared reply channel.
type Conn[T any] struct {
	actors  *ActorSystem // holds the topics of this connection's processes; may be nil
	encode  EncodeFn[T]
	replies chan T
	done    chan struct{} // closed by Close
	closing sync.Once
	workers sync.WaitGroup

	mu     sync.Mutex
	topics map[string]*topicWorker
	closed bool //exhaustruct:optional // set by Close; Spawn then starts nothing
}

// Replies returns the shared channel of process replies after encoding.
func (c *Conn[T]) Replies() <-chan T { return c.replies }

// Spawn starts an interpreter for the join's topic and delivers join as its
// first message. The monitor topics receive a Down event when the process ends.
// With [WithPageEvents], a monitor also gets the events of the process.
// After Close it starts nothing.
func (c *Conn[T]) Spawn(interp *interpreter.Interpreter, join message.JoinMessage, monitors ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	w := c.startTopic(interp, join, monitors)
	join.Event.Self = w.self
	// rejoin replaces the crashed or stale process
	c.deleteTopic(join.Topic)
	c.topics[join.Topic] = w
	// NOTE: The monitors of w subscribe before w's join, so they get its first event too.
	for _, other := range c.topics {
		if slices.Contains(w.monitors, other.topic) {
			c.subscribeMonitor(other, w)
		}
	}
	w.mbox.Put(join.Any())
	// NOTE: w subscribes to the pages after its own join, since an event before it finds no state.
	for _, other := range c.topics {
		if slices.Contains(other.monitors, w.topic) {
			c.subscribeMonitor(w, other)
		}
	}
}

// subscribeMonitor subscribes monitor to the events of page, and logs an error of the bus.
func (c *Conn[T]) subscribeMonitor(monitor, page *topicWorker) {
	if c.actors == nil || !c.actors.pageEvents {
		return
	}
	if err := c.actors.Subscribe(eventlog.NewPageTopic(page.self), monitor.self); err != nil {
		log.Printf("native: %s gets no events of %s: %v", monitor.topic, page.topic, err)
	}
}

// Deliver queues m for its topic's process without waiting.
// It returns false and drops m when the topic has no running process.
func (c *Conn[T]) Deliver(m message.AnyMessage) bool {
	if w, ok := c.worker(m.Topic); ok {
		return w.mbox.Put(m)
	}
	return false
}

// CloseSession discards topic's process, if any.
func (c *Conn[T]) CloseSession(topic string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deleteTopic(topic)
}

// Close discards every process of this connection and ends the replies.
// Closing twice is harmless.
func (c *Conn[T]) Close() {
	c.closing.Do(func() {
		c.mu.Lock()
		c.closed = true
		for t := range c.topics {
			c.deleteTopic(t)
		}
		c.mu.Unlock()
		close(c.done)
		c.workers.Wait()
		close(c.replies)
	})
}

// topicWorker holds a topic's interpreter, mailbox and lifecycle channels.
type topicWorker struct {
	interp  *interpreter.Interpreter
	topic   string
	joinRef string                               // join reference used for server events to this process
	mbox    *mailbox.Mailbox[message.AnyMessage] // deleteTopic closes it to stop the worker
	// monitors lists the topics to notify when this process ends.
	monitors []string
	// self is the view's PID in the actor system; zero without one.
	self actorsys.PID //exhaustruct:optional
	// ended closes when the worker handles no further message, so a waiting call or monitor returns.
	ended  chan struct{}
	ending sync.Once //exhaustruct:optional
}

// startTopic starts the join's worker through safe.Go.
func (c *Conn[T]) startTopic(interp *interpreter.Interpreter, join message.JoinMessage, monitors []string) *topicWorker {
	w := &topicWorker{
		interp:   interp,
		topic:    join.Topic,
		joinRef:  join.JoinRef,
		mbox:     mailbox.New[message.AnyMessage](),
		monitors: monitors,
		ended:    make(chan struct{}),
	}
	if c.actors != nil {
		w.self = c.actors.RegisterView(w)
	}
	c.workers.Add(1)
	safe.Go(func() error { return c.run(w) })
	return w
}

// run closes the interpreter and notifies monitors when the worker ends.
// It turns loop panics, including encoder panics, and encoding errors into
// internal crashes of this process so other processes can keep running.
func (c *Conn[T]) run(w *topicWorker) error {
	defer c.workers.Done()
	var crash *effect.CrashReport
	err := safe.Run(func() error {
		defer w.interp.Close()
		var err error
		crash, err = c.loop(w)
		return err
	})
	w.end()
	// NOTE: The actor system drops the view before crashed and down, which can wait for other processes.
	if c.actors != nil {
		c.actors.UnregisterView(w.self)
	}
	if err != nil {
		crash = c.crashed(w, err)
	}
	c.down(w, crash)
	return err
}

// loop handles messages and encodes replies until the worker stops, a reply
// is refused or fails to encode, or the process ends. It returns any crash
// report and encoding error to run, with nil for each absent result.
func (c *Conn[T]) loop(w *topicWorker) (*effect.CrashReport, error) {
	for {
		m, ok := w.mbox.Take(nil)
		if !ok {
			return nil, nil
		}
		effects, ended := w.interp.Handle(m.Event)
		if ended {
			// NOTE: Before the reply, which can wait for room in the outbox.
			w.end()
		}
		effects, casts := splitCasts(effects, w.monitors)
		if len(effects) > 0 {
			queued, err := c.reply(m.Reply(effects))
			if err != nil || !queued {
				return nil, err
			}
		}
		c.route(w.topic, casts)
		if ended {
			return crashOf(effects), nil
		}
	}
}

// crashed logs a worker panic or encoding failure and replies with an
// internal crash on the worker's topic. It also returns the report for
// down to deliver to monitors, so they can inspect the failure.
func (c *Conn[T]) crashed(w *topicWorker, err error) *effect.CrashReport {
	log.Printf("native: %s crashed: %v", w.topic, err)
	crash := interpreter.NewInternalCrash(err)
	// After Close the outbox refuses this reply, and nobody reads it.
	if _, err := c.reply(message.NewReply(w.topic, w.joinRef, "", []effect.Effect{crash})); err != nil {
		log.Printf("native: %s: the crash reply failed to encode: %v", w.topic, err)
	}
	return &crash.Report
}

// splitCasts takes the Casts out of effects, with a Cast of a Warnings
// payload to each monitor for a Warn effect, and returns the reply's effects.
func splitCasts(effects []effect.Effect, monitors []string) (rest []effect.Effect, casts []effect.Cast) {
	for _, e := range effects {
		switch e := e.(type) {
		case effect.Cast:
			casts = append(casts, e)
		case effect.Warn:
			for _, to := range monitors {
				casts = append(casts, effect.NewCast(to, event.NewWarnings(e.List)))
			}
		default:
			rest = append(rest, e)
		}
	}
	return rest, casts
}

// route sends each Cast as a server event identifying its source topic.
// It discards Casts whose destination has no registered worker.
func (c *Conn[T]) route(from string, casts []effect.Cast) {
	for _, cast := range casts {
		if w, ok := c.worker(cast.To); ok {
			w.mbox.Put(w.serverEvent(from, cast.Payload))
		}
	}
}

// down sends termination notices and an optional crash report to monitors.
func (c *Conn[T]) down(w *topicWorker, crash *effect.CrashReport) {
	for _, topic := range w.monitors {
		if mon, ok := c.worker(topic); ok {
			mon.mbox.Put(mon.serverEvent(w.topic, event.NewDown(crash)))
		}
	}
}

// crashOf returns the first Crash report in effects, or nil if none exists.
func crashOf(effects []effect.Effect) *effect.CrashReport {
	for _, e := range effects {
		if c, ok := e.(effect.Crash); ok {
			return &c.Report
		}
	}
	return nil
}

// end marks the worker as ended and drops its waiting messages; later calls change nothing.
func (w *topicWorker) end() {
	w.mbox.Close()
	w.ending.Do(func() { close(w.ended) })
}

// serverEvent wraps a payload for this worker with the sender's topic.
func (w *topicWorker) serverEvent(from string, payload any) message.AnyMessage {
	return message.NewMessage(w.topic, w.joinRef, "", event.NewServerEvent(from, payload))
}

// String returns the view's PID, for errors and the log.
func (w *topicWorker) String() string { return w.self.String() }

// Params returns the parameter types of the named method of the view's state.
func (w *topicWorker) Params(method string) ([]reflect.Type, bool) {
	return w.interp.HandlerParams(method)
}

// Cast queues the message as Deliver does and returns ErrNoProcess for an ended view.
func (w *topicWorker) Cast(_ context.Context, m actorsys.Message) error {
	if !w.Deliver(m) {
		return actorsys.ErrNoProcess
	}
	return nil
}

// Deliver queues a topic's message as a server event; only an ended view refuses it.
func (w *topicWorker) Deliver(m actorsys.Message) bool { return w.mbox.Put(w.serverEvent("", m)) }

// Call queues the message and returns the result of its handler.
// It returns ErrNoProcess when the view ends before the result, and the error of ctx when ctx ends first.
func (w *topicWorker) Call(ctx context.Context, m actorsys.Message) (any, error) {
	call := m.ExpectReply()
	if !w.mbox.Put(w.serverEvent("", call)) {
		return nil, actorsys.ErrNoProcess
	}
	select {
	case res := <-call.Result():
		return res.Value, res.Err
	case <-w.ended:
		select {
		case res := <-call.Result(): // the handler replied and the view ended after it
			return res.Value, res.Err
		default:
			return nil, actorsys.ErrNoProcess
		}
	case <-ctx.Done():
		return nil, ctx.Err() //nolint:wrapcheck // the actor system names the call
	}
}

// reply encodes r in the calling worker and queues the result. It returns
// the encoder's error, or false with no error when Close stops a blocked send.
func (c *Conn[T]) reply(r message.Reply) (bool, error) {
	out, err := c.encode(r)
	if err != nil {
		return false, err
	}
	select {
	case c.replies <- out:
		return true, nil
	default:
	}
	select {
	case c.replies <- out:
		return true, nil
	case <-c.done:
		return false, nil
	}
}

// worker looks up the registered worker for topic.
func (c *Conn[T]) worker(topic string) (*topicWorker, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	w, ok := c.topics[topic]
	return w, ok
}

// deleteTopic cancels the interpreter, stops its worker and removes it.
// The caller must hold c.mu.
func (c *Conn[T]) deleteTopic(topic string) {
	if w, ok := c.topics[topic]; ok {
		w.interp.Close()
		w.mbox.Close()
		delete(c.topics, topic)
	}
}
