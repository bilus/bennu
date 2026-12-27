package actortest

import (
	"errors"
	"slices"

	"github.com/bilus/bennu"
)

// Auditor is an actor that records the totals of the tally with its own key.
type Auditor struct {
	bennu.Actor

	seen []int
}

// NewAuditor creates an auditor without totals.
func NewAuditor(bennu.Ctx, string) (*Auditor, error) {
	return &Auditor{seen: nil}, nil //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
}

// Init subscribes to the tally's events; the key "deaf" fails.
func (a *Auditor) Init(lv bennu.Ctx) error {
	if a.Key() == "deaf" {
		return errors.New("the auditor hears nothing")
	}
	return TallyEventsTopic{Name: a.Key()}.Subscribe(lv, a)
}

// Added records a total that the tally announced.
func (a *Auditor) Added(_ bennu.Ctx, total int) { a.seen = append(a.seen, total) }

// Seen returns the recorded totals in their order.
func (a *Auditor) Seen(bennu.Ctx) ([]int, error) { return slices.Clone(a.seen), nil }
