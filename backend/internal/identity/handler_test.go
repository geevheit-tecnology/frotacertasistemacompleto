package identity

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/frotacerta/frotacerta/backend/internal/platform/httpapi"
)

func TestLoginInputAndHTTPRateLimit(t *testing.T) {
	for _, tt := range []struct {
		name, body, content string
		status              int
	}{
		{"missing_fields", "{}", "application/json", 422},
		{"malformed", "{", "application/json", 400},
		{"unknown_field", `{"admin":true}`, "application/json", 400},
		{"trailing_json", "{} {}", "application/json", 400},
		{"wrong_type", `{"email":42}`, "application/json", 400},
		{"wrong_content", "{}", "text/plain", 400},
		{"too_large", `{"email":"` + strings.Repeat("x", 17000) + `"}`, "application/json", 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := httpapi.New(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, NewHandler(nil).Register)
			r := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", tt.content)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tt.status {
				t.Fatalf("got %d: %s", w.Code, w.Body.String())
			}
		})
	}
	h := httpapi.New(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, NewHandler(nil).Register)
	for i := 0; i < 21; i++ {
		r := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Forwarded-For", strings.Repeat("x", i))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		expected := 422
		if i == 20 {
			expected = 429
		}
		if w.Code != expected {
			t.Fatalf("rate limit expected %d got %d", expected, w.Code)
		}
	}
}
