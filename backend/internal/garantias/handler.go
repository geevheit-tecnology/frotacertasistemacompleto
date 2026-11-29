package garantias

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
	r.Group(func(r chi.Router) {
		r.Use(h.authenticate)
		const vehicle = "/api/v1/vehicles/{id}"
		r.Get(vehicle+"/warranties", h.warranties)
		r.Post(vehicle+"/warranties", h.create)
		r.Post(vehicle+"/warranties/{warranty_id}/failures", h.failure)
		r.Get(vehicle+"/warranty-claims", h.claims(false))
		r.Patch(vehicle+"/warranty-claims/{claim_id}", h.updateClaim)
		r.Get(vehicle+"/warranty-alerts", h.claims(true))
	})
}

func (h *Handler) warranties(w http.ResponseWriter, r *http.Request) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	limit, offset, ok := identity.Pagination(w, r)
	if !ok {
		return
	}
	data, err := h.service.List(r.Context(), identity.RequestPrincipal(r).User, vehicle, limit, offset)
	respond(w, r, http.StatusOK, map[string]any{"data": data, "limit": limit, "offset": offset}, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	var input Input
	if !identity.DecodeJSON(w, r, &input) {
		return
	}
	value, err := h.service.Create(r.Context(), identity.RequestPrincipal(r).User, vehicle, input)
	respond(w, r, http.StatusCreated, value, err)
}

func (h *Handler) failure(w http.ResponseWriter, r *http.Request) {
	vehicle, id, ok := pathIDs(w, r, "warranty_id")
	if !ok {
		return
	}
	var input FailureInput
	if !identity.DecodeJSON(w, r, &input) {
		return
	}
	value, created, err := h.service.ReportFailure(r.Context(), identity.RequestPrincipal(r).User, vehicle, id, input)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	respond(w, r, status, value, err)
}

func (h *Handler) claims(alertsOnly bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		vehicle, ok := identity.PathID(w, r)
		if !ok {
			return
		}
		limit, offset, ok := identity.Pagination(w, r)
		if !ok {
			return
		}
		data, err := h.service.Claims(r.Context(), identity.RequestPrincipal(r).User, vehicle, alertsOnly, limit, offset)
		respond(w, r, http.StatusOK, map[string]any{"data": data, "limit": limit, "offset": offset}, err)
	}
}

func (h *Handler) updateClaim(w http.ResponseWriter, r *http.Request) {
	vehicle, id, ok := pathIDs(w, r, "claim_id")
	if !ok {
		return
	}
	var input ClaimInput
	if !identity.DecodeJSON(w, r, &input) {
		return
	}
	claim, err := h.service.UpdateClaim(r.Context(), identity.RequestPrincipal(r).User, vehicle, id, input)
	respond(w, r, http.StatusOK, claim, err)
}

func pathIDs(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, uuid.UUID, bool) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil || id == uuid.Nil {
		identity.WriteFault(w, r, identity.ErrNotFound)
		return uuid.Nil, uuid.Nil, false
	}
	return vehicle, id, true
}

func respond(w http.ResponseWriter, r *http.Request, status int, body any, err error) {
	if err != nil {
		identity.WriteFault(w, r, err)
		return
	}
	httpapi.WriteJSON(w, status, body)
}
