//go:build acceptance

package actortest

import "github.com/bilus/bennu"

// TallyEvents are the calls a tally broadcasts.
type TallyEvents interface {
	bennu.Topic
	Added(lv bennu.Ctx, total int)
}

// Announce broadcasts the total and returns the number of subscribers.
func (t *Tally) Announce(lv bennu.Ctx) (int, error) {
	return TallyEventsTopic{Name: t.Key()}.Added(lv, t.total)
}
