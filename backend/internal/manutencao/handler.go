package manutencao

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
		r.Get(vehicle+"/maintenance-plans", h.plans)
		r.Post(vehicle+"/maintenance-plans", h.savePlan)
		r.Put(vehicle+"/maintenance-plans/{plan_id}", h.savePlan)
		r.Get(vehicle+"/maintenance-odometer", h.getOdometer)
		r.Post(vehicle+"/maintenance-odometer", h.recordOdometer)
		r.Get(vehicle+"/work-orders", h.orders)
		r.Post(vehicle+"/work-orders", h.openOrder)
		r.Get(vehicle+"/work-orders/{order_id}", h.order)
		r.Post(vehicle+"/work-orders/{order_id}/items", h.addItem)
		r.Post(vehicle+"/work-orders/{order_id}/close", h.closeOrder)
	})
}

func (h *Handler) plans(w http.ResponseWriter, r *http.Request) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	data, err := h.service.Plans(r.Context(), identity.RequestPrincipal(r).User, vehicle)
	respond(w, r, http.StatusOK, map[string]any{"data": data}, err)
}

func (h *Handler) savePlan(w http.ResponseWriter, r *http.Request) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	id, status := uuid.Nil, http.StatusCreated
	if r.Method == http.MethodPut {
		id, ok = entityID(w, r, "plan_id")
		if !ok {
			return
		}
		status = http.StatusOK
	}
	var input PlanInput
	if !identity.DecodeJSON(w, r, &input) {
		return
	}
	plan, err := h.service.SavePlan(r.Context(), identity.RequestPrincipal(r).User, vehicle, id, input)
	respond(w, r, status, plan, err)
}

func (h *Handler) getOdometer(w http.ResponseWriter, r *http.Request) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	value, err := h.service.GetOdometer(r.Context(), identity.RequestPrincipal(r).User, vehicle)
	respond(w, r, http.StatusOK, value, err)
}

func (h *Handler) recordOdometer(w http.ResponseWriter, r *http.Request) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	var input OdometerInput
	if !identity.DecodeJSON(w, r, &input) {
		return
	}
	value, err := h.service.RecordOdometer(r.Context(), identity.RequestPrincipal(r).User, vehicle, input)
	respond(w, r, http.StatusCreated, value, err)
}

func (h *Handler) orders(w http.ResponseWriter, r *http.Request) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	limit, offset, ok := identity.Pagination(w, r)
	if !ok {
		return
	}
	data, err := h.service.Orders(r.Context(), identity.RequestPrincipal(r).User, vehicle, limit, offset)
	respond(w, r, http.StatusOK, map[string]any{"data": data, "limit": limit, "offset": offset}, err)
}

func (h *Handler) order(w http.ResponseWriter, r *http.Request) {
	vehicle, id, ok := orderIDs(w, r)
	if !ok {
		return
	}
	out, err := h.service.Order(r.Context(), identity.RequestPrincipal(r).User, vehicle, id)
	respond(w, r, http.StatusOK, out, err)
}

func (h *Handler) openOrder(w http.ResponseWriter, r *http.Request) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	var input OrderInput
	if !identity.DecodeJSON(w, r, &input) {
		return
	}
	out, err := h.service.OpenOrder(r.Context(), identity.RequestPrincipal(r).User, vehicle, input)
	respond(w, r, http.StatusCreated, out, err)
}

func (h *Handler) addItem(w http.ResponseWriter, r *http.Request) {
	vehicle, id, ok := orderIDs(w, r)
	if !ok {
		return
	}
	var input ItemInput
	if !identity.DecodeJSON(w, r, &input) {
		return
	}
	item, err := h.service.AddItem(r.Context(), identity.RequestPrincipal(r).User, vehicle, id, input)
	respond(w, r, http.StatusCreated, item, err)
}

func (h *Handler) closeOrder(w http.ResponseWriter, r *http.Request) {
	vehicle, id, ok := orderIDs(w, r)
	if !ok {
		return
	}
	var input CloseInput
	if !identity.DecodeJSON(w, r, &input) {
		return
	}
	out, err := h.service.CloseOrder(r.Context(), identity.RequestPrincipal(r).User, vehicle, id, input)
	respond(w, r, http.StatusOK, out, err)
}

func orderIDs(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, ok := entityID(w, r, "order_id")
	return vehicle, id, ok
}

func entityID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil || id == uuid.Nil {
		identity.WriteFault(w, r, identity.ErrNotFound)
		return uuid.Nil, false
	}
	return id, true
}

func respond(w http.ResponseWriter, r *http.Request, status int, value any, err error) {
	if err != nil {
		identity.WriteFault(w, r, err)
		return
	}
	httpapi.WriteJSON(w, status, value)
}
