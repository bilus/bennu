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
	s.lastPID++
	s.processes[s.lastPID] = p
	return s.lastPID
}

// UnregisterView removes the view with its subscriptions, so no later message reaches it.
func (s *ActorSystem) UnregisterView(view actorsys.PID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unregister(view)
}

// Broadcast delivers the message to every subscriber of the topic and returns how many took it here.
// A subscriber that joins during the call may miss it.
// The message also reaches the other processes on the system's bus. An error of the bus
// comes back with the count, after the subscribers here took the message.
func (s *ActorSystem) Broadcast(topic actorsys.TopicAddress, m actorsys.Message) (int, error) {
	if topic.Type == "" {
		return 0, fmt.Errorf("native: broadcast %s: the topic has no type", m.Name)
	}
	reached := s.deliverLocal(topic, m)
	if err := s.bus.Publish(topic, bus.Message{Name: m.Name, Args: m.Args}); err != nil {
		return reached, fmt.Errorf("native: broadcast %s to other processes: %w", m.Name, err)
	}
	return reached, nil
}

// deliverLocal gives the message to the topic's subscribers of this system and returns how many took it.
func (s *ActorSystem) deliverLocal(topic actorsys.TopicAddress, m actorsys.Message) int {
	s.mu.Lock()
	subscribers := make([]actorsys.Process, 0, len(s.topics[topic]))
	for sub := range s.topics[topic] {
		subscribers = append(subscribers, s.processes[sub])
	}
	s.mu.Unlock()
	// Deliver runs outside the system's lock, so a subscriber may call the system.
	reached := 0
	for _, p := range subscribers {
		if p.Deliver(m) {
			reached++
		}
	}
	return reached
}

// feed makes the bus deliver the topic's messages of other processes to this system; the caller holds s.mu.
func (s *ActorSystem) feed(topic bus.Topic) error {
	at := topic.Address()
	if s.feeds[at] != nil {
		return nil
	}
	stop, err := s.bus.Subscribe(topic, func(m bus.Message) {
		s.deliverLocal(at, actorsys.Message{Name: m.Name, Args: m.Args})
	})
	if err != nil {
		return fmt.Errorf("native: subscribe to other processes: %w", err)
	}
	s.feeds[at] = stop
	return nil
}

// Subscribe makes the process sub a subscriber of the topic; a second call for the same pair changes nothing.
// It refuses a PID without a process, such as a view that has ended.
func (s *ActorSystem) Subscribe(topic bus.Topic, sub actorsys.PID) error {
	at := topic.Address()
	if at.Type == "" {
		return fmt.Errorf("native: subscribe: the topic has no type")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.processes[sub]; !ok {
		return fmt.Errorf("native: subscribe: no process %d", sub)
	}
	if err := s.feed(topic); err != nil {
		return err
	}
	if s.topics[at] == nil {
		s.topics[at] = map[actorsys.PID]struct{}{}
	}
	s.topics[at][sub] = struct{}{}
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
			s.feeds[topic]() // Subscribe gave the topic a feed with its first subscriber
			delete(s.feeds, topic)
		}
	}
}
