package actor

import "github.com/bilus/bennu"

// TallyOpenings are the calls that announce a started tally.
type TallyOpenings interface {
	bennu.Topic
	Opened(lv bennu.Ctx, tally bennu.PID)
}

// Clerk is an actor that adds one to each tally it hears of.
type Clerk struct {
	bennu.Actor

	desk  string
	added func(total int, err error)
}

// NewClerk creates a clerk for the openings at desk, which passes the result of each addition to added.
func NewClerk(desk string, added func(total int, err error)) *Clerk {
	return &Clerk{desk: desk, added: added} //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
}

// OnInit subscribes to the openings at the clerk's desk.
func (c *Clerk) OnInit(lv bennu.Ctx) error {
	return TallyOpeningsTopic{Name: c.desk}.Subscribe(lv, c)
}

// Opened adds one to the opened tally and passes on the call's result.
func (c *Clerk) Opened(lv bennu.Ctx, tally bennu.PID) {
	c.added(TallyRef{PID: tally, Name: ""}.Add(lv, 1))
}
