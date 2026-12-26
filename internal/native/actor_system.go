package native //nolint:revive // native.go holds the package comment

// ActorSystem is an implementation of an actor system using goroutines.
type ActorSystem struct{}

// NewActorSystem returns an actor system without connections.
func NewActorSystem() *ActorSystem { return &ActorSystem{} }
