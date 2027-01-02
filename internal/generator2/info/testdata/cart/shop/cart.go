package shop

import "github.com/bilus/bennu"

type Cart struct {
	bennu.Actor

	items []string
}

func (c *Cart) Add(lv bennu.Ctx, item string, n int) (int, error) { return len(c.items), nil }
func (c *Cart) Check(bennu.Ctx) error                             { return nil }
func (c *Cart) Clear(_ bennu.Ctx)                                 { c.items = nil }
func (c *Cart) OnInit(bennu.Ctx) error                            { return nil }
func (c *Cart) OnMount(bennu.Ctx, bennu.Params) error             { return nil }
func (c *Cart) OnParams(bennu.Ctx, bennu.Params) error            { return nil }
func (c *Cart) OnUnmount(bennu.Ctx)                               {}
func (c *Cart) Len() int                                          { return len(c.items) }
func (c *Cart) Rename(name string) error                          { return nil }

func (c *Cart) OnActorNameConflict(bennu.Ctx, bennu.ActorNameConflict) {}
