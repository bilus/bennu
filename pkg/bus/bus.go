// Package bus sends the messages of bennu's topics, actors and views between the processes of one application.
//
// An application with one process uses [Local]. With several processes, each
// one gets a [Network] bus over the same [Transport], such as NATS.
package bus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"slices"
	"sync"
)

// TopicAddress names a topic by the Go type of its interface and by its own name.
type TopicAddress struct{ Type, Name string }

// Topic tells a bus where a topic is and which arguments its methods take.
// A bus needs both to rebuild the messages of another process for a subscriber.
type Topic struct {
	address TopicAddress
	params  map[string][]reflect.Type
}

// Message is one call of a topic's method, with its arguments.
type Message struct {
	Name string
	Args []any
	// Cause identifies the event behind the message, and its origin.
	Cause Cause //exhaustruct:optional
}

// Bus lets an engine reach a topic's subscribers in other processes.
//
// The engine delivers to the subscribers of its own process by itself, so a
// bus never returns a message to the process that published it.
type Bus interface {
	// Publish sends the message to the processes that subscribed to the topic, except this one.
	Publish(to TopicAddress, m Message) error
	// Subscribe passes deliver each message that another process publishes to the topic, until unsubscribe.
	// The arguments arrive with the parameter types of the topic's method that the message names.
	// Deliver runs after Subscribe returns.
	Subscribe(topic Topic, deliver func(Message)) (unsubscribe func(), err error)
	// Cast passes the message to the node of the process to and returns before its handler runs.
	Cast(to PID, m Message) error
	// Call runs the message's handler in the process to, on another node, and returns its result.
	// The result has the type result; a nil result stands for a handler that returns an error alone.
	Call(ctx context.Context, to PID, m Message, result reflect.Type) (any, error)
	// Serve hands r each message that another node sends to a process of the node, until stop.
	Serve(node string, r Receiver) (stop func(), err error)
}

// Transport moves payloads between processes for a [Network] bus.
type Transport interface {
	// Publish sends the payload to the subject's subscribers in other processes, not in this one.
	Publish(subject string, payload []byte) error
	// Subscribe passes deliver each payload that another process publishes to the subject.
	// A subject is any text. Deliver runs after Subscribe returns, until unsubscribe.
	Subscribe(subject string, deliver func(payload []byte)) (unsubscribe func(), err error)
}

// NewTopic returns the topic at the address, whose methods take the given parameter types by method name.
func NewTopic(address TopicAddress, params map[string][]reflect.Type) Topic {
	own := make(map[string][]reflect.Type, len(params))
	for method, types := range params {
		own[method] = slices.Clone(types)
	}
	return Topic{address: address, params: own}
}

// Local returns the bus of an application with one process: it reaches no other.
func Local() Bus { return local{} }

// Network returns a bus that sends messages as JSON over t.
//
// Publish, Cast and Call return an error for an argument without a JSON form.
// A topic's message that arrives for an unknown method, or with other arguments
// than the method's parameters, is logged and dropped.
func Network(t Transport) Bus {
	return &network{transport: t, pending: map[uint64]chan response{}}
}

// Address returns where the topic is.
func (t Topic) Address() TopicAddress { return t.address }

// Params returns the parameter types of the topic's method, and false for a method the topic lacks.
func (t Topic) Params(method string) (types []reflect.Type, ok bool) {
	types, ok = t.params[method]
	return slices.Clone(types), ok
}

type local struct{}

func (local) Publish(TopicAddress, Message) error { return nil }

func (local) Subscribe(Topic, func(Message)) (func(), error) {
	return func() {}, nil
}

type network struct {
	transport Transport
	mu        sync.Mutex //exhaustruct:optional
	// inbox is the subject that takes the replies to this bus's calls; empty before the first call.
	inbox    string //exhaustruct:optional
	lastCall uint64 //exhaustruct:optional
	// pending holds, per call that waits, the channel for its reply.
	pending map[uint64]chan response
}

func (n *network) Publish(to TopicAddress, m Message) error {
	payload, err := encode(m)
	if err != nil {
		return fmt.Errorf("bus: %w", err)
	}
	if err := n.transport.Publish(subject(to), payload); err != nil {
		return fmt.Errorf("bus: publish %s: %w", m.Name, err)
	}
	return nil
}

func (n *network) Subscribe(topic Topic, deliver func(Message)) (func(), error) {
	unsubscribe, err := n.transport.Subscribe(subject(topic.address), func(payload []byte) {
		m, err := decode(payload, topic)
		if err != nil {
			log.Printf("bus: a message of the topic %s %s from another process: %v", topic.address.Type, topic.address.Name, err)
			return
		}
		deliver(m)
	})
	if err != nil {
		return nil, fmt.Errorf("bus: subscribe: %w", err)
	}
	return unsubscribe, nil
}

// wire is the JSON form of a message.
type wire struct {
	Name  string            `json:"name"`
	Args  []json.RawMessage `json:"args"`
	Cause Cause             `json:"cause,omitzero"`
}

// wireOf returns the message with its arguments as JSON.
func wireOf(m Message) (wire, error) {
	w := wire{Name: m.Name, Args: make([]json.RawMessage, 0, len(m.Args)), Cause: m.Cause}
	for n, arg := range m.Args {
		raw, err := json.Marshal(arg)
		if err != nil {
			return wire{}, fmt.Errorf("encode %s: argument %d: %w", m.Name, n+1, err)
		}
		w.Args = append(w.Args, raw)
	}
	return w, nil
}

// encode returns the message as JSON.
func encode(m Message) ([]byte, error) {
	w, err := wireOf(m)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(w)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", m.Name, err)
	}
	return payload, nil
}

// decode reads a message that encode wrote, with each argument as the type of its parameter in the topic.
func decode(payload []byte, topic Topic) (Message, error) {
	var w wire
	if err := json.Unmarshal(payload, &w); err != nil {
		return Message{}, fmt.Errorf("decode: %w", err)
	}
	types, ok := topic.params[w.Name]
	if !ok {
		return Message{}, fmt.Errorf("decode %q: the topic has no such method", w.Name)
	}
	return w.message(types)
}

// message returns the wire's message with each argument as the type of its parameter.
func (w wire) message(types []reflect.Type) (Message, error) {
	if len(w.Args) != len(types) {
		return Message{}, fmt.Errorf("decode %s: it takes %d arguments, not %d", w.Name, len(types), len(w.Args))
	}
	args := make([]any, 0, len(types))
	for n, raw := range w.Args {
		if types[n] == nil {
			return Message{}, errors.New("decode " + w.Name + ": a parameter has no type")
		}
		v := reflect.New(types[n])
		if err := json.Unmarshal(raw, v.Interface()); err != nil {
			return Message{}, fmt.Errorf("decode %s: argument %d as a %v: %w", w.Name, n+1, types[n], err)
		}
		args = append(args, v.Elem().Interface())
	}
	return Message{Name: w.Name, Args: args, Cause: w.Cause}, nil
}

// subject returns the topic's subject on a transport. A type's name holds no space, so two topics never share one.
func subject(topic TopicAddress) string { return topic.Type + " " + topic.Name }
