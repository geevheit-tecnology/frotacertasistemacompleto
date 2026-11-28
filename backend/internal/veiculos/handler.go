package veiculos

import (
	"net/http"

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/frotacerta/frotacerta/backend/internal/platform/httpapi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	service      *Service
	authenticate func(http.Handler) http.Handler
}

func NewHandler(service *Service, authenticate func(http.Handler) http.Handler) *Handler {
	return &Handler{service: service, authenticate: authenticate}
}

func (h *Handler) Register(r chi.Router) {
	r.With(h.authenticate).Get("/api/v1/fipe/years", h.fipeYears)
	r.Route("/api/v1/vehicles", func(r chi.Router) {
		r.Use(h.authenticate)
		r.Get("/", h.list)
		r.Post("/", h.save)
		r.Get("/{id}", h.get)
		r.Put("/{id}", h.save)
		r.Patch("/{id}/status", h.changeStatus)
		r.Get("/{id}/timeline", h.timeline)
		r.Get("/{id}/fipe", h.fipe)
		r.Delete("/{id}/fipe", h.clearFipe)
	})
}

type page[T any] struct {
	Data   []T   `json:"data"`
	Limit  int32 `json:"limit"`
	Offset int32 `json:"offset"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := identity.Pagination(w, r)
	if !ok {
		return
	}
	items, err := h.service.List(r.Context(), identity.RequestPrincipal(r).User, limit, offset)
	respond(w, r, http.StatusOK, page[Vehicle]{items, limit, offset}, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	item, err := h.service.Get(r.Context(), identity.RequestPrincipal(r).User, id)
	respond(w, r, http.StatusOK, item, err)
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	id := uuid.Nil
	status := http.StatusCreated
	if r.Method == http.MethodPut {
		var ok bool
		id, ok = identity.PathID(w, r)
		if !ok {
			return
		}
		status = http.StatusOK
	}
	var input Input
	if !identity.DecodeJSON(w, r, &input) {
		return
	}
	item, err := h.service.Save(r.Context(), identity.RequestPrincipal(r), id, input)
	respond(w, r, status, item, err)
}

func (h *Handler) changeStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	var input StatusInput
	if !identity.DecodeJSON(w, r, &input) {
		return
	}
	item, err := h.service.ChangeStatus(r.Context(), identity.RequestPrincipal(r).User, id, input)
	respond(w, r, http.StatusOK, item, err)
}

func (h *Handler) timeline(w http.ResponseWriter, r *http.Request) {
	id, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	limit, offset, ok := identity.Pagination(w, r)
	if !ok {
		return
	}
	items, err := h.service.Timeline(r.Context(), identity.RequestPrincipal(r).User, id, limit, offset)
	respond(w, r, http.StatusOK, page[Event]{items, limit, offset}, err)
}

func respond(w http.ResponseWriter, r *http.Request, status int, value any, err error) {
	if err != nil {
		identity.WriteFault(w, r, err)
		return
	}
	httpapi.WriteJSON(w, status, value)
}

func (h *Handler) fipeYears(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	options, err := h.service.FipeYears(r.Context(), identity.RequestPrincipal(r).User, params.Get("category"), params.Get("code"))
	respond(w, r, http.StatusOK, options, err)
}

func (h *Handler) fipe(w http.ResponseWriter, r *http.Request) {
	id, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	item, err := h.service.Fipe(r.Context(), identity.RequestPrincipal(r).User, id)
	respond(w, r, http.StatusOK, item, err)
}

func (h *Handler) clearFipe(w http.ResponseWriter, r *http.Request) {
	id, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	if err := h.service.ClearFipe(r.Context(), identity.RequestPrincipal(r).User, id); err != nil {
		identity.WriteFault(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
