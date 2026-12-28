// This file holds handlers of Cart whose imports share a name with an identifier of a proxy method.
package shop

import (
	arg1 "time"
	ref "time"

	"github.com/bilus/bennu"
)

func (c *Cart) Pause(bennu.Ctx, ref.Duration) (ref.Duration, error) { return 0, nil }

func (c *Cart) Rest(bennu.Ctx, arg1.Duration) (arg1.Duration, error) { return 0, nil }
