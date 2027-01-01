package native //nolint:revive // native.go holds the package comment

import (
	"fmt"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/pkg/bus"
)

// RegisterView registers p as the process of a new view and returns the view's PID.
func (s *ActorSystem) RegisterView(p actorsys.Process) actorsys.PID {
	s.mu.Lock()
	defer s.mu.Unlock()
	view := s.nextPID()
	s.processes[view] = p
	return view
}

// UnregisterView removes the view with its subscriptions, so no later message reaches it.
func (s *ActorSystem) UnregisterView(view actorsys.PID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unregister(view)
}

// Broadcast delivers the message to every subscriber of the topic, here and on the system's bus.
// A subscriber that joins during the call may miss it.
// An error of the bus comes back after the subscribers here took the message.
func (s *ActorSystem) Broadcast(topic actorsys.TopicAddress, m actorsys.Message) error {
	if err := s.BroadcastLocalOnly(topic, m); err != nil {
		return err
	}
	if err := s.bus.Publish(topic, bus.Message{Name: m.Name, Args: m.Args, Cause: m.Cause}); err != nil {
		return fmt.Errorf("native: broadcast %s to other processes: %w", m.Name, err)
	}
	return nil
}

// BroadcastLocalOnly delivers the message to the topic's subscribers on this node and sends nothing to the bus.
func (s *ActorSystem) BroadcastLocalOnly(topic actorsys.TopicAddress, m actorsys.Message) error {
	if topic.Type == "" {
		return fmt.Errorf("native: broadcast %s: the topic has no type", m.Name)
	}
	s.deliverLocal(topic, m)
	return nil
}

// BroadcastViewDebugEvent sends the message on the [eventlog.ViewDebugEvents] topic of the view.
// It uses the bus only with [WithGlobalViewDebugEvents].
func (s *ActorSystem) BroadcastViewDebugEvent(view actorsys.PID, m actorsys.Message) error {
	topic := eventlog.NewViewDebugTopic(view).Address()
	if s.globalViewDebugEvents {
		return s.Broadcast(topic, m)
	}
	// NOTE: A crash report can hold raw form values and the page's state, so it stays on this node by default.
	return s.BroadcastLocalOnly(topic, m)
}

// deliverLocal gives the message to the topic's subscribers of this system.
func (s *ActorSystem) deliverLocal(topic actorsys.TopicAddress, m actorsys.Message) {
	s.mu.Lock()
	subscribers := make([]actorsys.Process, 0, len(s.topics[topic]))
	for sub := range s.topics[topic] {
		subscribers = append(subscribers, s.processes[sub])
	}
	s.mu.Unlock()
	// Deliver runs outside the system's lock, so a subscriber may call the system.
	for _, p := range subscribers {
		p.Deliver(m)
	}
}

// subscribeToBus makes the bus deliver the topic's messages of other processes to this system; the caller holds s.mu.
func (s *ActorSystem) subscribeToBus(topic bus.Topic) error {
	address := topic.Address()
	if s.busSubscriptions[address] != nil {
		return nil
	}
	unsubscribe, err := s.bus.Subscribe(topic, func(m bus.Message) {
		s.deliverLocal(address, actorsys.Message{Name: m.Name, Args: m.Args, Cause: m.Cause})
	})
	if err != nil {
		return fmt.Errorf("native: subscribe to other processes: %w", err)
	}
	s.busSubscriptions[address] = unsubscribe
	return nil
}

// Subscribe makes the process sub a subscriber of the topic; a second call for the same pair changes nothing.
// It refuses a PID without a process, such as a view that has ended.
func (s *ActorSystem) Subscribe(topic bus.Topic, sub actorsys.PID) error {
	return s.subscribe(topic, sub, s.subscribeToBus)
}

// SubscribeLocalOnly adds the subscriber without a subscription at the bus, for local broadcasts alone.
func (s *ActorSystem) SubscribeLocalOnly(topic bus.Topic, sub actorsys.PID) error {
	return s.subscribe(topic, sub, func(bus.Topic) error { return nil })
}

// Unsubscribe ends the process's subscription of the topic, and changes nothing without one.
func (s *ActorSystem) Unsubscribe(topic actorsys.TopicAddress, sub actorsys.PID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsubscribe(topic, sub)
}

// subscribe runs reachBus under s.mu and then adds the process sub to the topic.
func (s *ActorSystem) subscribe(topic bus.Topic, sub actorsys.PID, reachBus func(bus.Topic) error) error {
	address := topic.Address()
	if address.Type == "" {
		return fmt.Errorf("native: subscribe: the topic has no type")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.processes[sub]; !ok {
		return fmt.Errorf("native: subscribe: no process %v", sub)
	}
	if err := reachBus(topic); err != nil {
		return err
	}
	if s.topics[address] == nil {
		s.topics[address] = map[actorsys.PID]struct{}{}
	}
	s.topics[address][sub] = struct{}{}
	return nil
}

// unregister removes the process with its subscriptions; the caller holds s.mu.
func (s *ActorSystem) unregister(self actorsys.PID) {
	delete(s.processes, self)
	for topic := range s.topics {
		s.unsubscribe(topic, self)
	}
}

// unsubscribe removes the process from the topic's subscribers; the caller holds s.mu.
// A topic that loses its last subscriber no longer receives the messages of other processes.
func (s *ActorSystem) unsubscribe(topic actorsys.TopicAddress, sub actorsys.PID) {
	delete(s.topics[topic], sub)
	if len(s.topics[topic]) > 0 {
		return
	}
	delete(s.topics, topic)
	if unsubscribeFromBus, ok := s.busSubscriptions[topic]; ok {
		unsubscribeFromBus()
		delete(s.busSubscriptions, topic)
	}
}
