package actor_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bilus/bennu"
	testactor "github.com/bilus/bennu/internal/test/actor"
	"github.com/bilus/bennu/livegen"
)

func (f fixture) spawnAuditor(tally string) (testactor.AuditorRef, error) {
	return bennu.Spawn(f.lv, func() (*testactor.Auditor, error) { return testactor.NewAuditor(tally), nil }) //nolint:wrapcheck // the test reads the error as it is
}

func TestAuditor_Init_subscribesToTally(t *testing.T) {
	f := startApp(t)
	auditor, err := f.spawnAuditor("t1")
	if err != nil {
		t.Fatal(err)
	}
	tally := f.spawnTally(t, "t1")
	if seen, err := auditor.Seen(f.lv); err != nil || len(seen) != 0 {
		t.Fatalf("Seen at the start = %v, %v; want no totals", seen, err)
	}
	if _, err := tally.Add(f.lv, 5); err != nil {
		t.Fatal(err)
	}
	// NOTE: The second tally announces its total 0 on another topic, which the auditor must not see.
	for _, announcer := range []testactor.TallyRef{tally, f.spawnTally(t, "t2")} {
		if _, err := announcer.Announce(f.lv); err != nil {
			t.Fatal(err)
		}
	}
	if seen, err := auditor.Seen(f.lv); err != nil || !slices.Equal(seen, []int{5}) {
		t.Fatalf("Seen = %v, %v; want [5]", seen, err)
	}
}

func TestAuditor_Init_errorFailsSpawn(t *testing.T) {
	f := startApp(t)
	_, err := f.spawnAuditor("deaf")
	if err == nil || !strings.HasSuffix(err.Error(), "the auditor hears nothing") {
		t.Fatalf("Spawn of an auditor with a failed OnInit = %v; want the error of OnInit", err)
	}
}

func TestAuditor_Init_isNoHandler(t *testing.T) {
	f := startApp(t)
	auditor, err := f.spawnAuditor("t1")
	if err != nil {
		t.Fatal(err)
	}
	_, err = livegen.Call[any](f.lv, livegen.NewActorAddress[testactor.Auditor](auditor.PID, ""), "OnInit")
	if !errors.Is(err, bennu.ErrBadCall) || !strings.Contains(err.Error(), "has no handler OnInit") {
		t.Fatalf("a call of OnInit = %v; want the error of a missing handler", err)
	}
}
