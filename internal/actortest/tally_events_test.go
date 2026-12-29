package actortest_test

import "testing"

func TestTallyRef_Announce_noErrorWithoutSubscribers(t *testing.T) {
	f := startApp(t)
	if _, err := f.spawnTally(t, "a").Announce(f.lv); err != nil {
		t.Fatalf("Announce = %v; want no error", err)
	}
}
