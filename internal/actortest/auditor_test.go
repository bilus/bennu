package actortest_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/internal/actortest"
	"github.com/bilus/bennu/livegen"
)

func TestAnActorSubscribesInItsInitAndABroadcastRunsItsMethod(t *testing.T) {
	f := startAppWithTallyActor(t)
	bennu.RegisterActor(f.app, actortest.NewAuditor)
	auditor, tally := actortest.AuditorRef{Key: "t1"}, actortest.TallyRef{Key: "t1"}
	if seen, err := auditor.Seen(f.lv); err != nil || len(seen) != 0 {
		t.Fatalf("Seen at the start = %v, %v; want no totals", seen, err)
	}
	if _, err := tally.Add(f.lv, 5); err != nil {
		t.Fatal(err)
	}
	if reached, err := tally.Announce(f.lv); err != nil || reached != 1 {
		t.Fatalf("Announce = %d, %v; want 1, the auditor", reached, err)
	}
	if reached, err := (actortest.TallyRef{Key: "t2"}).Announce(f.lv); err != nil || reached != 0 {
		t.Fatalf("Announce of another tally = %d, %v; want 0", reached, err)
	}
	if seen, err := auditor.Seen(f.lv); err != nil || !slices.Equal(seen, []int{5}) {
		t.Fatalf("Seen = %v, %v; want [5]", seen, err)
	}
}

func TestAnActorsFailedInitReachesTheCallerAndLeavesNoSubscriber(t *testing.T) {
	f := startAppWithTallyActor(t)
	bennu.RegisterActor(f.app, actortest.NewAuditor)
	_, err := actortest.AuditorRef{Key: "deaf"}.Seen(f.lv)
	if err == nil || !strings.HasSuffix(err.Error(), "the auditor hears nothing") {
		t.Fatalf("Seen of an auditor with a failed Init = %v; want the error of Init", err)
	}
	if reached, err := (actortest.TallyRef{Key: "deaf"}).Announce(f.lv); err != nil || reached != 0 {
		t.Fatalf("Announce = %d, %v; want 0 subscribers", reached, err)
	}
}

func TestInitIsNoHandler(t *testing.T) {
	f := startAppWithTallyActor(t)
	bennu.RegisterActor(f.app, actortest.NewAuditor)
	_, err := livegen.Call[actortest.Auditor, any](f.lv, "t1", "Init")
	if err == nil || !strings.HasSuffix(err.Error(), "has no handler Init") {
		t.Fatalf("a call of Init = %v; want the error of a missing handler", err)
	}
}
