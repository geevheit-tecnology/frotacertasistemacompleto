package manutencao

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	db "github.com/frotacerta/frotacerta/backend/internal/manutencao/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, q: db.New(pool)}
}

func (r *Repository) transaction(ctx context.Context, fn func(*Repository) error) error {
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&Repository{pool: r.pool, q: r.q.WithTx(tx)})
	})
	return databaseError(err)
}

func databaseError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return identity.ErrConflict
	}
	return err
}

func dateValue(day time.Time) pgtype.Date { return pgtype.Date{Time: day, Valid: true} }

func plan(row db.FrotacertaV2MaintenancePlan) Plan {
	return Plan{ID: row.ID, VehicleID: row.VehicleID, Name: row.Name, IntervalKM: row.IntervalKm,
		IntervalDays: row.IntervalDays, BaselineKM: row.BaselineKm, BaselineOn: row.BaselineOn.Time.Format(time.DateOnly), Active: row.Active}
}

func order(row db.FrotacertaV2MaintenanceOrder) Order {
	out := Order{ID: row.ID, VehicleID: row.VehicleID, PlanID: row.PlanID, Description: row.Description,
		Status: row.Status, DueReason: row.DueReason, OpenedAt: row.OpenedAt, Items: []Item{}}
	if row.ClosedAt.Valid {
		out.ClosedAt = &row.ClosedAt.Time
	}
	if row.ClosedKm.Valid {
		out.ClosedKM = &row.ClosedKm.Int32
	}
	return out
}

func item(row db.FrotacertaV2MaintenanceOrderItem) Item {
	return Item{ID: row.ID, Kind: row.Kind, Description: row.Description, Quantity: row.Quantity, UnitCostCents: row.UnitCostCents}
}

func (r *Repository) plans(ctx context.Context, vehicle uuid.UUID) ([]Plan, error) {
	rows, err := r.q.ListPlans(ctx, vehicle)
	out := make([]Plan, 0, len(rows))
	for _, row := range rows {
		out = append(out, plan(row))
	}
	return out, err
}

func (r *Repository) savePlan(ctx context.Context, id, vehicle uuid.UUID, in PlanInput, baseline time.Time) (Plan, error) {
	args := db.CreatePlanParams{ID: id, VehicleID: vehicle, Name: in.Name, IntervalKm: in.IntervalKM,
		IntervalDays: in.IntervalDays, BaselineKm: *in.BaselineKM, BaselineOn: dateValue(baseline), Active: *in.Active}
	if id == uuid.Nil {
		args.ID = uuid.New()
		row, err := r.q.CreatePlan(ctx, args)
		return plan(row), err
	}
	row, err := r.q.UpdatePlan(ctx, db.UpdatePlanParams(args))
	return plan(row), err
}

func (r *Repository) lockPlan(ctx context.Context, id, vehicle uuid.UUID) (Plan, error) {
	row, err := r.q.LockPlan(ctx, db.LockPlanParams{ID: id, VehicleID: vehicle})
	return plan(row), err
}

type activePlan struct {
	id, vehicle uuid.UUID
}

func (r *Repository) activePlans(ctx context.Context, after uuid.UUID) ([]activePlan, error) {
	rows, err := r.q.ListActivePlans(ctx, after)
	out := make([]activePlan, 0, len(rows))
	for _, row := range rows {
		out = append(out, activePlan{id: row.ID, vehicle: row.VehicleID})
	}
	return out, err
}

func (r *Repository) resetPlan(ctx context.Context, id uuid.UUID, km int32, day time.Time) error {
	return r.q.ResetPlanBaseline(ctx, db.ResetPlanBaselineParams{ID: id, BaselineKm: km, BaselineOn: dateValue(day)})
}

