package actor

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/livectx"
	"github.com/bilus/bennu/pkg/bus"
)

// Topic marks an interface as a topic, whose methods reach every subscriber.
type Topic any

// Broadcast queues the named method for each subscriber of the topic of type T at name.
// It returns how many subscribers took the message.
func Broadcast[T any](lv livectx.Ctx, name, method string, args []any) (int, error) {
	return livectx.Broadcast(lv, topicOf[T](name), actorsys.Message{Name: method, Args: args}) //nolint:wrapcheck // the actor system names the call
}

// Subscribe queues the later messages of the topic of type T at name for the process of state.
// It does nothing in an HTTP render, where no process runs the state.
func Subscribe[T any](lv livectx.Ctx, name string, state HasActor) error {
	var self actorsys.PID
	if state != nil {
		self = state.PID()
	}
	if self.IsZero() {
		if lv.Connected() {
			return errors.New("actor: subscribe: no process runs the state; subscribe in the Init method of a view's state")
		}
		return nil
	}
	return livectx.Subscribe(lv, bus.NewTopic(topicOf[T](name), paramsOf[T]()), self) //nolint:wrapcheck // the actor system names the call
}

// Dispatch runs the method of receiver that the message names, with lv as its first argument, and returns its reply.
// NOTE: It and Spec.New are the two places that turn a message's name into a method.
func Dispatch[C any](lv C, receiver any, m actorsys.Message) (any, error) {
	method, ok := reflect.TypeOf(receiver).MethodByName(m.Name)
	if !ok || method.Type.NumIn() < 2 || method.Type.In(1) != reflect.TypeFor[C]() { // the receiver comes first
		return nil, fmt.Errorf("actor: a %T has no handler %s", receiver, m.Name)
	}
	h, err := handlerOf(method)
	if err != nil {
		return nil, fmt.Errorf("actor: method %s of a %T: %w", m.Name, receiver, err)
	}
	in, err := h.values(m.Args)
	if err != nil {
		return nil, fmt.Errorf("actor: handler %s of a %T %w", m.Name, receiver, err)
	}
	return h.call(reflect.ValueOf(receiver), reflect.ValueOf(&lv).Elem(), in)
}

// topicOf returns the address of the topic of type T at name.
// paramsOf returns the parameter types of each method of the topic interface T, after the context.
func paramsOf[T any]() map[string][]reflect.Type {
	topic := reflect.TypeFor[T]()
	signatures := make(map[string][]reflect.Type, topic.NumMethod())
	for method := range topic.Methods() {
		params := make([]reflect.Type, 0, method.Type.NumIn())
		for n := 1; n < method.Type.NumIn(); n++ {
			params = append(params, method.Type.In(n))
		}
		signatures[method.Name] = params
	}
	return signatures
}

func topicOf[T any](name string) actorsys.TopicAddress {
	return actorsys.TopicAddress{Type: nameOf(reflect.TypeFor[T]()), Name: name}
}
