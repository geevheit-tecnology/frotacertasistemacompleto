package garantias

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	db "github.com/frotacerta/frotacerta/backend/internal/garantias/dbgen"
	"github.com/frotacerta/frotacerta/backend/internal/identity"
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

func (r *Repository) transaction(ctx context.Context, work func(*Repository) error) error {
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return work(&Repository{pool: r.pool, q: r.q.WithTx(tx)})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.ErrNotFound
	}
	var conflict *pgconn.PgError
	if errors.As(err, &conflict) && conflict.Code == "23505" {
		return identity.ErrConflict
	}
	return err
}

func warranty(row db.FrotacertaV2Warranty) Warranty {
	out := Warranty{
		Input: Input{OrderID: row.OrderID, ItemID: row.ItemID, Supplier: row.Supplier, Invoice: row.Invoice},
		ID:    row.ID, VehicleID: row.VehicleID, ItemKind: row.ItemKind, ItemDescription: row.ItemDescription,
		StartsOn: row.StartsOn.Time.Format(time.DateOnly), StartsKM: row.StartsKm,
	}
	if row.ExpiresOn.Valid {
		date := row.ExpiresOn.Time.Format(time.DateOnly)
		out.ExpiresOn = &date
	}
	if row.ExpiresKm.Valid {
		out.ExpiresKM = &row.ExpiresKm.Int32
	}
	return out
}

func failure(row db.FrotacertaV2WarrantyFailure) Failure {
	return Failure{ID: row.ID, WarrantyID: row.WarrantyID, OccurredOn: row.OccurredOn.Time.Format(time.DateOnly),
		OdometerKM: row.OdometerKm, Description: row.Description, Covered: row.Covered, ClaimID: row.ClaimID}
}

func claim(row db.FrotacertaV2WarrantyClaim, supplier, invoice string) Claim {
	return Claim{ID: row.ID, WarrantyID: row.WarrantyID, FailureID: row.FailureID, Supplier: supplier, Invoice: invoice,
		Status: row.Status, Notes: row.Notes, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
}

func listedClaim(row db.ListWarrantyClaimsRow) Claim {
	return claim(db.FrotacertaV2WarrantyClaim{
		ID: row.ID, WarrantyID: row.WarrantyID, FailureID: row.FailureID,
		Status: row.Status, Notes: row.Notes, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, row.Supplier, row.Invoice)
}

func (r *Repository) create(ctx context.Context, value Warranty, start time.Time, expires *time.Time) (Warranty, error) {
	args := db.CreateWarrantyParams{
		ID: uuid.New(), VehicleID: value.VehicleID, OrderID: value.OrderID, ItemID: value.ItemID,
		ItemKind: value.ItemKind, ItemDescription: value.ItemDescription, Supplier: value.Supplier, Invoice: value.Invoice,
		StartsOn: pgtype.Date{Time: start, Valid: true}, StartsKm: value.StartsKM,
	}
	if expires != nil {
		args.ExpiresOn = pgtype.Date{Time: *expires, Valid: true}
	}
	if value.ExpiresKM != nil {
		args.ExpiresKm = pgtype.Int4{Int32: *value.ExpiresKM, Valid: true}
	}
	row, err := r.q.CreateWarranty(ctx, args)
	return warranty(row), err
}

func (r *Repository) list(ctx context.Context, vehicle uuid.UUID, limit, offset int32) ([]Warranty, error) {
	rows, err := r.q.ListWarranties(ctx, db.ListWarrantiesParams{VehicleID: vehicle, PageLimit: limit, PageOffset: offset})
	out := make([]Warranty, 0, len(rows))
	for _, row := range rows {
		out = append(out, warranty(row))
	}
	return out, err
}

func (r *Repository) lock(ctx context.Context, vehicle, id uuid.UUID) (Warranty, error) {
	row, err := r.q.LockWarranty(ctx, db.LockWarrantyParams{VehicleID: vehicle, ID: id})
	return warranty(row), err
}

func (r *Repository) findFailure(ctx context.Context, warrantyID, requestID uuid.UUID) (Failure, bool, error) {
	row, err := r.q.FindWarrantyFailure(ctx, db.FindWarrantyFailureParams{WarrantyID: warrantyID, RequestID: requestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Failure{}, false, nil
	}
	return failure(row), err == nil, err
}

func (r *Repository) createFailure(ctx context.Context, warrantyID uuid.UUID, input FailureInput, occurred time.Time, covered bool) (Failure, error) {
	row, err := r.q.CreateWarrantyFailure(ctx, db.CreateWarrantyFailureParams{
		ID: uuid.New(), WarrantyID: warrantyID, RequestID: input.RequestID, OccurredOn: pgtype.Date{Time: occurred, Valid: true},
		OdometerKm: *input.OdometerKM, Description: input.Description, Covered: covered,
	})
	return failure(row), err
}

func (r *Repository) activeClaim(ctx context.Context, w Warranty) (Claim, bool, error) {
	row, err := r.q.FindActiveWarrantyClaim(ctx, w.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Claim{}, false, nil
	}
	return claim(row, w.Supplier, w.Invoice), err == nil, err
}

func (r *Repository) openClaim(ctx context.Context, w Warranty, failureID uuid.UUID) (Claim, error) {
	row, err := r.q.OpenWarrantyClaim(ctx, db.OpenWarrantyClaimParams{ID: uuid.New(), WarrantyID: w.ID, FailureID: failureID})
	return claim(row, w.Supplier, w.Invoice), err
}

func (r *Repository) linkClaim(ctx context.Context, failureID, claimID uuid.UUID) error {
	return r.q.LinkWarrantyFailureClaim(ctx, db.LinkWarrantyFailureClaimParams{ID: failureID, ClaimID: &claimID})
}

func (r *Repository) claims(ctx context.Context, vehicle uuid.UUID, activeOnly bool, limit, offset int32) ([]Claim, error) {
	rows, err := r.q.ListWarrantyClaims(ctx, db.ListWarrantyClaimsParams{VehicleID: vehicle, ActiveOnly: activeOnly, PageLimit: limit, PageOffset: offset})
	out := make([]Claim, 0, len(rows))
	for _, row := range rows {
		out = append(out, listedClaim(row))
	}
	return out, err
}

func (r *Repository) lockClaim(ctx context.Context, vehicle, id uuid.UUID) (Claim, error) {
	row, err := r.q.LockWarrantyClaim(ctx, db.LockWarrantyClaimParams{VehicleID: vehicle, ID: id})
	return listedClaim(db.ListWarrantyClaimsRow(row)), err
}

func (r *Repository) updateClaim(ctx context.Context, current Claim, input ClaimInput) (Claim, error) {
	row, err := r.q.UpdateWarrantyClaim(ctx, db.UpdateWarrantyClaimParams{ID: current.ID, Status: input.Status, Notes: input.Notes})
	return claim(row, current.Supplier, current.Invoice), err
}

func (r *Repository) audit(ctx context.Context, vehicle, actor, entity uuid.UUID, action string, before, after any) error {
	bytes, err := json.Marshal(map[string]any{"before": before, "after": after})
	if err != nil {
		return err
	}
	return r.q.AddWarrantyAudit(ctx, db.AddWarrantyAuditParams{ID: uuid.New(), VehicleID: vehicle, ActorID: actor,
		EntityID: entity, Action: action, Changes: bytes})
}
