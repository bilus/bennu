package native //nolint:revive // native.go holds the package comment

import (
	"fmt"

	"github.com/bilus/bennu/internal/actorsys"
)

// Broadcast delivers the call to every subscriber of the topic and returns how many took it.
// A subscriber that joins during the call may miss it.
func (s *ActorSystem) Broadcast(topic actorsys.TopicAddress, method string, args []any) (int, error) {
	if topic.Type == "" {
		return 0, fmt.Errorf("native: broadcast %s: the topic has no type", method)
	}
	s.mu.Lock()
	subscribers := make([]actorsys.Subscriber, 0, len(s.topics[topic]))
	for sub := range s.topics[topic] {
		subscribers = append(subscribers, sub)
	}
	s.mu.Unlock()
	// Deliver runs outside the system's lock, so a subscriber may call the system.
	reached := 0
	for _, sub := range subscribers {
		if sub.Deliver(method, args) {
			reached++
		}
	}
	return reached, nil
}

// Subscribe makes sub a subscriber of the topic; a second call for the same pair changes nothing.
func (s *ActorSystem) Subscribe(topic actorsys.TopicAddress, sub actorsys.Subscriber) error {
	if topic.Type == "" {
		return fmt.Errorf("native: subscribe: the topic has no type")
	}
	if err := checkSubscriber(sub); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.topics[topic] == nil {
		s.topics[topic] = map[actorsys.Subscriber]struct{}{}
	}
	s.topics[topic][sub] = struct{}{}
	return nil
}

// Unsubscribe removes sub from every topic.
func (s *ActorSystem) Unsubscribe(sub actorsys.Subscriber) {
	if checkSubscriber(sub) != nil {
		return // Subscribe refuses such a subscriber, so no topic holds it.
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for topic, subscribers := range s.topics {
		delete(subscribers, sub)
		if len(subscribers) == 0 {
			delete(s.topics, topic)
		}
	}
}

// checkSubscriber refuses a subscriber that the table of topics cannot hold as a key.
func checkSubscriber(sub actorsys.Subscriber) (err error) {
	if sub == nil {
		return fmt.Errorf("native: subscribe: the subscriber is nil")
	}
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("native: subscribe: a subscriber of type %T cannot be compared", sub)
		}
	}()
	_ = map[actorsys.Subscriber]struct{}{sub: {}}
	return nil
}
