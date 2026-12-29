package bus

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"time"

	"github.com/bilus/bennu/internal/safe"
)

// Receiver is the actor system of a node, as a bus needs it to hand over
// the messages that other nodes cast to the node's processes.
type Receiver interface {
	// Params returns the parameter types of the process's method.
	// It returns ErrNoProcess for an unknown PID and ErrBadCall for a method that the process lacks.
	Params(to PID, method string) ([]reflect.Type, error)
	// Cast queues the message for the process and returns before its handler runs.
	Cast(to PID, m Message) error
	// Call runs the message's handler in the process and returns its result.
	Call(ctx context.Context, to PID, m Message) (any, error)
}

var (
	// ErrNoProcess is the error of a call or cast to a PID that no process runs under.
	ErrNoProcess = errors.New("no process")
	// ErrBadCall is the error of a call whose method or arguments the process does not take.
	ErrBadCall = errors.New("the call does not fit the process")
)

func (local) Cast(to PID, m Message) error {
	return fmt.Errorf("bus: cast %s to %v: %w", m.Name, to, ErrNoProcess)
}

func (local) Call(_ context.Context, to PID, m Message, _ reflect.Type) (any, error) {
	return nil, fmt.Errorf("bus: call %s on %v: %w", m.Name, to, ErrNoProcess)
}

func (local) Serve(string, Receiver) (func(), error) { return func() {}, nil }

func (n *network) Cast(to PID, m Message) error {
	if err := n.request(to, m, 0, "", 0); err != nil {
		return fmt.Errorf("bus: cast %s to %v: %w", m.Name, to, err)
	}
	return nil
}

func (n *network) Call(ctx context.Context, to PID, m Message, result reflect.Type) (any, error) {
	inbox, err := n.replySubject()
	if err != nil {
		return nil, fmt.Errorf("bus: call %s on %v: %w", m.Name, to, err)
	}
	call, replied := n.expectReply()
	defer n.forget(call)
	var wait int64
	if deadline, ok := ctx.Deadline(); ok {
		wait = max(1, time.Until(deadline).Milliseconds())
	}
	if err := n.request(to, m, call, inbox, wait); err != nil {
		return nil, fmt.Errorf("bus: call %s on %v: %w", m.Name, to, err)
	}
	select {
	case res := <-replied:
		v, err := res.value(result)
		if err != nil && !res.failed() {
			return nil, fmt.Errorf("bus: call %s on %v: %w", m.Name, to, err)
		}
		return v, err
	case <-ctx.Done():
		return nil, fmt.Errorf("bus: call %s on %v: %w", m.Name, to, ctx.Err())
	}
}

func (n *network) Serve(node string, r Receiver) (func(), error) {
	stop, err := n.transport.Subscribe(nodeSubject(node), func(payload []byte) { n.receive(r, payload) })
	if err != nil {
		return nil, fmt.Errorf("bus: serve the node %s: %w", node, err)
	}
	return stop, nil
}

// request is the JSON form of a message to one process.
type request struct {
	wire

	To PID `json:"to"`
	// Call numbers the call among those of its bus; zero for a message without a reply.
	Call uint64 `json:"call,omitempty"`
	// Reply is the subject that takes the reply.
	Reply string `json:"reply,omitempty"`
	// Wait is the number of milliseconds that the caller still waits; zero for no limit.
	Wait int64 `json:"wait,omitempty"`
}

// response is the JSON form of a call's result.
type response struct {
	Call   uint64          `json:"call"`
	Result json.RawMessage `json:"result,omitempty"`
	// Error is the text of the handler's error, or of the node's refusal.
	Error string `json:"error,omitempty"`
	// Code names the error of this package behind Error, so errors.Is finds it in the caller's error.
	Code string `json:"code,omitempty"`
}

// remoteError is an error of another node: its text, and the error of this package behind it.
type remoteError struct {
	text  string
	cause error // nil for an error of the handler
}

func (e remoteError) Error() string { return e.text }

func (e remoteError) Unwrap() error { return e.cause }

// NOTE: a topic's subject starts with the Go type of its interface, never with "@".
const (
	nodePrefix  = "@node "
	replyPrefix = "@reply "
)

// codes holds the errors that keep their identity on the way to another node, by Code.
// NOTE: request.context ends a handler when its caller stops waiting, so either side may report the deadline.
var codes = map[string]error{
	"no process": ErrNoProcess,
	"bad call":   ErrBadCall,
	"deadline":   context.DeadlineExceeded,
	"canceled":   context.Canceled,
}

func nodeSubject(node string) string { return nodePrefix + node }

