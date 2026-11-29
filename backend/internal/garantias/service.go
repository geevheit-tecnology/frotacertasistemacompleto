package garantias

import (
	"context"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/frotacerta/frotacerta/backend/internal/manutencao"
	"github.com/frotacerta/frotacerta/backend/internal/veiculos"
	"github.com/google/uuid"
)

var (
	errInput      = &identity.Fault{Status: 422, Code: "invalid_warranty_input", Message: "Confira os dados e os limites da garantia."}
	errOrderOpen  = &identity.Fault{Status: 409, Code: "warranty_order_open", Message: "A garantia exige uma ordem de serviço encerrada."}
	errTransition = &identity.Fault{Status: 409, Code: "invalid_claim_transition", Message: "Esta mudança de status do ressarcimento não é permitida."}
)

type VehicleDirectory interface {
	Get(context.Context, identity.User, uuid.UUID) (veiculos.Vehicle, error)
}
type WorkOrderDirectory interface {
	Order(context.Context, identity.User, uuid.UUID, uuid.UUID) (manutencao.Order, error)
}

type Service struct {
	repo     *Repository
	vehicles VehicleDirectory
	orders   WorkOrderDirectory
	location *time.Location
}

func NewService(repo *Repository, vehicles VehicleDirectory, orders WorkOrderDirectory) (*Service, error) {
	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return nil, err
	}
	return &Service{repo: repo, vehicles: vehicles, orders: orders, location: location}, nil
}

func canWrite(actor identity.User) bool {
	return identity.HasPermission(actor, "maintenance.manage") || identity.HasPermission(actor, "work-orders.manage")
}

func (s *Service) authorizeRead(ctx context.Context, actor identity.User, vehicle uuid.UUID) error {
	if !canWrite(actor) && !identity.HasPermission(actor, "maintenance.view") {
		return identity.ErrForbidden
	}
	_, err := s.vehicles.Get(ctx, actor, vehicle)
	return err
}

func (s *Service) List(ctx context.Context, actor identity.User, vehicle uuid.UUID, limit, offset int32) ([]Warranty, error) {
	if err := s.authorizeRead(ctx, actor, vehicle); err != nil {
		return nil, err
	}
	return s.repo.list(ctx, vehicle, limit, offset)
}

func (s *Service) Create(ctx context.Context, actor identity.User, vehicle uuid.UUID, input Input) (Warranty, error) {
	if !canWrite(actor) {
		return Warranty{}, identity.ErrForbidden
	}
	input.Supplier = strings.TrimSpace(input.Supplier)
	input.Invoice = strings.TrimSpace(input.Invoice)
	if input.OrderID == uuid.Nil || input.ItemID == uuid.Nil || !validText(input.Supplier, 2, 120) ||
		!validText(input.Invoice, 1, 80) || (input.ExpiresOn == nil && input.ExpiresKM == nil) {
		return Warranty{}, errInput
	}
	order, err := s.orders.Order(ctx, actor, vehicle, input.OrderID)
	if err != nil {
		return Warranty{}, err
	}
	if order.Status != "CLOSED" || order.ClosedAt == nil || order.ClosedKM == nil {
		return Warranty{}, errOrderOpen
	}
	var item *manutencao.Item
	for i := range order.Items {
		if order.Items[i].ID == input.ItemID {
			item = &order.Items[i]
			break
		}
	}
	if item == nil {
		return Warranty{}, identity.ErrNotFound
	}
	start := s.day(*order.ClosedAt)
	var expiration *time.Time
	if input.ExpiresOn != nil {
		parsed, err := time.Parse(time.DateOnly, *input.ExpiresOn)
		if err != nil || parsed.Before(start) {
			return Warranty{}, errInput
		}
		expiration = &parsed
	}
	if input.ExpiresKM != nil && (*input.ExpiresKM < *order.ClosedKM || *input.ExpiresKM > 10000000) {
		return Warranty{}, errInput
	}
	value := Warranty{Input: input, VehicleID: vehicle, ItemKind: item.Kind, ItemDescription: item.Description, StartsKM: *order.ClosedKM}
	var result Warranty
	err = s.repo.transaction(ctx, func(repo *Repository) error {
		saved, err := repo.create(ctx, value, start, expiration)
		if err != nil {
			return err
		}
		result = saved
		return repo.audit(ctx, vehicle, actor.ID, saved.ID, "warranty.created", nil, saved)
	})
	return result, err
}

