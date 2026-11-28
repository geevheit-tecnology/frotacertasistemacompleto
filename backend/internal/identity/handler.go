package identity

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/frotacerta/frotacerta/backend/internal/platform/httpapi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type principalKey struct{}
type window struct {
	start time.Time
	count int
}
type Handler struct {
	s        *Service
	mu       sync.Mutex
	attempts map[string]window
}

func NewHandler(s *Service) *Handler { return &Handler{s: s, attempts: map[string]window{}} }
func (h *Handler) Register(r chi.Router) {
	r.Route("/api/v1/auth", func(r chi.Router) {
		r.With(h.throttle).Post("/login", h.login)
		r.With(h.throttle).Post("/refresh", h.refresh)
		r.Group(func(r chi.Router) {
			r.Use(h.Authenticate)
			r.Get("/me", func(w http.ResponseWriter, r *http.Request) { httpapi.WriteJSON(w, 200, RequestPrincipal(r).User) })
			r.Post("/logout", func(w http.ResponseWriter, r *http.Request) {
				if e := h.s.Logout(r.Context(), RequestPrincipal(r)); e != nil {
					WriteFault(w, r, e)
					return
				}
				w.WriteHeader(204)
			})
		})
	})
	r.Group(func(r chi.Router) {
		r.Use(h.Authenticate)
		r.Get("/api/v1/profiles", func(w http.ResponseWriter, r *http.Request) {
			httpapi.WriteJSON(w, 200, map[string]any{"data": h.s.Profiles()})
		})
		r.Get("/api/v1/users", h.users)
		r.Post("/api/v1/users", h.saveUser)
		r.Get("/api/v1/users/{id}", h.user)
		r.Put("/api/v1/users/{id}", h.saveUser)
		r.Get("/api/v1/branches", h.branches)
		r.Post("/api/v1/branches", h.saveBranch)
		r.Get("/api/v1/branches/{id}", h.branch)
		r.Put("/api/v1/branches/{id}", h.saveBranch)
	})
}
func WriteFault(w http.ResponseWriter, r *http.Request, err error) {
	f := fault(err)
	httpapi.WriteError(w, r, f.Status, f.Code, f.Message)
}
func DecodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	content := strings.Split(r.Header.Get("Content-Type"), ";")[0]
	if content != "application/json" {
		httpapi.WriteError(w, r, 400, "invalid_json", "Envie um objeto JSON válido.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		httpapi.WriteError(w, r, 400, "invalid_json", "Envie um objeto JSON válido com os campos previstos.")
		return false
	}
	if e := d.Decode(new(any)); e != io.EOF {
		httpapi.WriteError(w, r, 400, "invalid_json", "Envie apenas um objeto JSON.")
		return false
	}
	return true
}
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !DecodeJSON(w, r, &in) {
		return
	}
	if in.Email == "" || len(in.Email) > 254 || len(in.Password) == 0 || len(in.Password) > 72 {
		WriteFault(w, r, ErrValidation)
		return
	}
	pair, e := h.s.Login(r.Context(), in.Email, in.Password)
	if e != nil {
		WriteFault(w, r, e)
		return
	}
	httpapi.WriteJSON(w, 200, pair)
}
func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !DecodeJSON(w, r, &in) {
		return
	}
	if len(in.RefreshToken) > 200 {
		WriteFault(w, r, ErrCredentials)
		return
	}
	pair, e := h.s.Refresh(r.Context(), in.RefreshToken)
	if e != nil {
		WriteFault(w, r, e)
		return
	}
	httpapi.WriteJSON(w, 200, pair)
}
func (h *Handler) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) > 4096 {
			WriteFault(w, r, ErrCredentials)
			return
		}
		p, e := h.s.Authenticate(r.Context(), parts[1])
		if e != nil {
			WriteFault(w, r, e)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	})
}
func RequestPrincipal(r *http.Request) Principal {
	return r.Context().Value(principalKey{}).(Principal)
}
func PathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, e := uuid.Parse(chi.URLParam(r, "id"))
	if e != nil || id == uuid.Nil {
		WriteFault(w, r, ErrNotFound)
		return uuid.Nil, false
	}
	return id, true
}
func Pagination(w http.ResponseWriter, r *http.Request) (int32, int32, bool) {
	l, o := 25, 0
	var e error
	for k, ptr := range map[string]*int{"limit": &l, "offset": &o} {
		if raw := r.URL.Query().Get(k); raw != "" {
			*ptr, e = strconv.Atoi(raw)
			if e != nil {
				WriteFault(w, r, ErrValidation)
				return 0, 0, false
			}
		}
	}
	if l < 1 || l > 100 || o < 0 || o > 1000000 {
		WriteFault(w, r, ErrValidation)
		return 0, 0, false
	}
	return int32(l), int32(o), true
}
func (h *Handler) users(w http.ResponseWriter, r *http.Request) {
	l, o, ok := Pagination(w, r)
	if !ok {
		return
	}
	data, e := h.s.Users(r.Context(), RequestPrincipal(r), l, o)
	if e != nil {
		WriteFault(w, r, e)
		return
	}
	httpapi.WriteJSON(w, 200, map[string]any{"data": data, "limit": l, "offset": o})
}
func (h *Handler) user(w http.ResponseWriter, r *http.Request) {
	id, ok := PathID(w, r)
	if !ok {
		return
	}
	data, e := h.s.User(r.Context(), RequestPrincipal(r), id)
	if e != nil {
		WriteFault(w, r, e)
		return
	}
	httpapi.WriteJSON(w, 200, data)
}
func (h *Handler) saveUser(w http.ResponseWriter, r *http.Request) {
	create := r.Method == http.MethodPost
	id := uuid.Nil
	var ok bool
	if !create {
		id, ok = PathID(w, r)
		if !ok {
			return
		}
	}
	var in UserInput
	if !DecodeJSON(w, r, &in) {
		return
	}
	out, e := h.s.SaveUser(r.Context(), RequestPrincipal(r), id, in, create)
	if e != nil {
		WriteFault(w, r, e)
		return
	}
	status := 200
	if create {
		status = 201
	}
	httpapi.WriteJSON(w, status, out)
}
func (h *Handler) branches(w http.ResponseWriter, r *http.Request) {
	l, o, ok := Pagination(w, r)
	if !ok {
		return
	}
	data, e := h.s.Branches(r.Context(), RequestPrincipal(r), l, o)
	if e != nil {
		WriteFault(w, r, e)
		return
	}
	httpapi.WriteJSON(w, 200, map[string]any{"data": data, "limit": l, "offset": o})
}
func (h *Handler) branch(w http.ResponseWriter, r *http.Request) {
	id, ok := PathID(w, r)
	if !ok {
		return
	}
	data, e := h.s.Branch(r.Context(), RequestPrincipal(r), id)
	if e != nil {
		WriteFault(w, r, e)
		return
	}
	httpapi.WriteJSON(w, 200, data)
}
func (h *Handler) saveBranch(w http.ResponseWriter, r *http.Request) {
	create := r.Method == http.MethodPost
	id := uuid.Nil
	var ok bool
	if !create {
		id, ok = PathID(w, r)
		if !ok {
			return
		}
	}
	var in BranchInput
	if !DecodeJSON(w, r, &in) {
		return
	}
	out, e := h.s.SaveBranch(r.Context(), RequestPrincipal(r), id, in, create)
	if e != nil {
		WriteFault(w, r, e)
		return
	}
	status := 200
	if create {
		status = 201
	}
	httpapi.WriteJSON(w, status, out)
}
func (h *Handler) throttle(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, e := net.SplitHostPort(r.RemoteAddr)
		if e != nil {
			host = r.RemoteAddr
		}
		if !h.allowAttempt(host, time.Now()) {
			w.Header().Set("Retry-After", "60")
			httpapi.WriteError(w, r, 429, "rate_limited", "Aguarde um minuto antes de tentar novamente.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (h *Handler) allowAttempt(host string, now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	bucket, exists := h.attempts[host]
	if !exists && len(h.attempts) >= 4096 {
		for ip, v := range h.attempts {
			if now.Sub(v.start) >= time.Minute {
				delete(h.attempts, ip)
			}
		}
		if len(h.attempts) >= 4096 {
			return false
		}
	}
	if now.Sub(bucket.start) >= time.Minute || !exists {
		bucket = window{start: now}
	}
	bucket.count++
	h.attempts[host] = bucket
	return bucket.count <= 20
}
