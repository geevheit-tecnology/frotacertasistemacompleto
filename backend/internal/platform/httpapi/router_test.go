package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeDB struct {
	err          error
	panicOnCheck bool
}

func (f fakeDB) Ready(context.Context) error {
	if f.panicOnCheck {
		panic("private database details")
	}
	return f.err
}
func TestRoutes(t *testing.T) {
	for _, tt := range []struct {
		name, method, path string
		db                 Readiness
		status             int
		code               string
	}{
		{"health_without_db", "GET", "/health", nil, 200, ""},
		{"ready", "GET", "/ready", fakeDB{}, 200, ""},
		{"db_down", "GET", "/ready", fakeDB{err: errors.New("password=private")}, 503, "database_unavailable"},
		{"nil_db", "GET", "/ready", nil, 503, "database_unavailable"},
		{"not_found", "GET", "/api/v1/unknown", nil, 404, "not_found"},
		{"wrong_method", "POST", "/health", nil, 405, "method_not_allowed"},
		{"panic", "GET", "/ready", fakeDB{panicOnCheck: true}, 500, "internal_error"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(tt.method, tt.path, nil)
			w := httptest.NewRecorder()
			New(slog.New(slog.NewTextHandler(io.Discard, nil)), tt.db).ServeHTTP(w, r)
			if w.Code != tt.status {
				t.Fatalf("got %d: %s", w.Code, w.Body.String())
			}
			if w.Header().Get("X-Request-ID") == "" {
				t.Fatal("missing request id")
			}
			if !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
				t.Fatal("expected json")
			}
			if tt.code != "" {
				var body APIError
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body.Error.Code != tt.code || body.Error.RequestID == "" {
					t.Fatalf("bad error: %+v", body)
				}
				if strings.Contains(w.Body.String(), "private") {
					t.Fatal("private details leaked")
				}
			}
		})
	}
}
