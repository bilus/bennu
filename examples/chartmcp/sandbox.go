package main

import (
	"net/http"
	"net/url"
	"strings"
)

// admitSandbox lets Claude's sandboxed view use the page server: the view may
// read pages across origins, and its socket passes bennu's same-origin check.
//
// TODO(bilus): replace it with an allowed-origins option of bennu's App.Socket.
func admitSandbox(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); isSandbox(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			r.Header.Set("Origin", "http://"+r.Host)
		}
		next.ServeHTTP(w, r)
	})
}

// isSandbox reports whether origin is a Claude MCP Apps sandbox, which
// Claude serves from a subdomain of claudemcpcontent.com.
func isSandbox(origin string) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Scheme == "https" && strings.HasSuffix(u.Hostname(), ".claudemcpcontent.com")
}
