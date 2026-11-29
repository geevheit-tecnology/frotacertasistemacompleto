package manutencao

import (
	"context"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/frotacerta/frotacerta/backend/internal/veiculos"
	"github.com/google/uuid"
)

var (
	errInput       = &identity.Fault{Status: 422, Code: "invalid_maintenance_input", Message: "Confira os dados de manutenção informados."}
	errOdometer    = &identity.Fault{Status: 422, Code: "odometer_decreased", Message: "O odômetro deve ser igual ou maior que a última leitura."}
	errOrderClosed = &identity.Fault{Status: 409, Code: "work_order_closed", Message: "A ordem de serviço já foi encerrada."}
	errItemLimit   = &identity.Fault{Status: 409, Code: "work_order_item_limit", Message: "A ordem atingiu o limite de 250 lançamentos."}
)

type VehicleDirectory interface {
	Get(context.Context, identity.User, uuid.UUID) (veiculos.Vehicle, error)
	MaintenanceEligible(context.Context, uuid.UUID) (bool, error)
}

type Service struct {
	repo     *Repository
	vehicles VehicleDirectory
	location *time.Location
}

func NewService(repo *Repository, vehicles VehicleDirectory) (*Service, error) {
	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return nil, err
	}
	return &Service{repo: repo, vehicles: vehicles, location: location}, nil
}

func (s *Service) authorize(ctx context.Context, actor identity.User, id uuid.UUID, permissions ...string) error {
	for _, permission := range permissions {
		if identity.HasPermission(actor, permission) {
			_, err := s.vehicles.Get(ctx, actor, id)
			return err
		}
	}
	return identity.ErrForbidden
}

func (s *Service) Plans(ctx context.Context, actor identity.User, vehicle uuid.UUID) ([]Plan, error) {
	if err := s.authorize(ctx, actor, vehicle, "maintenance.manage", "maintenance.view", "work-orders.manage"); err != nil {
		return nil, err
	}
	return s.repo.plans(ctx, vehicle)
}

