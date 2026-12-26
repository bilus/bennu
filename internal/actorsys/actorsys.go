// Package actorsys holds the types shared by actor code and the engines that run it.
package actorsys

// ActorAddress names one actor by its spec's name and its key.
type ActorAddress struct{ Spec, Key string }
