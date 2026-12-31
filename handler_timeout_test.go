package bennu_test

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bilus/bennu"
)

func TestWithPageHandlerTimeout(t *testing.T) {
	for _, c := range []struct {
		name    string
		options []bennu.AppOption
		want    time.Duration
	}{
		{"default", nil, 60 * time.Second},
		{"shorter", []bennu.AppOption{bennu.WithPageHandlerTimeout(5 * time.Second)}, 5 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				desk := openPipedDesk(t, c.options...)
				start := time.Now()
				if err := desk.wait(); err != nil {
					t.Fatal(err)
				}
				// NOTE: Without this heartbeat the limit for a silent connection would pass at the same moment.
				time.Sleep(time.Second)
				send(t, desk.conn, heartbeat)
				desk.read(t, `"phoenix"`)
				// NOTE: The client of a page joins again after phx_error.
				desk.read(t, "phx_error")
				if ran := time.Since(start); ran != c.want {
					t.Errorf("the page ended after %v; want %v", ran, c.want)
				}
				if err := desk.rename("late"); !errors.Is(err, bennu.ErrNoProcess) {
					t.Errorf("a cast to the ended page = %v; want ErrNoProcess", err)
				}
			})
		})
	}
}

func TestWithPageHandlerTimeout_zeroSetsNoLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := openPipedDesk(t, bennu.WithPageHandlerTimeout(0))
		if err := desk.wait(); err != nil {
			t.Fatal(err)
		}
		desk.sendHeartbeats(t, 10)
		if err := desk.rename("queued"); err != nil {
			t.Fatalf("a cast to the page, whose handler runs for 10 minutes = %v", err)
		}
	})
}
