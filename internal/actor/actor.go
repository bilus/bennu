package actor

// Actor marks a struct as an actor and tells it the key of its address.
type Actor struct {
	key string
}

// Key returns the key that the actor was started for.
func (a Actor) Key() string { return a.key }

func (a *Actor) setKey(key string) { a.key = key }

// keyed is an actor type with an embedded Actor.
type keyed interface{ setKey(key string) }
