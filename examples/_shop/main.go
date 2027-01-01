// Command shop serves a walkthrough of nested conditionals and loops.
package main

import (
	"log"
	"net/http"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/devtool"
)

func main() {
	app, err := bennu.NewApp(devtool.Enable())
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/shop", shopPageTree, shopFactory))
	mux.Handle(app.Assets())
	mux.Handle(app.Socket())
	log.Println("serving http://127.0.0.1:4002/shop")
	log.Fatal(http.ListenAndServe("127.0.0.1:4002", mux))
}