func (s *Service) ReportFailure(ctx context.Context, actor identity.User, vehicle, warrantyID uuid.UUID, input FailureInput) (Failure, bool, error) {
	if !canWrite(actor) {
		return Failure{}, false, identity.ErrForbidden
	}
	if _, err := s.vehicles.Get(ctx, actor, vehicle); err != nil {
		return Failure{}, false, err
	}
	input.Description = strings.TrimSpace(input.Description)
	occurred, err := time.Parse(time.DateOnly, input.OccurredOn)
	if err != nil || occurred.After(s.day(time.Now())) || input.RequestID == uuid.Nil ||
		input.OdometerKM == nil || *input.OdometerKM < 0 || *input.OdometerKM > 10000000 || !validText(input.Description, 2, 500) {
		return Failure{}, false, errInput
	}
	var result Failure
	var created bool
	err = s.repo.transaction(ctx, func(repo *Repository) error {
		warranty, err := repo.lock(ctx, vehicle, warrantyID)
		if err != nil {
			return err
		}
		if input.OccurredOn < warranty.StartsOn || *input.OdometerKM < warranty.StartsKM {
			return errInput
		}
		existing, exists, err := repo.findFailure(ctx, warrantyID, input.RequestID)
		if err != nil {
			return err
		}
		if exists {
			if existing.OccurredOn != input.OccurredOn || existing.OdometerKM != *input.OdometerKM || existing.Description != input.Description {
				return identity.ErrConflict
			}
			result = existing
			return nil
		}
		covered := hasCoverage(warranty, input.OccurredOn, *input.OdometerKM)
		saved, err := repo.createFailure(ctx, warrantyID, input, occurred, covered)
		if err != nil {
			return err
		}
		if covered {
			claim, err := findOrOpenClaim(ctx, repo, actor.ID, warranty, saved.ID)
			if err != nil {
				return err
			}
			if err := repo.linkClaim(ctx, saved.ID, claim.ID); err != nil {
				return err
			}
			saved.ClaimID = &claim.ID
		}
		result, created = saved, true
		return repo.audit(ctx, vehicle, actor.ID, saved.ID, "warranty.failure_reported", nil, saved)
	})
	return result, created, err
}

func findOrOpenClaim(ctx context.Context, repo *Repository, actor uuid.UUID, warranty Warranty, failureID uuid.UUID) (Claim, error) {
	active, exists, err := repo.activeClaim(ctx, warranty)
	if err != nil || exists {
		return active, err
	}
	saved, err := repo.openClaim(ctx, warranty, failureID)
	if err != nil {
		return Claim{}, err
	}
	return saved, repo.audit(ctx, warranty.VehicleID, actor, saved.ID, "warranty.claim_opened", nil, saved)
}

func (s *Service) Claims(ctx context.Context, actor identity.User, vehicle uuid.UUID, alertsOnly bool, limit, offset int32) ([]Claim, error) {
	if err := s.authorizeRead(ctx, actor, vehicle); err != nil {
		return nil, err
	}
	return s.repo.claims(ctx, vehicle, alertsOnly, limit, offset)
}

func (s *Service) UpdateClaim(ctx context.Context, actor identity.User, vehicle, id uuid.UUID, input ClaimInput) (Claim, error) {
	if !identity.HasPermission(actor, "maintenance.manage") {
		return Claim{}, identity.ErrForbidden
	}
	if _, err := s.vehicles.Get(ctx, actor, vehicle); err != nil {
		return Claim{}, err
	}
	input.Notes = strings.TrimSpace(input.Notes)
	if !validText(input.Notes, 2, 500) || !validClaimStatus(input.Status) {
		return Claim{}, errInput
	}
	var result Claim
	err := s.repo.transaction(ctx, func(repo *Repository) error {
		current, err := repo.lockClaim(ctx, vehicle, id)
		if err != nil {
			return err
		}
		if current.Status == input.Status && current.Notes == input.Notes {
			result = current
			return nil
		}
		if !allowsTransition(current.Status, input.Status) {
			return errTransition
		}
		saved, err := repo.updateClaim(ctx, current, input)
		if err != nil {
			return err
		}
		result = saved
		return repo.audit(ctx, vehicle, actor.ID, id, "warranty.claim_updated", current, saved)
	})
	return result, err
}

func (s *Service) day(at time.Time) time.Time {
	local := at.In(s.location)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

func hasCoverage(w Warranty, occurred string, km int32) bool {
	return (w.ExpiresOn == nil || occurred <= *w.ExpiresOn) && (w.ExpiresKM == nil || km <= *w.ExpiresKM)
}

func validClaimStatus(status string) bool {
	return status == "OPEN" || status == "SUBMITTED" || status == "REIMBURSED" || status == "REJECTED"
}

func allowsTransition(from, to string) bool {
	return (from == "OPEN" && (to == "SUBMITTED" || to == "REJECTED")) ||
		(from == "SUBMITTED" && (to == "REIMBURSED" || to == "REJECTED"))
}

func validText(text string, min, max int) bool {
	size := utf8.RuneCountInString(text)
	return size >= min && size <= max && !strings.ContainsRune(text, 0)
}
