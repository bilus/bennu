package actortest

import "github.com/bilus/bennu"

// Listener is a spawned actor that passes on the totals of one tally.
type Listener struct {
	bennu.Actor

	tally string
	heard chan<- int
}

// NewListener creates a listener for the tally's events, which sends each total to heard.
func NewListener(tally string, heard chan<- int) *Listener {
	return &Listener{tally: tally, heard: heard} //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
}

// Init subscribes to the tally's events.
func (l *Listener) Init(lv bennu.Ctx) error {
	return TallyEventsTopic{Name: l.tally}.Subscribe(lv, l)
}

// Added passes on a total that the tally announced.
func (l *Listener) Added(_ bennu.Ctx, total int) { l.heard <- total }
