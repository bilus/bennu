// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package interpreter

import (
	"log"

	"github.com/bilus/bennu/internal/actorsys"
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/livectx"
)

// DeadRender starts v with disconnected lv and the request's data, and renders HTML.
// The handlers' panic recovery guards both steps. Any failure is logged.
// A state whose OnMount succeeded gets its OnUnmount before DeadRender returns.
// On failure, it returns no markup and a report with the phase, the error and the state of a view that started.
// For a panic, the report also contains stack frames.
func DeadRender(v View, lv livectx.Ctx, p livectx.Params) (string, *effect.CrashReport) {
	var state any
	var html string
	mounted := false
	err := guard(func() error {
		var err error
		if state, err = start(v, lv, p, actorsys.PID{}); err != nil {
			return err
		}
		mounted = true
		if err := passParams(state, lv, p); err != nil {
			return err
		}
		t, err := render(v, lv, state)
		if err != nil {
			return err
		}
		html = string(t.MarshalHTML())
		return nil
	})
	if mounted {
		defer unmount(lv, state)
	}
	if err != nil {
		log.Printf("interpreter: dead render crashed: %v%s", err, effect.StackText(err))
		report := newCrashReport(PhaseDeadRender, nil, err, state)
		return "", &report
	}
	return html, nil
}
