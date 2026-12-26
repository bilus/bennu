// Code generated from BOOK.org by make tangle. DO NOT EDIT.

// Command bennu writes the Go files for the templates and the actors under its paths.
package main

import (
	"log"
	"os"

	"github.com/bilus/bennu/internal/generator"
	"github.com/bilus/bennu/internal/generator2"
	"github.com/bilus/bennu/internal/transform"
)

func main() {
	log.SetFlags(0)
	paths := os.Args[1:]
	if len(paths) == 0 {
		paths = []string{"."}
	}
	for _, path := range paths {
		if err := generator.Generate(path, transform.Default()...); err != nil {
			log.Fatalf("bennu: %v", err)
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			continue // a template file alone; actors are generated for a directory
		}
		if err := generator2.GenerateActors(path); err != nil {
			log.Fatalf("bennu: %v", err)
		}
	}
}
