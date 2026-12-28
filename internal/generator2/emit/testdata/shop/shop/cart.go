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

func NewCart() (*Cart, error) { return &Cart{}, nil }

func (c *Cart) Add(lv bennu.Ctx, item string, n int) (int, error) {
	c.items += n
	return c.items, nil
}

func (c *Cart) Check(bennu.Ctx) error {
	return fmt.Errorf("the cart %v holds %d items", c.PID(), c.items)
}

func (c *Cart) Clear(_ bennu.Ctx) { c.items = 0 }

func (c *Cart) Hold(bennu.Ctx, time.Duration, int) (time.Duration, error) { return time.Minute, nil }

func (c *Cart) Tag(lv bennu.Ctx, ref string) (string, error) { return "tag " + ref, nil }

func (c *Cart) Wait(lv bennu.Ctx, err string, time int) (time.Duration, error) { return 0, nil }

func (c *Cart) Audit(bennu.Ctx) status.Err { return nil }

// Item is a type that a parameter of Read shares its name with.
type Item int

func (c *Cart) Read(lv bennu.Ctx, Item int) (Item, error) { return 0, nil }

func (c *Cart) Mark(lv bennu.Ctx, any string) error { return nil }
