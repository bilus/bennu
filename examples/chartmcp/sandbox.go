package main

import (
	"net/http"
	"net/url"
	"strings"
)

// admitSandbox lets a host's sandboxed view use the page server: the view may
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

// sandboxDomains holds the domains that serve MCP App views: Claude's and
// the Codex desktop app's.
var sandboxDomains = []string{"claudemcpcontent.com", "web-sandbox.oaiusercontent.com"}

// isSandbox reports whether origin is an MCP Apps sandbox of Claude or Codex.
func isSandbox(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" {
		return false
	}
	for _, domain := range sandboxDomains {
		if u.Hostname() == domain || strings.HasSuffix(u.Hostname(), "."+domain) {
			return true
		}
	}
	return false
}
