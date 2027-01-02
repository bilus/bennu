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
		running: map[*topicWorker]struct{}{},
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
	// running holds each view until the end of its OnUnmount, also after its topic is free.
	running map[*topicWorker]struct{}
	closed  bool //exhaustruct:optional // set by Close; Spawn then starts nothing
	// lastEndedView is the newest ended view with debug subscribers, who still get its events.
	lastEndedView actorsys.PID //exhaustruct:optional
}

// Replies returns the shared channel of process replies after encoding.
func (c *Conn[T]) Replies() <-chan T { return c.replies }

// Spawn starts an interpreter for the join's topic and delivers join as its
// first message. With an actor system, the processes of the topics in
// debugSubscribers get its [eventlog.ViewDebugEvents].
// After Close it starts nothing.
func (c *Conn[T]) Spawn(interp *interpreter.Interpreter, join message.JoinMessage, debugSubscribers ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	w := c.startTopic(interp, join, debugSubscribers)
	join.Event.Self = w.self
	// rejoin replaces the crashed or stale process
	c.deleteTopic(join.Topic)
	c.topics[join.Topic] = w
	// NOTE: The debug subscribers of w subscribe before w's join, so they get its first event too.
	for _, other := range c.topics {
		if slices.Contains(w.debugSubscribers, other.topic) {
			c.subscribeToDebugEvents(other, w)
		}
	}
	w.mbox.Put(join.Any())
	// NOTE: w subscribes to the views after its own join, since an event before it finds no state.
	for _, other := range c.topics {
		if slices.Contains(other.debugSubscribers, w.topic) {
			c.subscribeToDebugEvents(w, other)
		}
	}
}

// subscribeToDebugEvents subscribes subscriber to the debug topic of view, and logs any error.
func (c *Conn[T]) subscribeToDebugEvents(subscriber, view *topicWorker) {
	if c.actors == nil {
		return
	}
	topic := eventlog.NewViewDebugTopic(view.self)
	if err := c.actors.SubscribeLocalOnly(topic, subscriber.self); err != nil {
		log.Printf("native: %s gets no debug events of %s: %v", subscriber.topic, view.topic, err)
	}
	if !c.actors.globalViewDebugEvents {
		return
	}
	// NOTE: A separate step, so the subscriber gets the messages of this node when the bus fails.
	// The topic holds each subscriber once, so no message arrives twice.
	if err := c.actors.Subscribe(topic, subscriber.self); err != nil {
		log.Printf("native: %s gets no debug events of %s from other nodes: %v", subscriber.topic, view.topic, err)
	}
}

// keepDebugEvents keeps the debug subscriptions of an ended view, and ends those of the one that ended before it.
// An actor can handle a message of a view after the view has ended. The caller must hold c.mu.
func (c *Conn[T]) keepDebugEvents(view *topicWorker) {
	if c.actors == nil || len(view.debugSubscribers) == 0 {
		return
	}
	before := eventlog.NewViewDebugTopic(c.lastEndedView).Address()
	for _, w := range c.topics {
		c.actors.Unsubscribe(before, w.self)
	}
	c.lastEndedView = view.self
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

// RunningViews returns the sorted names of the views that have not ended, with their OnUnmount.
func (c *Conn[T]) RunningViews() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	names := make([]string, 0, len(c.running))
	for w := range c.running {
		names = append(names, w.view)
	}
	slices.Sort(names)
	return names
}

func (c *Conn[T]) removeRunning(w *topicWorker) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.running, w)
}

// topicWorker holds a topic's interpreter, mailbox and lifecycle channels.
type topicWorker struct {
	interp  *interpreter.Interpreter
	topic   string
	joinRef string                               // join reference used for actor messages to this process
	mbox    *mailbox.Mailbox[message.AnyMessage] // deleteTopic closes it to stop the worker
	// debugSubscribers lists the topics whose processes get this one's ViewDebugEvents.
	debugSubscribers []string
	// view is the view's name from the join.
	view string
	// self is the view's PID in the actor system; zero without one.
	self actorsys.PID //exhaustruct:optional
	// ended closes when the worker handles no further message, so a waiting call returns.
	ended  chan struct{}
	ending sync.Once //exhaustruct:optional
}

