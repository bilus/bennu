// Package actorsys holds the types shared by actor code and the engines that run it.
package actorsys

// ActorAddress names one actor by its spec's name and its key.
type ActorAddress struct{ Spec, Key string }

// TopicAddress names one topic by the name of its interface type and the topic's own name.
type TopicAddress struct{ Type, Name string }

// Subscriber lets an engine hand a topic's calls to whatever subscribed, such as a page.
type Subscriber interface {
	// Deliver queues the call for the subscriber without waiting and reports whether it took the call.
	Deliver(method string, args []any) bool
}
