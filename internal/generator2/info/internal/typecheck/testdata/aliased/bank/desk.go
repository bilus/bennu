// This file declares a handler on an alias of its actor, a method without a receiver, and a line directive.
package bank

import "github.com/bilus/bennu"

//line ../elsewhere.go:1
type Desk struct {
	bennu.Actor
}

type Counter = Desk

func (c *Counter) Open(bennu.Ctx) {}

func () Lost() {}
