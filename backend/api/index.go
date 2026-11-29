package handler

import (
	"net/http"

	"github.com/frotacerta/frotacerta/backend/server"
)

func Handler(w http.ResponseWriter, r *http.Request) {
	// Keep the original route when the platform dispatches via the function path.
	if path := r.URL.Query().Get("__frotacerta_path"); path != "" {
		r = r.Clone(r.Context())
		r.URL.Path, r.URL.RawPath = path, ""
		query := r.URL.Query()
		query.Del("__frotacerta_path")
		r.URL.RawQuery = query.Encode()
	}
	server.ServeHTTP(w, r)
}
