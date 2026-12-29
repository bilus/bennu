package actortest

import "github.com/bilus/bennu"

// TallyEvents are the calls a tally broadcasts.
type TallyEvents interface {
	bennu.Topic
	Added(lv bennu.Ctx, total int)
}

// Announce broadcasts the total and returns it.
func (t *Tally) Announce(lv bennu.Ctx) (int, error) {
	return t.total, TallyEventsTopic{Name: t.name}.Added(lv, t.total)
}
