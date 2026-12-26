package shop

import "github.com/bilus/bennu"

type News interface {
	bennu.Topic
	Total(lv bennu.Ctx) (int, error)
	Sum(lv bennu.Ctx, prices ...int)
	Name(lv bennu.Ctx)
	Subscribe(lv bennu.Ctx)
}

type Quiet interface {
	bennu.Topic
	Len() int
}
