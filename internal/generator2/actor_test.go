package generator2_test

import (
	"os"
	"testing"

	"github.com/bilus/bennu/internal/generator2"
)

func TestActorSources_testactorProxiesCurrent(t *testing.T) {
	sources, err := generator2.ActorSources("../test/actor")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tally_proxy.go", "tally_events_proxy.go"} {
		want, err := os.ReadFile("../test/actor/" + name) //nolint:gosec // The names are the two constants above.
		if err != nil {
			t.Fatal(err)
		}
		if got := sources[name]; got != string(want) {
			t.Fatalf("%s is out of date; run make generate\n%s", name, got)
		}
	}
}

func TestActorSources_errorOnTopicMethodWithResult(t *testing.T) {
	_, err := generator2.ActorSources("testdata/actors/resulttopic")
	const want = "testdata/actors/resulttopic/events.go:10:2: topic method Total has a result"
	if err == nil || err.Error() != want {
		t.Fatalf("ActorSources = %v; want %s", err, want)
	}
}
