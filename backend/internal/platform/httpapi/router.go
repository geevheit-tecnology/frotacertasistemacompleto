package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Readiness interface{ Ready(context.Context) error }
type APIError struct {
	Error ErrorDetail `json:"error"`
}
type ErrorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
func WriteError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	WriteJSON(w, status, APIError{Error: ErrorDetail{Code: code, Message: message, RequestID: middleware.GetReqID(r.Context())}})
}

func New(log *slog.Logger, db Readiness, modules ...func(chi.Router)) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			started := time.Now()
			wrapped := middleware.NewWrapResponseWriter(w, req.ProtoMajor)
			defer func() {
				log.Info("http_request", "request_id", middleware.GetReqID(req.Context()), "method", req.Method, "path", req.URL.Path, "status", wrapped.Status(), "duration_ms", time.Since(started).Milliseconds())
			}()
			next.ServeHTTP(wrapped, req)
		})
	})
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			defer func() {
				if recover() != nil {
					log.Error("request_panic", "request_id", middleware.GetReqID(req.Context()))
					WriteError(w, req, 500, "internal_error", "Erro interno do servidor.")
				}
			}()
			w.Header().Set("X-Request-ID", middleware.GetReqID(req.Context()))
			next.ServeHTTP(w, req)
		})
	})
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		WriteError(w, req, 404, "not_found", "Rota não encontrada.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		WriteError(w, req, 405, "method_not_allowed", "Método não permitido.")
	})
	r.Get("/health", func(w http.ResponseWriter, req *http.Request) {
		WriteJSON(w, 200, map[string]string{"status": "ok", "service": "frotacerta-api"})
	})
	r.Get("/ready", func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if db == nil || db.Ready(ctx) != nil {
			WriteError(w, req, 503, "database_unavailable", "Banco indisponível ou migrations pendentes.")
			return
		}
		WriteJSON(w, 200, map[string]string{"status": "ready", "service": "frotacerta-api"})
	})
	for _, register := range modules {
		register(r)
	}
	return r
}
