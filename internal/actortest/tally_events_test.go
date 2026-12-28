package actortest_test

import "testing"

func TestTallyRef_Announce_zeroWithoutSubscribers(t *testing.T) {
	f := startApp(t)
	reached, err := f.spawnTally(t, "a").Announce(f.lv)
	if err != nil || reached != 0 {
		t.Fatalf("Announce = %d, %v; want 0", reached, err)
	}
}
