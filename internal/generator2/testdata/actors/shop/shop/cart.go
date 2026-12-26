package shop

import "github.com/bilus/bennu"

type Cart struct {
	bennu.Actor

	items int
}

func (c *Cart) Add(_ bennu.Ctx, n int) (int, error) {
	c.items += n
	return c.items, nil
}
