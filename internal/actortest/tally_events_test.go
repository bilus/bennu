//go:build acceptance

package actortest_test

import (
	"testing"

	"github.com/bilus/bennu/internal/actortest"
)

func TestATopicCallWithoutSubscribersReachesNone(t *testing.T) {
	f := startAppWithTallyActor(t)
	reached, err := actortest.TallyRef{Key: "a"}.Announce(f.lv)
	if err != nil || reached != 0 {
		t.Fatalf("Announce = %d, %v; want 0", reached, err)
	}
}
