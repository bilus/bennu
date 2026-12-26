// Package resulttopic holds a topic interface that the generator refuses.
package resulttopic

import "github.com/bilus/bennu"

// Events has a method with a result.
type Events interface {
	bennu.Topic
	Added(lv bennu.Ctx, total int)
	Total(lv bennu.Ctx) (int, error)
}
