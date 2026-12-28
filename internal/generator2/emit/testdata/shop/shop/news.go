// News is a topic, whose Topic type shares the file's proxy with no actor.
package shop

import "github.com/bilus/bennu"

type News interface {
	bennu.Topic
	Added(lv bennu.Ctx, item string, topic int)
	Updated(lv bennu.Ctx, News int)
}
