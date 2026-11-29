package main

import (
	transport "dreamecho.local/core/internal/operations/transport/http"
	"net/http"
)

// Both player and Studio hosts share this exact route. Authentication remains
// in the AUTHOR handler; all other endpoints retain their existing admission.
func mountAuthorCapabilityRoute(fallback http.Handler, author http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == transport.AuthorCapabilityQuotePath {
			author.ServeHTTP(w, r)
			return
		}
		fallback.ServeHTTP(w, r)
	})
}
