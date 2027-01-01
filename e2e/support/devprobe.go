// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package main

import (
	"github.com/bilus/bennu"
)

// devProbe provides warning and panic handlers for the test page.
type devProbe struct {
	Left int

	failsJoin bool
}

// Warn records a low-stock warning with the remaining item count.
func (p *devProbe) Warn(lv bennu.Ctx) { lv.Warn("low stock", "left", p.Left) }

// Take removes one item.
func (p *devProbe) Take(lv bennu.Ctx) { p.Left-- }

// Boom panics with the test value "boom".
func (p *devProbe) Boom(lv bennu.Ctx) { panic("boom") }

// devProbeFactory creates a probe with two items.
func devProbeFactory() (*devProbe, error) { return &devProbe{Left: 2}, nil }

// OnMount records the warning "mounted", and panics with "connected mount boom" in a join that fails.
func (p *devProbe) OnMount(lv bennu.Ctx, _ bennu.Params) error {
	if p.failsJoin && lv.Connected() {
		panic("connected mount boom")
	}
	lv.Warn("mounted")
	return nil
}

// devCrashFactory crashes the page's dead render with a "factory boom" panic.
func devCrashFactory() (*devProbe, error) { panic("factory boom") }

// devJoinCrashFactory creates a probe whose join alone crashes.
func devJoinCrashFactory() (*devProbe, error) { return &devProbe{Left: 2, failsJoin: true}, nil }
