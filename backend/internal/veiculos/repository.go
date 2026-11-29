package veiculos

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	db "github.com/frotacerta/frotacerta/backend/internal/veiculos/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&Repository{pool: r.pool, q: r.q.WithTx(tx)})
	})
}

func vehicleFromRow(row db.FrotacertaV2Vehicle) Vehicle {
	return Vehicle{ID: row.ID, Status: row.Status, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		Input: Input{Plate: row.Plate, Renavam: row.Renavam, Chassis: row.Chassis, Prefix: row.Prefix,
			Brand: row.Brand, Model: row.Model, Year: row.Year, Type: row.Type, BranchID: row.BranchID, CostCenter: row.CostCenter,
			Fipe: fipeReference(row.FipeCategory, row.FipeCode, row.FipeYearID)}}
}

func (r *Repository) list(ctx context.Context, actor identity.User, limit, offset int32) ([]Vehicle, error) {
	rows, err := r.q.ListVehicles(ctx, db.ListVehiclesParams{CompanyID: actor.CompanyID, ScopeBranch: actor.BranchID, PageLimit: limit, PageOffset: offset})
	items := make([]Vehicle, 0, len(rows))
	for _, row := range rows {
		items = append(items, vehicleFromRow(row))
	}
	return items, err
}

func (r *Repository) get(ctx context.Context, actor identity.User, id uuid.UUID) (Vehicle, error) {
	row, err := r.q.GetVehicle(ctx, db.GetVehicleParams{ID: id, CompanyID: actor.CompanyID, ScopeBranch: actor.BranchID})
	return vehicleFromRow(row), databaseError(err)
}

func (r *Repository) lock(ctx context.Context, actor identity.User, id uuid.UUID) (Vehicle, error) {
	row, err := r.q.LockVehicle(ctx, db.LockVehicleParams{ID: id, CompanyID: actor.CompanyID, ScopeBranch: actor.BranchID})
	return vehicleFromRow(row), databaseError(err)
}

func (r *Repository) save(ctx context.Context, company uuid.UUID, v Vehicle, create bool) (Vehicle, error) {
	args := db.CreateVehicleParams{ID: v.ID, CompanyID: company, BranchID: v.BranchID, Plate: v.Plate,
		Renavam: v.Renavam, Chassis: v.Chassis, Prefix: v.Prefix, Brand: v.Brand, Model: v.Model,
		Year: v.Year, Type: v.Type, CostCenter: v.CostCenter, Status: v.Status}
	if v.Fipe != nil {
		args.FipeCategory, args.FipeCode, args.FipeYearID = v.Fipe.Category, v.Fipe.Code, v.Fipe.YearID
	}
	if create {
		row, err := r.q.CreateVehicle(ctx, args)
		return vehicleFromRow(row), databaseError(err)
	}
	row, err := r.q.UpdateVehicle(ctx, db.UpdateVehicleParams(args))
	return vehicleFromRow(row), databaseError(err)
}

func (r *Repository) record(ctx context.Context, actor uuid.UUID, before *Vehicle, after Vehicle, action, reason string) error {
	var previous []byte
	branch := &after.BranchID
	if before != nil {
		var err error
		previous, err = json.Marshal(before)
		if err != nil {
			return err
		}
		if before.BranchID != after.BranchID {
			branch = nil
		}
	}
	current, err := json.Marshal(after)
	if err != nil {
		return err
	}
	return r.q.AddTimelineEvent(ctx, db.AddTimelineEventParams{ID: uuid.New(), ActorID: actor, VehicleID: after.ID,
		BranchID: branch, Action: action, BeforeData: previous, AfterData: current, Reason: reason})
}

func (r *Repository) timeline(ctx context.Context, actor identity.User, id uuid.UUID, limit, offset int32) ([]Event, error) {
	rows, err := r.q.ListTimeline(ctx, db.ListTimelineParams{ID: id, CompanyID: actor.CompanyID, ScopeBranch: actor.BranchID, PageLimit: limit, PageOffset: offset})
	items := make([]Event, 0, len(rows))
	for _, e := range rows {
		items = append(items, Event{ID: e.ID, ActorID: e.ActorID, Action: e.Action, Before: e.BeforeData,
			After: e.AfterData, Reason: e.Reason, CreatedAt: e.CreatedAt})
	}
	return items, err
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

func (r *Repository) lifecycleStatus(ctx context.Context, id uuid.UUID) (string, error) {
	return r.q.VehicleLifecycleStatus(ctx, id)
}
