// Command counters-nats serves counters shared by several replicas of the program.
//
// Each replica runs its own NATS server and joins the others, so no separate
// server is needed. A click in a page of one replica shows in the pages of all.
//
// Run "make run" to start two replicas and open one counter in a page of each.
// By hand, run "make generate" once, start them and open
// http://127.0.0.1:4020/ and the same counter on port 4021:
//
//	go run . -addr 127.0.0.1:4020 -cluster 127.0.0.1:4320
//	go run . -addr 127.0.0.1:4021 -cluster 127.0.0.1:4321 -peers 127.0.0.1:4320
package main

import (
	"flag"
	"log"
	"net/http"
	"strings"

	"github.com/bilus/bennu"
	bennunats "github.com/bilus/bennu-nats"
	_ "github.com/bilus/bennu-nats/embedded"
	"github.com/bilus/bennu/pkg/bus"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:4020", "the address of the pages")
	cluster := flag.String("cluster", "127.0.0.1:4320", "the address that the other replicas connect to")
	peers := flag.String("peers", "", "the cluster addresses of other replicas, separated by commas")
	flag.Parse()

	transport, err := bennunats.Serve(bennunats.Cluster{Name: "counters", Listen: *cluster, Peers: strings.FieldsFunc(*peers, isComma)})
	if err != nil {
		log.Fatal(err)
	}
	defer transport.Close()
	app, err := bennu.NewApp(bennu.WithBus(bus.Network(transport)))
	if err != nil {
		log.Fatal(err)
	}
	log.Fatal(http.ListenAndServe(*addr, newCounters(app))) //nolint:gosec // an example for a developer's own machine
}

func isComma(r rune) bool { return r == ',' }