func (r *Repository) openOrder(ctx context.Context, vehicle uuid.UUID, planID *uuid.UUID, description, reason string) (Order, error) {
	row, err := r.q.OpenOrder(ctx, db.OpenOrderParams{ID: uuid.New(), VehicleID: vehicle, PlanID: planID, Description: description, DueReason: reason})
	return order(row), err
}

func (r *Repository) hasOpenOrder(ctx context.Context, planID uuid.UUID) (bool, error) {
	return r.q.HasOpenOrder(ctx, &planID)
}

func (r *Repository) order(ctx context.Context, vehicle, id uuid.UUID, lock bool) (Order, error) {
	if lock {
		row, err := r.q.LockOrder(ctx, db.LockOrderParams{ID: id, VehicleID: vehicle})
		return order(row), databaseError(err)
	}
	row, err := r.q.GetOrder(ctx, db.GetOrderParams{ID: id, VehicleID: vehicle})
	return order(row), databaseError(err)
}

func (r *Repository) orders(ctx context.Context, vehicle uuid.UUID, limit, offset int32) ([]Order, error) {
	rows, err := r.q.ListOrders(ctx, db.ListOrdersParams{VehicleID: vehicle, PageLimit: limit, PageOffset: offset})
	out := make([]Order, 0, len(rows))
	for _, row := range rows {
		value := order(db.FrotacertaV2MaintenanceOrder{
			ID: row.ID, VehicleID: row.VehicleID, PlanID: row.PlanID, Description: row.Description, Status: row.Status,
			DueReason: row.DueReason, OpenedAt: row.OpenedAt, ClosedAt: row.ClosedAt, ClosedKm: row.ClosedKm,
		})
		value.TotalCostCents = row.TotalCostCents
		out = append(out, value)
	}
	return out, err
}

func (r *Repository) closeOrder(ctx context.Context, vehicle, id uuid.UUID, km int32) (Order, error) {
	row, err := r.q.CloseOrder(ctx, db.CloseOrderParams{ID: id, VehicleID: vehicle, ClosedKm: pgtype.Int4{Int32: km, Valid: true}})
	return order(row), err
}

func (r *Repository) items(ctx context.Context, id uuid.UUID) ([]Item, error) {
	rows, err := r.q.ListOrderItems(ctx, id)
	out := make([]Item, 0, len(rows))
	for _, row := range rows {
		out = append(out, item(row))
	}
	return out, err
}

func (r *Repository) countItems(ctx context.Context, id uuid.UUID) (int64, error) {
	return r.q.CountOrderItems(ctx, id)
}

func (r *Repository) addItem(ctx context.Context, id uuid.UUID, in ItemInput) (Item, error) {
	row, err := r.q.AddOrderItem(ctx, db.AddOrderItemParams{ID: uuid.New(), OrderID: id, Kind: in.Kind,
		Description: in.Description, Quantity: in.Quantity, UnitCostCents: *in.UnitCostCents})
	return item(row), err
}

func (r *Repository) odometer(ctx context.Context, vehicle uuid.UUID) (int32, bool, error) {
	km, err := r.q.GetOdometer(ctx, vehicle)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return km, err == nil, err
}

func (r *Repository) lockOdometer(ctx context.Context, vehicle uuid.UUID) error {
	return r.q.LockOdometer(ctx, vehicle)
}

func (r *Repository) setOdometer(ctx context.Context, vehicle uuid.UUID, km int32) error {
	return r.q.SetOdometer(ctx, db.SetOdometerParams{VehicleID: vehicle, Km: km})
}

func (r *Repository) audit(ctx context.Context, vehicle uuid.UUID, actor *uuid.UUID, entity uuid.UUID, action string, before, after any) error {
	data, err := json.Marshal(map[string]any{"before": before, "after": after})
	if err != nil {
		return err
	}
	return r.q.AddMaintenanceAudit(ctx, db.AddMaintenanceAuditParams{ID: uuid.New(), VehicleID: vehicle, ActorID: actor,
		EntityID: entity, Action: action, Changes: data})
}
