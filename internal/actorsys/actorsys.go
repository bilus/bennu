// Package actorsys holds the types shared by actor code and the engines that run it.
package actorsys

// ActorAddress names one actor by its spec's name and its key.
type ActorAddress struct{ Spec, Key string }

// TopicAddress names one topic by the name of its interface type and the topic's own name.
type TopicAddress struct{ Type, Name string }

// Message names what an actor or a page shall handle, with its values, while it waits in a mailbox.
type Message struct {
	Name string
	Args []any
}

// Subscriber lets an engine hand a topic's calls to whatever subscribed, such as a page.
type Subscriber interface {
	// Deliver queues the message for the subscriber without waiting and reports whether it took the message.
	Deliver(m Message) bool
}
