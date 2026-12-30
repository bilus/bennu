// Command counters-actors serves counters whose counts outlast their pages.
//
// Each counter is an actor. A page of /counters/{id} holds a copy of the
// count alone, so a reload, a second tab or a lost connection shows the
// same count. Open http://127.0.0.1:4008/ for a new counter.
package main

import (
	"log"
	"net/http"
)

func main() {
	pages, err := newCounters()
	if err != nil {
		log.Fatal(err)
	}
	log.Fatal(http.ListenAndServe("127.0.0.1:4008", pages)) //nolint:gosec // an example for a developer's own machine
}
