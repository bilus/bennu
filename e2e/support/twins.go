// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package main

import (
	"github.com/bilus/bennu"
	"github.com/bilus/bennu/stream"
)

// twins is the page state of /twins, two streams under one name.
type twins struct {
	First  *stream.Stream[string]
	Second *stream.Stream[string]
}

func twinsFactory() (*twins, error) { return &twins{}, nil }

// OnMount fills both streams under the name from the path.
func (t *twins) OnMount(_ bennu.Ctx, p bennu.Params) error {
	*t = *newTwins(p.PathValue("name"))
	return nil
}

// newTwins returns two streams under the name, with two letters each.
func newTwins(name string) *twins {
	t := &twins{First: stream.New(name, letter), Second: stream.New(name, letter)}
	t.First.Reset([]string{"a", "b"})
	t.Second.Reset([]string{"c", "d"})
	return t
}

// letter returns a letter as its own key.
func letter(l string) any { return l }

// ResetFirst resets the first stream to its letters.
func (t *twins) ResetFirst(lv bennu.Ctx) {
	t.First.Reset([]string{"a", "b"})
}
