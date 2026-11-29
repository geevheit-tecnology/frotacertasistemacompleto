package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerRoutes(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://fleet:local_only@127.0.0.1:25432/frotacerta_v2?sslmode=disable")
	t.Setenv("JWT_SECRET", strings.Repeat("local-test-", 4))
	for _, tc := range []struct {
		path string
		code int
	}{
		{"/health", http.StatusOK},
		{"/api/index?__frotacerta_path=/health", http.StatusOK},
		{"/api/index?__frotacerta_path=/api/v1/vehicles&limit=2", http.StatusUnauthorized},
		{"/not-found", http.StatusNotFound},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			Handler(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if w.Code != tc.code {
				t.Fatalf("HTTP %d, esperado %d: %s", w.Code, tc.code, w.Body.String())
			}
		})
	}
}
