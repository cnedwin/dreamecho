package main

import (
	transport "dreamecho.local/core/internal/operations/transport/http"
	"net/http"
	"strings"
)

func mountImageVideoExecutionRoute(fallback, visual http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, transport.ImageVideoExecutionPrefix) {
			visual.ServeHTTP(w, r)
			return
		}
		fallback.ServeHTTP(w, r)
	})
}
