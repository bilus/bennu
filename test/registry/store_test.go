package registry_test

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
	testregistry "github.com/bilus/bennu/test/registry"
)

// changeLog collects the changes that a watcher gets, one line each.
type changeLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *changeLog) NodeAdded(node string)   { l.add("node %s", node) }
func (l *changeLog) NodeRemoved(node string) { l.add("no node %s", node) }

func (l *changeLog) ProcessAdded(r bus.Registration) {
	l.add("%s=%s@%d", r.Name, r.Process, r.Revision)
}

func (l *changeLog) ProcessRemoved(name string, revision uint64) { l.add("no %s@%d", name, revision) }

func (l *changeLog) add(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *changeLog) equals(want ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Equal(l.lines, want)
}

var first, second = bus.PID{Node: "here", ID: 1}, bus.PID{Node: "there", ID: 2}

// addProcess registers the process under a free name.
func addProcess(t *testing.T, s *testregistry.Store, name string, process bus.PID) bus.Registration {
	t.Helper()
	r, added, err := s.AddProcess(t.Context(), name, process)
	if err != nil || !added || r.Name != name || r.Process != process {
		t.Fatalf("AddProcess(%s) = %v, %v, %v; want a registration of %v", name, r, added, err, process)
	}
	return r
}

func TestStore_changesPresentRegistrationAlone(t *testing.T) {
	s := testregistry.NewStore()
	old := addProcess(t, s, "door", first)
	if r, added, err := s.AddProcess(t.Context(), "door", second); r != old || added || err != nil {
		t.Fatalf("AddProcess of a taken name = %v, %v, %v; want %v and false", r, added, err, old)
	}
	next, replaced, err := s.ReplaceProcess(t.Context(), old, second)
	if err != nil || !replaced || next.Process != second || next.Revision <= old.Revision {
		t.Fatalf("ReplaceProcess = %v, %v, %v; want %v at a later revision", next, replaced, err, second)
	}
	if r, replaced, err := s.ReplaceProcess(t.Context(), old, first); replaced || err != nil {
		t.Fatalf("ReplaceProcess of an old registration = %v, %v, %v; want false", r, replaced, err)
	}
	if err := s.RemoveProcess(t.Context(), old); err != nil {
		t.Fatal(err)
	}
	if r, _, err := s.AddProcess(t.Context(), "door", first); r != next || err != nil {
		t.Fatalf("after RemoveProcess of an old registration the name has %v, %v; want %v", r, err, next)
	}
	if err := s.RemoveProcess(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	if r, replaced, err := s.ReplaceProcess(t.Context(), next, first); replaced || err != nil {
		t.Fatalf("ReplaceProcess of a removed registration = %v, %v, %v; want false", r, replaced, err)
	}
	addProcess(t, s, "door", first)
}

func TestStore_RenewNode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		assertNode := func(want bool) {
			t.Helper()
			if got, err := s.HasNode(t.Context(), "here"); got != want || err != nil {
				t.Fatalf("HasNode = %v, %v; want %v", got, err, want)
			}
		}
		renew := func() {
			t.Helper()
			if err := s.RenewNode(t.Context(), "here"); err != nil {
				t.Fatal(err)
			}
		}
		assertNode(false)
		renew()
		time.Sleep(s.NodeTTL() - time.Millisecond)
		renew()
		time.Sleep(s.NodeTTL() - time.Millisecond)
		assertNode(true)
		time.Sleep(2 * time.Millisecond)
		assertNode(false)
		renew()
		if err := s.RemoveNode(t.Context(), "here"); err != nil {
			t.Fatal(err)
		}
		assertNode(false)
	})
}

func TestStore_Watch(t *testing.T) {
	s := testregistry.NewStore()
	if err := s.RenewNode(t.Context(), "here"); err != nil {
		t.Fatal(err)
	}
	a, b := addProcess(t, s, "a", first), addProcess(t, s, "b", first)
	got := new(changeLog)
	stop, err := s.Watch(got)
	if err != nil {
		t.Fatal(err)
	}
	present := []string{"node here", "a=<here.1>@1", "b=<here.1>@2"}
	if !got.equals(present...) {
		t.Fatalf("Watch returned after %v; want %v", got.lines, present)
	}
	resume := s.PauseWatchers()
	if _, _, err := s.ReplaceProcess(t.Context(), a, second); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveProcess(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveNode(t.Context(), "here"); err != nil {
		t.Fatal(err)
	}
	if !got.equals(present...) {
		t.Fatalf("a paused watcher got %v", got.lines)
	}
	resume()
	all := append(present, "a=<there.2>@3", "no b@4", "no node here")
	test.AssertEventually(t, func() bool { return got.equals(all...) }, "the three later changes in order")
	stop()
}
