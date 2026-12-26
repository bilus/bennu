// This file holds a handler of Cart in a second file, which names the import of time explicitly.
package shop

import (
	time "time"

	"github.com/bilus/bennu"
)

func (c *Cart) Later(bennu.Ctx, time.Duration) error { return nil }
