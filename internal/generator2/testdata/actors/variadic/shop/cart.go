package shop

import "github.com/bilus/bennu"

type Cart struct {
	bennu.Actor
}

func (c *Cart) Sum(_ bennu.Ctx, ns ...int) (int, error) { return len(ns), nil }
