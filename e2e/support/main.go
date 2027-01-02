// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/devtool"
	testactor "github.com/bilus/bennu/internal/test/actor"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:4004", "the address to serve on")
	development := flag.Bool("development", false, "serve in development mode")
	restartable := flag.Bool("restartable", false, "exit on POST /restart, for restartable.sh")
	flag.Parse()
	var opts []bennu.AppOption
	if *development {
		opts = append(opts, devtool.Enable())
	}
	app, err := bennu.NewApp(opts...)
	if err != nil {
		log.Fatal(err)
	}
	echo, err := bennu.Spawn(app.Ctx(context.Background()), func() (*Echo, error) {
		return &Echo{}, nil //nolint:exhaustruct_v5 // the runtime fills the embedded Actor
	})
	if err != nil {
		log.Fatal(err)
	}
	counts := &tallies{refs: map[string]testactor.TallyRef{}, echo: echo}
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/hello", helloTree, helloFactory))
	mux.Handle(app.Handler("/counter", counterPageTree, counterFactory))
	mux.Handle(app.Handler("/board", boardPageTree, boardFactory))
	mux.Handle(app.Handler("/walk", walkPageTree, walkFactory))
	mux.Handle(app.Handler("/bar", barPageTree, barFactory))
	mux.Handle(app.Handler("/raw", rawPageTree, rawFactory))
	mux.Handle(app.Handler("/list", listPageTree, listFactory))
	mux.Handle(app.Handler("/list-empty", listPageTree, emptyListFactory))
	mux.Handle(app.Handler("/list-dup", listPageTree, dupListFactory))
	mux.Handle(app.Handler("/rows", rowsPageTree, rowsFactory))
	mux.Handle(app.Handler("/grid", gridPageTree, gridFactory))
	mux.Handle(app.Handler("/cond", condPageTree, condFactory))
	mux.Handle(app.Handler("/cond-edge", condEdgePageTree, condEdgeFactory))
	mux.Handle(app.Handler("/cond-attrs", condAttrsPageTree, condAttrsFactory))
	mux.Handle(app.Handler("/users/{dir}", usersPageTree, usersFactory))
	mux.Handle(app.Handler("/twins/{name}", twinsPageTree, twinsFactory))
	mux.Handle(app.Handler("/tally/{key}", tallyViewTree, counts.factory))
	mux.Handle(app.Handler("/greet", greetPageTree, greeterFactory))
	mux.Handle(app.Handler("/signup", signupPageTree, signupFactory))
	mux.Handle(app.Handler("/signup-on-submit", signupOnSubmitPageTree, signupOnSubmitFactory))
	mux.Handle(app.Handler("/confirmation", confirmationPageTree, confirmationFactory))
	mux.Handle(app.Handler("/assignment", assignmentPageTree, assignmentFactory))
	mux.Handle(app.Handler("/groups", groupsPageTree, groupsFactory))
	mux.Handle(app.Handler("/groups-preset", groupsPageTree, groupsPresetFactory))
	mux.Handle(app.Handler("/radio-places", radioPlacesPageTree, radioPlacesFactory))
	mux.Handle(app.Handler("/checkbox-places", checkboxPlacesPageTree, checkboxPlacesFactory))
	mux.Handle(app.Handler("/input-events", inputEventsPageTree, inputEventsFactory))
	mux.Handle(app.Handler("/chores", choresPageTree, choresFactory))
	mux.Handle(app.Handler("/form-value", formValuePageTree, formValueFactory))
	mux.Handle(app.Handler("/escaped-ids", escapedIDsPageTree, escapedIDsFactory))
	mux.Handle(app.Handler("/paths", pathsPageTree, pathsFactory))
	mux.Handle(app.Handler("/pager", pagerPageTree, pagerFactory))
	mux.Handle(app.Handler("/books/{book}", pagerPageTree, pagerFactory))
	vault := app.LiveSession("vault")
	mux.Handle(vault.Handler("/vault", helloTree, helloFactory))
	mux.Handle(app.Handler("/dev/probe", devProbePageTree, devProbeFactory))
	mux.Handle(app.Handler("/dev/crash", devProbePageTree, devCrashFactory))
	mux.Handle(app.Handler("/dev/join-crash", devProbePageTree, devJoinCrashFactory))
	mux.Handle(app.Assets())
	mux.Handle(app.Socket())
	if *restartable {
		mux.HandleFunc("POST /restart", restart)
	}
	log.Printf("fixture server on http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

// restart answers with 204 and exits after 100 ms to let the response
// complete before restartable.sh starts the next server process.
func restart(w http.ResponseWriter, _ *http.Request) {
	time.AfterFunc(100*time.Millisecond, func() { os.Exit(0) })
	w.WriteHeader(http.StatusNoContent)
}