// request publishes the message to the node of the process to.
// A call above zero asks for a reply on that subject within wait milliseconds, or without a limit for zero.
func (n *network) request(to PID, m Message, call uint64, reply string, wait int64) error {
	if to.Node == "" {
		return ErrNoProcess
	}
	w, err := wireOf(m)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(request{wire: w, To: to, Call: call, Reply: reply, Wait: wait})
	if err != nil {
		return fmt.Errorf("encode: %w", err)
	}
	return n.transport.Publish(nodeSubject(to.Node), payload) //nolint:wrapcheck // the caller names the message
}

// replySubject returns the subject for the replies to this bus's calls, after it subscribed to it.
func (n *network) replySubject() (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.inbox != "" {
		return n.inbox, nil
	}
	subject := replyPrefix + rand.Text()
	if _, err := n.transport.Subscribe(subject, n.deliverReply); err != nil {
		return "", fmt.Errorf("subscribe for replies: %w", err)
	}
	n.inbox = subject
	return subject, nil
}

// expectReply returns the number of a new call and the channel for its one reply.
func (n *network) expectReply() (call uint64, replied <-chan response) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.lastCall++
	waiting := make(chan response, 1)
	n.pending[n.lastCall] = waiting
	return n.lastCall, waiting
}

func (n *network) forget(call uint64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.pending, call)
}

// deliverReply passes a reply to its waiting call; a reply to a call that no longer waits is dropped.
func (n *network) deliverReply(payload []byte) {
	var res response
	if err := json.Unmarshal(payload, &res); err != nil {
		log.Printf("bus: a reply from another node: %v", err)
		return
	}
	n.mu.Lock()
	waiting, ok := n.pending[res.Call]
	delete(n.pending, res.Call)
	n.mu.Unlock()
	if ok {
		waiting <- res
	}
}

// receive hands r one message that another node sent to a process of r's node.
func (n *network) receive(r Receiver, payload []byte) {
	var q request
	if err := json.Unmarshal(payload, &q); err != nil {
		log.Printf("bus: a message for a process from another node: %v", err)
		return
	}
	m, err := q.message(r)
	if q.Call == 0 {
		if err == nil {
			err = r.Cast(q.To, m)
		}
		if err != nil {
			log.Printf("bus: the message %s for %v from another node: %v", q.Name, q.To, err)
		}
		return
	}
	if err != nil {
		n.reply(q, nil, fmt.Errorf("bus: call %s on %v: %w", q.Name, q.To, err))
		return
	}
	// NOTE: a transport delivers its payloads in turn, so the handler's run must not hold up receive.
	safe.Go(func() error {
		ctx, cancel := q.context()
		defer cancel()
		v, err := r.Call(ctx, q.To, m)
		n.reply(q, v, err)
		return nil
	})
}

// message returns the request's message with the argument types that r names for its method.
func (q request) message(r Receiver) (Message, error) {
	types, err := r.Params(q.To, q.Name)
	if err != nil {
		return Message{}, err //nolint:wrapcheck // the receiver names the process
	}
	m, err := q.wire.message(types)
	if err != nil {
		return Message{}, fmt.Errorf("%w: %w", ErrBadCall, err)
	}
	return m, nil
}

// context returns a context that ends when the caller stops waiting.
func (q request) context() (context.Context, context.CancelFunc) {
	if q.Wait > 0 {
		return context.WithTimeout(context.Background(), time.Duration(q.Wait)*time.Millisecond)
	}
	return context.WithCancel(context.Background())
}

// reply publishes the result of the call q to its caller.
func (n *network) reply(q request, value any, err error) {
	res := response{Call: q.Call, Result: nil, Error: "", Code: ""}
	if value != nil {
		raw, encodeErr := json.Marshal(value)
		if encodeErr != nil && err == nil {
			err = fmt.Errorf("bus: call %s on %v: the result has no JSON form: %w", q.Name, q.To, encodeErr)
		}
		res.Result = raw
	}
	if err != nil {
		res.Error = err.Error()
		for code, known := range codes {
			if errors.Is(err, known) {
				res.Code = code
			}
		}
	}
	payload, err := json.Marshal(res)
	if err == nil {
		err = n.transport.Publish(q.Reply, payload)
	}
	if err != nil {
		log.Printf("bus: the reply to the call %s on %v: %v", q.Name, q.To, err)
	}
}

// failed reports whether the response holds an error of the other node.
func (r response) failed() bool { return r.Error != "" }

// value returns the result as the type result, beside the other node's error.
func (r response) value(result reflect.Type) (any, error) {
	var err error
	if r.failed() {
		err = remoteError{text: r.Error, cause: codes[r.Code]}
	}
	if result == nil || len(r.Result) == 0 {
		return nil, err
	}
	v := reflect.New(result)
	if decodeErr := json.Unmarshal(r.Result, v.Interface()); decodeErr != nil && err == nil {
		return nil, fmt.Errorf("the result as a %v: %w", result, decodeErr)
	}
	return v.Elem().Interface(), err
}
