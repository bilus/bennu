package eventlog_test

import (
	"reflect"
	"testing"

	"github.com/bilus/bennu/internal/eventlog"
)

func TestNewPageMessage_namesMethodOfPageEvents(t *testing.T) {
	entry := rename().Entry
	topic := eventlog.NewPageTopic(entry.ID.Process)
	for _, e := range []eventlog.Loggable{
		eventlog.JoinEntry{Entry: entry},
		rename(),
		eventlog.CallEntry{Entry: entry, Args: "[]"},
		eventlog.CastEntry{Entry: entry, Args: "[]"},
		eventlog.ServerEventEntry{Entry: entry},
	} {
		m := eventlog.NewPageMessage(e)
		params, ok := topic.Params(m.Name)
		if want := []reflect.Type{reflect.TypeOf(e)}; !ok || !reflect.DeepEqual(params, want) {
			t.Errorf("the topic's method %q takes %v; want %v", m.Name, params, want)
		}
		if want := []any{e}; !reflect.DeepEqual(m.Args, want) {
			t.Errorf("%s has the arguments %v; want %v", m.Name, m.Args, want)
		}
	}
}
