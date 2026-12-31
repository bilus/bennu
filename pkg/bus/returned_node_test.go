package bus_test

import (
	"testing"
	"testing/synctest"

	testregistry "github.com/bilus/bennu/test/registry"
)

func TestNetworkRegistry_Join_renewsExpiredNodeAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testregistry.NewStore()
		join(t, s, "here")
		if err := s.RemoveNode(t.Context(), "here"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if known, err := s.HasNode(t.Context(), "here"); !known || err != nil {
			t.Fatalf("HasNode = %v, %v; want the record again without a wait", known, err)
		}
	})
}
