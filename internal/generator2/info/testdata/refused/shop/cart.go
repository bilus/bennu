package shop

import "github.com/bilus/bennu"

type Cart struct {
	bennu.Actor

	items []string
}

func (c *Cart) Add(lv bennu.Ctx, item string, n int) (int, error) { return len(c.items), nil }
func (c *Cart) Check(bennu.Ctx) error                             { return nil }
func (c *Cart) Clear(_ bennu.Ctx)                                 { c.items = nil }
func (c *Cart) Len() int                                          { return len(c.items) }
func (c *Cart) Rename(name string) error                          { return nil }

func (c *Cart) Sum(lv bennu.Ctx, prices ...int) error { return nil }
func (c *Cart) Size(bennu.Ctx) int                    { return 0 }
func (c *Cart) Pair(bennu.Ctx) (int, int, error)      { return 0, 0, nil }
func (c *Cart) PID(bennu.Ctx) (string, error)         { return "", nil } // refused: conflicts with the field of CartRef
func (c *Cart) CastClear(bennu.Ctx) error             { return nil }
func (c *Cart) RefersTo(bennu.Ctx) error              { return nil }
func (c *Cart) Name(bennu.Ctx) (string, error)        { return "", nil } // refused: conflicts with the field of CartRef
