// This file holds a topic, an interface without the marker, and a struct that embeds the marker.
package bank

import (
	"time"

	"github.com/bilus/bennu"
)

type News interface {
	bennu.Topic
	Opened(lv bennu.Ctx, at time.Time)
	closed(lv bennu.Ctx)
}

type Reader interface {
	Opened(lv bennu.Ctx, at time.Time)
}

type Board struct {
	bennu.Topic
}
