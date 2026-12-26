package shop

import "github.com/bilus/bennu"

type News interface {
	bennu.Topic
	Added(lv bennu.Ctx, item string, n int)
	Len() int
}
