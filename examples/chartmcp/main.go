// Command chartmcp serves live bar charts as bennu pages.
package main

import (
	"log"
	"net"
	"net/http"
)

func main() {
	// Several copies can run at once, and each keeps its charts in memory,
	// so each copy needs a port of its own.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("chartmcp: live charts on http://%s/charts/{id}", ln.Addr())
	log.Fatal(http.Serve(ln, newPages()))
}
