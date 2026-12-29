// Command chartmcp is an MCP server whose tools show bar charts and change
// them, and it serves each chart as a live bennu page.
//
// An MCP host starts it over stdio, so everything it logs goes to stderr.
package main

import (
	"context"
	"log"
	"net"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	// A host can start several copies, and each keeps its charts in memory,
	// so each copy needs a port of its own.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	p, err := newPages()
	if err != nil {
		log.Fatal(err)
	}
	pageOrigin := "http://" + ln.Addr().String()
	log.Printf("chartmcp: live charts on %s/charts/{id}", pageOrigin)
	go func() { log.Printf("chartmcp: pages: %v", http.Serve(ln, p)) }()
	if err := newMCPServer(p, pageOrigin).Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
