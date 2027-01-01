// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package main

// paths reaches one component by two routes.
type paths struct {
	Box pathBox
}

// pathBox holds the component of both routes.
type pathBox struct {
	Inner tick
}

// pathsFactory creates a state with a tick at 0.
func pathsFactory() (*paths, error) { return &paths{}, nil }