func (s *Service) SavePlan(ctx context.Context, actor identity.User, vehicle, id uuid.UUID, in PlanInput) (Plan, error) {
	if err := s.authorize(ctx, actor, vehicle, "maintenance.manage"); err != nil {
		return Plan{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	baseline, err := time.Parse(time.DateOnly, in.BaselineOn)
	if err != nil || baseline.Year() < 1900 || baseline.After(s.day(time.Now())) || !validText(in.Name, 120) ||
		in.IntervalKM < 0 || in.IntervalKM > 1000000 || in.IntervalDays < 0 || in.IntervalDays > 3650 ||
		(in.IntervalKM == 0 && in.IntervalDays == 0) || !validKM(in.BaselineKM) || in.Active == nil {
		return Plan{}, errInput
	}
	var out Plan
	err = s.repo.transaction(ctx, func(repo *Repository) error {
		var before any
		action := "plan.created"
		if id != uuid.Nil {
			current, err := repo.lockPlan(ctx, id, vehicle)
			if err != nil {
				return err
			}
			before, action = current, "plan.updated"
		}
		saved, err := repo.savePlan(ctx, id, vehicle, in, baseline)
		if err != nil {
			return err
		}
		if err := repo.audit(ctx, vehicle, &actor.ID, saved.ID, action, before, saved); err != nil {
			return err
		}
		out = saved
		return nil
	})
	return out, err
}

func (s *Service) GetOdometer(ctx context.Context, actor identity.User, vehicle uuid.UUID) (Odometer, error) {
	if err := s.authorize(ctx, actor, vehicle, "maintenance.manage", "maintenance.view", "work-orders.manage"); err != nil {
		return Odometer{}, err
	}
	km, exists, err := s.repo.odometer(ctx, vehicle)
	if err == nil && !exists {
		return Odometer{}, identity.ErrNotFound
	}
	return Odometer{KM: km}, err
}

func (s *Service) RecordOdometer(ctx context.Context, actor identity.User, vehicle uuid.UUID, in OdometerInput) (Odometer, error) {
	if err := s.authorize(ctx, actor, vehicle, "maintenance.manage", "work-orders.manage"); err != nil {
		return Odometer{}, err
	}
	if !validKM(in.KM) {
		return Odometer{}, errInput
	}
	err := s.repo.transaction(ctx, func(repo *Repository) error {
		return saveReading(ctx, repo, actor, vehicle, *in.KM)
	})
	return Odometer{KM: *in.KM}, err
}

func saveReading(ctx context.Context, repo *Repository, actor identity.User, vehicle uuid.UUID, km int32) error {
	if err := repo.lockOdometer(ctx, vehicle); err != nil {
		return err
	}
	previous, exists, err := repo.odometer(ctx, vehicle)
	if err != nil {
		return err
	}
	var before any
	if exists {
		if km < previous {
			return errOdometer
		}
		if km == previous {
			return nil
		}
		before = Odometer{KM: previous}
	}
	if err := repo.setOdometer(ctx, vehicle, km); err != nil {
		return err
	}
	return repo.audit(ctx, vehicle, &actor.ID, vehicle, "odometer.recorded", before, Odometer{KM: km})
}

func (s *Service) Orders(ctx context.Context, actor identity.User, vehicle uuid.UUID, limit, offset int32) ([]Order, error) {
	if err := s.authorize(ctx, actor, vehicle, "maintenance.manage", "maintenance.view", "work-orders.manage"); err != nil {
		return nil, err
	}
	return s.repo.orders(ctx, vehicle, limit, offset)
}

func (s *Service) Order(ctx context.Context, actor identity.User, vehicle, id uuid.UUID) (Order, error) {
	if err := s.authorize(ctx, actor, vehicle, "maintenance.manage", "maintenance.view", "work-orders.manage"); err != nil {
		return Order{}, err
	}
	current, err := s.repo.order(ctx, vehicle, id, false)
	if err != nil {
		return Order{}, err
	}
	return orderDetails(ctx, s.repo, current)
}

func (s *Service) OpenOrder(ctx context.Context, actor identity.User, vehicle uuid.UUID, in OrderInput) (Order, error) {
	if err := s.authorize(ctx, actor, vehicle, "maintenance.manage", "work-orders.manage"); err != nil {
		return Order{}, err
	}
	description := strings.TrimSpace(in.Description)
	if !validText(description, 500) {
		return Order{}, errInput
	}
	var out Order
	err := s.repo.transaction(ctx, func(repo *Repository) error {
		var err error
		out, err = open(ctx, repo, vehicle, nil, &actor.ID, description, "MANUAL")
		return err
	})
	return out, err
}

func open(ctx context.Context, repo *Repository, vehicle uuid.UUID, planID, actor *uuid.UUID, description, reason string) (Order, error) {
	saved, err := repo.openOrder(ctx, vehicle, planID, description, reason)
	if err != nil {
		return Order{}, err
	}
	return saved, repo.audit(ctx, vehicle, actor, saved.ID, "work_order.opened", nil, saved)
}

func (s *Service) AddItem(ctx context.Context, actor identity.User, vehicle, id uuid.UUID, in ItemInput) (Item, error) {
	if err := s.authorize(ctx, actor, vehicle, "maintenance.manage", "work-orders.manage"); err != nil {
		return Item{}, err
	}
	in.Description = strings.TrimSpace(in.Description)
	if !validText(in.Description, 250) || (in.Kind != "PART" && in.Kind != "LABOR") ||
		in.Quantity < 1 || in.Quantity > 10000 || in.UnitCostCents == nil || *in.UnitCostCents < 0 || *in.UnitCostCents > 1000000000 {
		return Item{}, errInput
	}
	var out Item
	err := s.repo.transaction(ctx, func(repo *Repository) error {
		current, err := repo.order(ctx, vehicle, id, true)
		if err != nil {
			return err
		}
		if current.Status != "OPEN" {
			return errOrderClosed
		}
		count, err := repo.countItems(ctx, id)
		if err != nil {
			return err
		}
		if count >= 250 {
			return errItemLimit
		}
		out, err = repo.addItem(ctx, id, in)
		if err != nil {
			return err
		}
		return repo.audit(ctx, vehicle, &actor.ID, id, "work_order.item_added", nil, out)
	})
	return out, err
}

func (s *Service) CloseOrder(ctx context.Context, actor identity.User, vehicle, id uuid.UUID, input CloseInput) (Order, error) {
	if err := s.authorize(ctx, actor, vehicle, "maintenance.manage", "work-orders.manage"); err != nil {
		return Order{}, err
	}
	if !validKM(input.OdometerKM) {
		return Order{}, errInput
	}
	km := *input.OdometerKM
	var out Order
	err := s.repo.transaction(ctx, func(repo *Repository) error {
		current, err := repo.order(ctx, vehicle, id, true)
		if err != nil {
			return err
		}
		if current.Status == "CLOSED" {
			if *current.ClosedKM != km {
				return errOrderClosed
			}
			out, err = orderDetails(ctx, repo, current)
			return err
		}
		if current.PlanID != nil {
			planned, err := repo.lockPlan(ctx, *current.PlanID, vehicle)
			if err != nil {
				return err
			}
			if km < planned.BaselineKM {
				return errOdometer
			}
		}
		if err := saveReading(ctx, repo, actor, vehicle, km); err != nil {
			return err
		}
		closed, err := repo.closeOrder(ctx, vehicle, id, km)
		if err != nil {
			return err
		}
		if closed.PlanID != nil {
			if err := repo.resetPlan(ctx, *closed.PlanID, km, s.day(*closed.ClosedAt)); err != nil {
				return err
			}
		}
		out, err = orderDetails(ctx, repo, closed)
		if err != nil {
			return err
		}
		return repo.audit(ctx, vehicle, &actor.ID, id, "work_order.closed", current, out)
	})
	return out, err
}

func orderDetails(ctx context.Context, repo *Repository, current Order) (Order, error) {
	items, err := repo.items(ctx, current.ID)
	if err != nil {
		return Order{}, err
	}
	current.Items = items
	for _, item := range items {
		current.TotalCostCents += int64(item.Quantity) * item.UnitCostCents
	}
	return current, nil
}

func (s *Service) day(now time.Time) time.Time {
	today := now.In(s.location)
	return time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
}

func validKM(km *int32) bool { return km != nil && *km >= 0 && *km <= 10000000 }

func validText(value string, max int) bool {
	length := utf8.RuneCountInString(value)
	return length >= 2 && length <= max && !strings.ContainsRune(value, 0)
}
