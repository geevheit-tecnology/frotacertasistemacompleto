package documentos

import (
	"errors"
	"io"
	"mime"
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
		r.Get(vehicle+"/documents", h.list)
		r.Post(vehicle+"/documents", h.save)
		r.Put(vehicle+"/documents/{document_id}", h.save)
		r.Put(vehicle+"/documents/{document_id}/attachment", h.upload)
		r.Get(vehicle+"/documents/{document_id}/attachment", h.download)
		r.Get(vehicle+"/document-alerts", h.alerts)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	data, err := h.service.List(r.Context(), identity.RequestPrincipal(r).User, vehicle)
	reply(w, r, http.StatusOK, map[string]any{"data": data}, err)
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	id := uuid.Nil
	status := http.StatusCreated
	if r.Method == http.MethodPut {
		id, ok = parseDocumentID(w, r)
		if !ok {
			return
		}
		status = http.StatusOK
	}
	var input Input
	if !identity.DecodeJSON(w, r, &input) {
		return
	}
	data, err := h.service.Save(r.Context(), identity.RequestPrincipal(r).User, vehicle, id, input)
	reply(w, r, status, data, err)
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	vehicle, id, ok := attachmentIDs(w, r)
	if !ok {
		return
	}
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		identity.WriteFault(w, r, errInvalidAttachment)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxAttachmentSize))
	if err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			identity.WriteFault(w, r, errLargeAttachment)
			return
		}
		httpapi.WriteError(w, r, http.StatusBadRequest, "invalid_body", "Não foi possível ler o anexo.")
		return
	}
	saved, err := h.service.Upload(r.Context(), identity.RequestPrincipal(r).User, vehicle, id, Attachment{Type: kind, Data: data})
	reply(w, r, http.StatusOK, saved, err)
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	vehicle, id, ok := attachmentIDs(w, r)
	if !ok {
		return
	}
	file, err := h.service.Download(r.Context(), identity.RequestPrincipal(r).User, vehicle, id)
	if err != nil {
		identity.WriteFault(w, r, err)
		return
	}
	extensions := map[string]string{"application/pdf": ".pdf", "image/jpeg": ".jpg", "image/png": ".png"}
	w.Header().Set("Content-Type", file.Type)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "documento-" + id.String() + extensions[file.Type]}))
	_, _ = w.Write(file.Data)
}

func (h *Handler) alerts(w http.ResponseWriter, r *http.Request) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return
	}
	data, err := h.service.Alerts(r.Context(), identity.RequestPrincipal(r).User, vehicle)
	reply(w, r, http.StatusOK, map[string]any{"data": data}, err)
}

func parseDocumentID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "document_id"))
	if err != nil || id == uuid.Nil {
		identity.WriteFault(w, r, identity.ErrNotFound)
		return uuid.Nil, false
	}
	return id, true
}

func attachmentIDs(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	vehicle, ok := identity.PathID(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, ok := parseDocumentID(w, r)
	return vehicle, id, ok
}

func reply(w http.ResponseWriter, r *http.Request, status int, body any, err error) {
	if err != nil {
		identity.WriteFault(w, r, err)
		return
	}
	httpapi.WriteJSON(w, status, body)
}