// startTopic starts the join's worker through safe.Go. The caller must hold c.mu.
func (c *Conn[T]) startTopic(interp *interpreter.Interpreter, join message.JoinMessage, debugSubscribers []string) *topicWorker {
	w := &topicWorker{
		interp:           interp,
		topic:            join.Topic,
		view:             join.Event.View,
		joinRef:          join.JoinRef,
		mbox:             mailbox.New[message.AnyMessage](),
		debugSubscribers: debugSubscribers,
		ended:            make(chan struct{}),
	}
	if c.actors != nil {
		w.self = c.actors.RegisterView(w)
	}
	c.running[w] = struct{}{}
	c.workers.Add(1)
	safe.Go(func() error { return c.run(w) })
	return w
}

// run closes the interpreter and notifies the debug subscribers when the worker ends.
// It runs the view's OnUnmount last, so a slow one delays neither of them.
// It turns loop panics, including encoder panics, and encoding errors into
// internal crashes of this process so other processes can keep running.
func (c *Conn[T]) run(w *topicWorker) error {
	defer c.workers.Done()
	defer c.removeRunning(w)
	defer w.interp.Close()
	var crash *effect.CrashReport
	err := safe.Run(func() error {
		defer w.interp.Cancel()
		var err error
		crash, err = c.loop(w)
		return err
	})
	w.end()
	// NOTE: Before crashed, whose reply can wait for room in the outbox.
	if c.actors != nil {
		c.actors.UnregisterView(w.self)
	}
	if err != nil {
		crash = c.crashed(w, err)
	}
	c.broadcastDebugEvent(w, downMessage(crash))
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
		effects, warnings := splitWarnings(effects)
		if len(effects) > 0 {
			queued, err := c.reply(m.Reply(effects))
			if err != nil || !queued {
				return nil, err
			}
		}
		if len(warnings) > 0 {
			c.broadcastDebugEvent(w, warnMessage(warnings))
		}
		if ended {
			return crashOf(effects), nil
		}
	}
}

// crashed logs a worker panic or encoding failure and replies with an
// internal crash on the worker's topic. It also returns the report,
// which run puts into the OnDown message.
func (c *Conn[T]) crashed(w *topicWorker, err error) *effect.CrashReport {
	log.Printf("native: %s crashed: %v", w.topic, err)
	crash := interpreter.NewInternalCrash(err)
	// After Close the outbox refuses this reply, and nobody reads it.
	if _, err := c.reply(message.NewReply(w.topic, w.joinRef, "", []effect.Effect{crash})); err != nil {
		log.Printf("native: %s: the crash reply failed to encode: %v", w.topic, err)
	}
	return &crash.Report
}

// splitWarnings takes the warnings out of effects and returns them after the reply's effects.
func splitWarnings(effects []effect.Effect) (rest []effect.Effect, warnings []effect.Warning) {
	for _, e := range effects {
		if warn, ok := e.(effect.Warn); ok {
			warnings = append(warnings, warn.List...)
			continue
		}
		rest = append(rest, e)
	}
	return rest, warnings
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

// actorMessage wraps m as an actor message for this worker.
func (w *topicWorker) actorMessage(m actorsys.Message) message.AnyMessage {
	return message.NewMessage(w.topic, w.joinRef, "", event.NewActorMessage(m))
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

// Deliver queues a topic's message as an actor message; only an ended view refuses it.
func (w *topicWorker) Deliver(m actorsys.Message) bool { return w.mbox.Put(w.actorMessage(m)) }

// Call queues the message and returns the result of its handler.
// It returns ErrNoProcess when the view ends before the result, and the error of ctx when ctx ends first.
func (w *topicWorker) Call(ctx context.Context, m actorsys.Message) (any, error) {
	call := m.ExpectReply()
	if !w.mbox.Put(w.actorMessage(call)) {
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
		w.interp.Cancel()
		w.mbox.Close()
		delete(c.topics, topic)
		c.keepDebugEvents(w)
	}
}
