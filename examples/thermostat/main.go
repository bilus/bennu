// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package main

import (
    "log"
    "net/http"

    "github.com/bilus/bennu"
)

func main() {
    app, err := bennu.NewApp()
    if err != nil {
        log.Fatal(err)
    }

    mux := http.NewServeMux()
    mux.Handle(app.Handler("/thermostat", thermostatPageTree, thermostatFactory))
	mux.Handle(app.Handler("/houses/{house}/thermostat", thermostatPageTree,
		houseThermostatFactory))
	mux.Handle(app.Handler("/my/thermostat", thermostatPageTree, userThermostatFactory,
		bennu.WithSession(func(req *http.Request) (map[string]string, error) {
			c, err := req.Cookie("user")
			if err != nil {
				return nil, nil // no cookie, no session: the mount rejects the page
			}
			return map[string]string{"user": c.Value}, nil
		})))
	mux.Handle(app.Handler("/my/houses/{house}/thermostat", thermostatPageTree,
		userHouseThermostatFactory, bennu.WithSession(readSession)))
    mux.Handle(app.Assets())
    mux.Handle(app.Socket())

    log.Fatal(http.ListenAndServe("127.0.0.1:4000", mux))
}
