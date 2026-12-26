package shop

import (
	"fmt"
	"time"

	"github.com/bilus/bennu"

	"emit.test/shop/status"
)

type Cart struct {
	bennu.Actor

	items int
}

func NewCart(bennu.Ctx, string) (*Cart, error) { return &Cart{}, nil }

func (c *Cart) Add(lv bennu.Ctx, item string, n int) (int, error) {
	c.items += n
	return c.items, nil
}

func (c *Cart) Check(bennu.Ctx) error {
	return fmt.Errorf("the cart %s holds %d items", c.Key(), c.items)
}

func (c *Cart) Clear(_ bennu.Ctx) { c.items = 0 }

func (c *Cart) Hold(bennu.Ctx, time.Duration, int) (time.Duration, error) { return time.Minute, nil }

func (c *Cart) Tag(lv bennu.Ctx, ref string) (string, error) { return "tag " + ref, nil }

func (c *Cart) Wait(lv bennu.Ctx, err string, time int) (time.Duration, error) { return 0, nil }

func (c *Cart) Audit(bennu.Ctx) status.Err { return nil }
