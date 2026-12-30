package native

import "github.com/bilus/bennu/pkg/bus"

// NewActorSystemWithNode returns an actor system with that node name, for tests that compare PIDs in texts.
func NewActorSystemWithNode(node string, on bus.Bus) *ActorSystem {
	s, err := newActorSystem(node, on, bus.LocalRegistry())
	if err != nil {
		panic(err)
	}
	return s
}
