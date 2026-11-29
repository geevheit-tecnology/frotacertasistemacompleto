package manutencao

import (
	"context"
	"time"

	"github.com/google/uuid"
)

func (s *Service) RefreshPreventive(ctx context.Context, now time.Time) error {
	today := s.day(now)
	after := uuid.Nil
	for {
		plans, err := s.repo.activePlans(ctx, after)
		if err != nil {
			return err
		}
		if len(plans) == 0 {
			return nil
		}
		for _, plan := range plans {
			if err := s.generateOrder(ctx, plan, today); err != nil {
				return err
			}
			after = plan.id
		}
	}
}

func (s *Service) generateOrder(ctx context.Context, target activePlan, today time.Time) error {
	eligible, err := s.vehicles.MaintenanceEligible(ctx, target.vehicle)
	if err != nil || !eligible {
		return err
	}
	return s.repo.transaction(ctx, func(repo *Repository) error {
		plan, err := repo.lockPlan(ctx, target.id, target.vehicle)
		if err != nil || !plan.Active {
			return err
		}
		km, hasReading, err := repo.odometer(ctx, plan.VehicleID)
		if err != nil {
			return err
		}
		reason, err := dueReason(plan, km, hasReading, today)
		if err != nil || reason == "" {
			return err
		}
		openOrder, err := repo.hasOpenOrder(ctx, target.id)
		if err != nil || openOrder {
			return err
		}
		_, err = open(ctx, repo, plan.VehicleID, &target.id, nil, "Revisão preventiva: "+plan.Name, reason)
		return err
	})
}

func dueReason(plan Plan, km int32, hasReading bool, today time.Time) (string, error) {
	baseline, err := time.Parse(time.DateOnly, plan.BaselineOn)
	if err != nil {
		return "", err
	}
	byKM := plan.IntervalKM > 0 && hasReading && km >= plan.BaselineKM+plan.IntervalKM
	byDate := plan.IntervalDays > 0 && !today.Before(baseline.AddDate(0, 0, int(plan.IntervalDays)))
	switch {
	case byKM && byDate:
		return "BOTH", nil
	case byKM:
		return "KM", nil
	case byDate:
		return "DATE", nil
	default:
		return "", nil
	}
}
