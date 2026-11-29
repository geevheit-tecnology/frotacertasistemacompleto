package identity

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"

	"github.com/frotacerta/frotacerta/backend/internal/platform/httpapi"
	"github.com/go-chi/chi/v5"
)

type SetupInput struct {
	SetupCode string `json:"setup_code"`
	Company   string `json:"company"`
	Branch    string `json:"branch"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Password  string `json:"password"`
}

var (
	ErrSetupClosed      = &Fault{http.StatusConflict, "setup_closed", "A instalação já possui cadastro inicial."}
	ErrAdditionalAdmin  = &Fault{http.StatusForbidden, "admin_already_assigned", "Esta instalação possui um único administrador."}
	errSetupCode        = &Fault{http.StatusForbidden, "invalid_setup_code", "Código de instalação inválido."}
	errSetupUnavailable = &Fault{http.StatusServiceUnavailable, "setup_unavailable", "Configuração inicial indisponível."}
)

func (h *Handler) RegisterSetup(r chi.Router, key string) {
	enabled := len(key) >= 32 && len(key) <= 128
	digest := sha256.Sum256([]byte(key))
	r.Get("/api/v1/setup", func(w http.ResponseWriter, r *http.Request) {
		available := false
		if enabled {
			var err error
			available, err = h.s.InstallationAvailable(r.Context())
			if err != nil {
				WriteFault(w, r, err)
				return
			}
		}
		httpapi.WriteJSON(w, http.StatusOK, struct {
			Available bool `json:"available"`
		}{available})
	})
	r.With(h.throttle).Post("/api/v1/setup", func(w http.ResponseWriter, r *http.Request) {
		if !enabled {
			WriteFault(w, r, errSetupUnavailable)
			return
		}
		var input SetupInput
		if !DecodeJSON(w, r, &input) {
			return
		}
		attempt := sha256.Sum256([]byte(input.SetupCode))
		if subtle.ConstantTimeCompare(digest[:], attempt[:]) != 1 {
			WriteFault(w, r, errSetupCode)
			return
		}
		user, err := h.s.ClaimInstallation(r.Context(), input)
		if err != nil {
			WriteFault(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusCreated, user)
	})
}
