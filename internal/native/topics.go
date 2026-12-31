package native //nolint:revive // native.go holds the package comment

import (
	"fmt"

	"github.com/bilus/bennu/internal/actorsys"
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

// NotifyMonitors sends the payload to the monitors of the view, such as devtools.
// It does nothing for an actor, an ended view or a process of another node.
func (s *ActorSystem) NotifyMonitors(view actorsys.PID, payload any) {
	// NOTE: process releases s.mu before notifyMonitors locks the Conn. Conn.Spawn locks s.mu while it holds the lock of its Conn.
	p, _ := s.process(view)
	if w, ok := p.(*topicWorker); ok {
		w.notifyMonitors(payload)
	}
}

// Broadcast delivers the message to every subscriber of the topic, here and on the system's bus.
// A subscriber that joins during the call may miss it.
// An error of the bus comes back after the subscribers here took the message.
func (s *ActorSystem) Broadcast(topic actorsys.TopicAddress, m actorsys.Message) error {
	if topic.Type == "" {
		return fmt.Errorf("native: broadcast %s: the topic has no type", m.Name)
	}
	s.deliverLocal(topic, m)
	if err := s.bus.Publish(topic, bus.Message{Name: m.Name, Args: m.Args, Cause: m.Cause}); err != nil {
		return fmt.Errorf("native: broadcast %s to other processes: %w", m.Name, err)
	}
	return nil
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
	address := topic.Address()
	if address.Type == "" {
		return fmt.Errorf("native: subscribe: the topic has no type")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.processes[sub]; !ok {
		return fmt.Errorf("native: subscribe: no process %v", sub)
	}
	if err := s.subscribeToBus(topic); err != nil {
		return err
	}
	if s.topics[address] == nil {
		s.topics[address] = map[actorsys.PID]struct{}{}
	}
	s.topics[address][sub] = struct{}{}
	return nil
}

// unregister removes the process with its subscriptions; the caller holds s.mu.
// A topic that loses its last subscriber no longer receives the messages of other processes.
func (s *ActorSystem) unregister(self actorsys.PID) {
	delete(s.processes, self)
	for topic, subscribers := range s.topics {
		delete(subscribers, self)
		if len(subscribers) == 0 {
			delete(s.topics, topic)
			unsubscribe := s.busSubscriptions[topic]
			unsubscribe()
			delete(s.busSubscriptions, topic)
		}
	}
}
