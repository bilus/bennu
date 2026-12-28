package native //nolint:revive // native.go holds the package comment

import (
	"fmt"

	"github.com/bilus/bennu/internal/actorsys"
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

// Broadcast delivers the message to every subscriber of the topic and returns how many took it.
// A subscriber that joins during the call may miss it.
func (s *ActorSystem) Broadcast(topic actorsys.TopicAddress, m actorsys.Message) (int, error) {
	if topic.Type == "" {
		return 0, fmt.Errorf("native: broadcast %s: the topic has no type", m.Name)
	}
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
	return reached, nil
}

// Subscribe makes the process sub a subscriber of the topic; a second call for the same pair changes nothing.
// It refuses a PID without a process, such as a view that has ended.
func (s *ActorSystem) Subscribe(topic actorsys.TopicAddress, sub actorsys.PID) error {
	if topic.Type == "" {
		return fmt.Errorf("native: subscribe: the topic has no type")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.processes[sub]; !ok {
		return fmt.Errorf("native: subscribe: no process %d", sub)
	}
	if s.topics[topic] == nil {
		s.topics[topic] = map[actorsys.PID]struct{}{}
	}
	s.topics[topic][sub] = struct{}{}
	return nil
}

// unregister removes the process with its subscriptions; the caller holds s.mu.
func (s *ActorSystem) unregister(self actorsys.PID) {
	delete(s.processes, self)
	for topic, subscribers := range s.topics {
		delete(subscribers, self)
		if len(subscribers) == 0 {
			delete(s.topics, topic)
		}
	}
}
