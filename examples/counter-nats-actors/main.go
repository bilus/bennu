// Command counter-nats-actors serves counters that each run as one actor in a cluster of three replicas.
//
// A page calls the counter's actor on whichever replica it runs. If that replica
// ends, a click starts the actor on the page's own replica. The NATS servers need up
// to 8 seconds to agree without the lost one, and the page says when a click failed.
// After a crash the actor's name stays taken for 30 seconds.
//
// Each replica runs its own NATS server, and the three servers together store
// which process has which name. Run "make run" to start all three and open one
// counter in a page of each. By hand, run "make generate" once, start them in
// three terminals and open http://127.0.0.1:4030/ and the same counter on the
// ports 4031 and 4032:
//
//	go run . -replica 0
//	go run . -replica 1
//	go run . -replica 2
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/bilus/bennu"
	bennunats "github.com/bilus/bennu-nats"
	_ "github.com/bilus/bennu-nats/embedded"
	"github.com/bilus/bennu/pkg/bus"
)

// replicaCount is the smallest number of NATS servers that can store the names.
const replicaCount = 3

func main() {
	replica := flag.Int("replica", 0, "the number of this replica: 0, 1 or 2")
	storeDir := flag.String("store", filepath.Join(os.TempDir(), "counter-nats-actors"), "the directory for the files of the NATS servers")
	flag.Parse()
	if err := serve(*replica, *storeDir); err != nil {
		log.Fatal(err)
	}
}

// serve runs the replica until an interrupt or a request to terminate.
func serve(replica int, storeDir string) error {
	if replica < 0 || replica >= replicaCount {
		return fmt.Errorf("the replica %d is not one of 0 to %d", replica, replicaCount-1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cluster := newCluster(replica, storeDir)
	transport, err := bennunats.Serve(cluster)
	if err != nil {
		return fmt.Errorf("start the NATS server: %w", err)
	}
	defer transport.Close()
	store, err := bennunats.NewRegistryStore(ctx, transport) // waits for the other replicas
	if err != nil {
		return fmt.Errorf("open the registry: %w", err)
	}
	app, err := bennu.NewApp(bennu.WithBus(bus.Network(transport)), bennu.WithRegistry(bus.NetworkRegistry(store)))
	if err != nil {
		return fmt.Errorf("start the application: %w", err)
	}
	// Stop frees the names of this replica's counters, so another replica can start them at once.
	defer func() {
		if err := app.Stop(); err != nil {
			log.Print(err)
		}
	}()

	addr := fmt.Sprintf("127.0.0.1:%d", 4030+replica)
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- http.ListenAndServe(addr, newCounters(app, cluster.Server)) //nolint:gosec // an example for a developer's own machine
	}()
	log.Printf("%s serves http://%s/", cluster.Server, addr)
	select {
	case err := <-serveErr:
		return fmt.Errorf("serve the pages: %w", err)
	case <-ctx.Done():
		return nil
	}
}

// newCluster returns the NATS cluster as the replica sees it.
func newCluster(replica int, storeDir string) bennunats.Cluster {
	address := func(replica int) string { return fmt.Sprintf("127.0.0.1:%d", 4330+replica) }
	name := fmt.Sprintf("replica-%d", replica)
	cluster := bennunats.Cluster{Name: "counters", Listen: address(replica), Peers: nil, Server: name, StoreDir: filepath.Join(storeDir, name)}
	for peer := range replicaCount {
		if peer != replica {
			cluster.Peers = append(cluster.Peers, address(peer))
		}
	}
	return cluster
}
