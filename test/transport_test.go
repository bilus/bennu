package test_test

import (
	"slices"
	"testing"

	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

var _ bus.Transport = (*test.Transport)(nil)

func TestTransport_Publish_reachesSubscribedPeersUntilUnsubscribe(t *testing.T) {
	first := test.NewTransport()
	second, third := first.Peer(), first.Peer()
	got := map[string][]string{}
	take := func(who string) func([]byte) {
		return func(payload []byte) { got[who] = append(got[who], string(payload)) }
	}
	for who, peer := range map[string]*test.Transport{"first": first, "second": second} {
		if _, err := peer.Subscribe("news", take(who)); err != nil {
			t.Fatal(err)
		}
	}
	unsubscribe, err := third.Subscribe("news", take("third"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := third.Subscribe("sport", take("third on another subject")); err != nil {
		t.Fatal(err)
	}
	if err := first.Publish("news", []byte("one")); err != nil {
		t.Fatal(err)
	}
	unsubscribe()
	if err := first.Publish("news", []byte("two")); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"second": {"one", "two"}, "third": {"one"}}
	if len(got) != 2 || !slices.Equal(got["second"], want["second"]) || !slices.Equal(got["third"], want["third"]) {
		t.Fatalf("the transports received %v; want %v, and nothing for the publisher", got, want)
	}
}
