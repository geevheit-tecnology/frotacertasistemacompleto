package identity

import (
	"errors"
	"github.com/google/uuid"
	"net/http"
)

type User struct {
	ID          uuid.UUID  `json:"id"`
	CompanyID   uuid.UUID  `json:"company_id"`
	BranchID    *uuid.UUID `json:"branch_id"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	Role        string     `json:"role"`
	Active      bool       `json:"active"`
	Permissions []string   `json:"permissions"`
}
type storedUser struct {
	User
	PasswordHash string
}
type Branch struct {
	ID        uuid.UUID `json:"id"`
	CompanyID uuid.UUID `json:"company_id"`
	Name      string    `json:"name"`
	Active    bool      `json:"active"`
}
type Principal struct {
	User      User
	SessionID uuid.UUID
}
type UserInput struct {
	Name     string     `json:"name"`
	Email    string     `json:"email"`
	Password *string    `json:"password,omitempty"`
	Role     string     `json:"role"`
	BranchID *uuid.UUID `json:"branch_id"`
	Active   *bool      `json:"active"`
}
type BranchInput struct {
	Name   string `json:"name"`
	Active *bool  `json:"active"`
}
type Profile struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

var profiles = []Profile{
	{"DIRETORIA", "Diretoria", []string{"users.manage", "branches.manage", "fleet.manage", "documents.manage", "maintenance.manage", "financial.manage", "operations.manage", "reports.view"}},
	{"FINANCEIRO", "Financeiro", []string{"financial.manage", "fleet.view", "reports.view"}},
	{"GESTOR_FROTA", "Gestor de frota", []string{"fleet.manage", "documents.manage", "maintenance.view", "operations.manage", "reports.view"}},
	{"MANUTENCAO", "Manutenção", []string{"fleet.view", "maintenance.manage", "reports.view"}},
	{"OFICINA", "Oficina", []string{"fleet.view", "work-orders.manage"}},
	{"MOTORISTA", "Motorista", []string{"own-checklists.manage", "own-fuel.manage", "own-incidents.manage"}},
}

func permissions(role string) []string {
	for _, p := range profiles {
		if p.Code == role {
			return append([]string{}, p.Permissions...)
		}
	}
	return []string{}
}

// HasPermission checks a profile permission using the authenticated user's role.
func HasPermission(u User, permission string) bool { return allowed(u, permission) }

func allowed(u User, permission string) bool {
	for _, p := range permissions(u.Role) {
		if p == permission {
			return true
		}
	}
	return false
}

type Fault struct {
	Status        int
	Code, Message string
}

func (e *Fault) Error() string { return e.Code }

var (
	ErrCredentials = &Fault{http.StatusUnauthorized, "invalid_credentials", "Credenciais ou sessão inválidas."}
	ErrForbidden   = &Fault{http.StatusForbidden, "forbidden", "Perfil sem permissão para esta operação."}
	ErrNotFound    = &Fault{http.StatusNotFound, "not_found", "Recurso não encontrado."}
	ErrValidation  = &Fault{http.StatusUnprocessableEntity, "validation_error", "Confira os campos informados e a filial selecionada."}
	ErrConflict    = &Fault{http.StatusConflict, "conflict", "Cadastro já existente ou recurso em uso."}
)

func fault(err error) *Fault {
	var f *Fault
	if errors.As(err, &f) {
		return f
	}
	return &Fault{500, "internal_error", "Erro interno do servidor."}
}
