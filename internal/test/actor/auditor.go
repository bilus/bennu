package actor

import (
	"errors"
	"slices"

	"github.com/bilus/bennu"
)

// Auditor is an actor that records the totals of one tally.
type Auditor struct {
	bennu.Actor

	tally string
	seen  []int
}

// NewAuditor creates an auditor of the tally with that name.
func NewAuditor(tally string) *Auditor {
	return &Auditor{tally: tally, seen: nil} //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
}

// OnInit subscribes to the tally's events; for the tally "deaf" it then returns an error.
func (a *Auditor) OnInit(lv bennu.Ctx) error {
	if err := (TallyEventsTopic{Name: a.tally}).Subscribe(lv, a); err != nil {
		return err
	}
	if a.tally == "deaf" {
		return errors.New("the auditor hears nothing")
	}
	return nil
}

// Added records a total that the tally announced.
func (a *Auditor) Added(_ bennu.Ctx, total int) { a.seen = append(a.seen, total) }

// Seen returns the recorded totals in their order.
func (a *Auditor) Seen(bennu.Ctx) ([]int, error) { return slices.Clone(a.seen), nil }
