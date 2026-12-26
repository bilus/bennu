package audit

import "github.com/bilus/bennu"

type Log struct {
	bennu.Actor
}

func (l *Log) Note(bennu.Ctx, string) {}
