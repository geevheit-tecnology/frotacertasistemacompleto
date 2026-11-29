package veiculos

import (
	"context"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/google/uuid"
)

const initialStatus = "EM_AQUISICAO"

var (
	platePattern   = regexp.MustCompile(`^[A-Z]{3}-?[0-9][A-Z0-9][0-9]{2}$`)
	renavamPattern = regexp.MustCompile(`^[0-9]{11}$`)
	chassisPattern = regexp.MustCompile(`^[A-HJ-NPR-Z0-9]{17}$`)
)

type BranchDirectory interface {
	Branch(context.Context, identity.Principal, uuid.UUID) (identity.Branch, error)
}

type Service struct {
	repo     *Repository
	branches BranchDirectory
	provider ValuationProvider
}

func NewService(repo *Repository, branches BranchDirectory, provider ValuationProvider) *Service {
	return &Service{repo: repo, branches: branches, provider: provider}
}

func canRead(user identity.User) bool {
	return identity.HasPermission(user, "fleet.view") || identity.HasPermission(user, "fleet.manage")
}

func (s *Service) List(ctx context.Context, actor identity.User, limit, offset int32) ([]Vehicle, error) {
	if !canRead(actor) {
		return nil, identity.ErrForbidden
	}
	return s.repo.list(ctx, actor, limit, offset)
}

func (s *Service) Get(ctx context.Context, actor identity.User, id uuid.UUID) (Vehicle, error) {
	if !canRead(actor) {
		return Vehicle{}, identity.ErrForbidden
	}
	return s.repo.get(ctx, actor, id)
}

func (s *Service) Timeline(ctx context.Context, actor identity.User, id uuid.UUID, limit, offset int32) ([]Event, error) {
	if _, err := s.Get(ctx, actor, id); err != nil {
		return nil, err
	}
	return s.repo.timeline(ctx, actor, id, limit, offset)
}

func (s *Service) Save(ctx context.Context, principal identity.Principal, id uuid.UUID, input Input) (Vehicle, error) {
	actor := principal.User
	if !identity.HasPermission(actor, "fleet.manage") {
		return Vehicle{}, identity.ErrForbidden
	}
	if !normalizeInput(&input) {
		return Vehicle{}, identity.ErrValidation
	}
	branch, err := s.branches.Branch(ctx, principal, input.BranchID)
	if err == identity.ErrNotFound || err == nil && !branch.Active {
		return Vehicle{}, identity.ErrValidation
	}
	if err != nil {
		return Vehicle{}, err
	}
	if id == uuid.Nil {
		var saved Vehicle
		err = s.repo.transaction(ctx, func(repo *Repository) error {
			var err error
			saved, err = repo.save(ctx, actor.CompanyID, Vehicle{Input: input, ID: uuid.New(), Status: initialStatus}, true)
			if err != nil {
				return err
			}
			return repo.record(ctx, actor.ID, nil, saved, "CREATED", "")
		})
		return saved, err
	}
	return s.change(ctx, actor, id, "UPDATED", "", func(vehicle *Vehicle) {
		if input.Fipe == nil {
			input.Fipe = vehicle.Fipe
		}
		vehicle.Input = input
	})
}

func (s *Service) ChangeStatus(ctx context.Context, actor identity.User, id uuid.UUID, input StatusInput) (Vehicle, error) {
	if !identity.HasPermission(actor, "fleet.manage") {
		return Vehicle{}, identity.ErrForbidden
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if !validStatus(input.Status) || !validText(input.Reason, 500) {
		return Vehicle{}, identity.ErrValidation
	}
	return s.change(ctx, actor, id, "STATUS_CHANGED", input.Reason, func(vehicle *Vehicle) {
		vehicle.Status = input.Status
	})
}

func (s *Service) change(ctx context.Context, actor identity.User, id uuid.UUID, action, reason string, apply func(*Vehicle)) (Vehicle, error) {
	var saved Vehicle
	err := s.repo.transaction(ctx, func(repo *Repository) error {
		before, err := repo.lock(ctx, actor, id)
		if err != nil {
			return err
		}
		saved = before
		apply(&saved)
		if reflect.DeepEqual(saved, before) {
			return nil
		}
		saved, err = repo.save(ctx, actor.CompanyID, saved, false)
		if err != nil {
			return err
		}
		return repo.record(ctx, actor.ID, &before, saved, action, reason)
	})
	return saved, err
}

func normalizeInput(input *Input) bool {
	input.Plate = strings.ToUpper(strings.TrimSpace(input.Plate))
	input.Renavam = strings.TrimSpace(input.Renavam)
	input.Chassis = strings.ToUpper(strings.TrimSpace(input.Chassis))
	input.Prefix = strings.TrimSpace(input.Prefix)
	input.Brand = strings.TrimSpace(input.Brand)
	input.Model = strings.TrimSpace(input.Model)
	input.Type = strings.TrimSpace(input.Type)
	input.CostCenter = strings.TrimSpace(input.CostCenter)
	if input.Fipe != nil && !normalizeFipe(input.Fipe) {
		return false
	}
	if !platePattern.MatchString(input.Plate) || !renavamPattern.MatchString(input.Renavam) || !chassisPattern.MatchString(input.Chassis) {
		return false
	}
	input.Plate = strings.ReplaceAll(input.Plate, "-", "")
	return input.BranchID != uuid.Nil && input.Year >= 1900 && input.Year <= 9999 &&
		validText(input.Prefix, 30) && validText(input.Brand, 80) && validText(input.Model, 80) &&
		validText(input.Type, 50) && validText(input.CostCenter, 80)
}

func validText(value string, max int) bool {
	return value != "" && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= max
}

func validStatus(status string) bool {
	switch status {
	case initialStatus, "EM_IMPLANTACAO", "ATIVO", "EM_MANUTENCAO", "BLOQUEADO", "RESERVA", "EM_VENDA", "BAIXADO":
		return true
	default:
		return false
	}
}

// MaintenanceEligible exposes the lifecycle decision for the preventive worker.
func (s *Service) MaintenanceEligible(ctx context.Context, id uuid.UUID) (bool, error) {
	status, err := s.repo.lifecycleStatus(ctx, id)
	return status != "BAIXADO", err
}
