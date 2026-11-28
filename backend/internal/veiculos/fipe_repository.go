package veiculos

import (
	"context"
	"errors"
	"time"

	db "github.com/frotacerta/frotacerta/backend/internal/veiculos/dbgen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (r *Repository) fipe(ctx context.Context, ref *FipeReference) (VehicleFipe, error) {
	result := VehicleFipe{Reference: ref}
	row, err := r.q.GetFipeQuote(ctx, db.GetFipeQuoteParams{Category: ref.Category, Code: ref.Code, YearID: ref.YearID})
	if errors.Is(err, pgx.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return VehicleFipe{}, err
	}
	result.Quote = &FipeQuote{AmountCents: row.AmountCents.Int64, ReferenceMonth: row.ReferenceMonth, CheckedAt: row.CheckedAt.Time, Source: "parallelum"}
	return result, nil
}

func (r *Repository) fipeAttempts(ctx context.Context, day time.Time) (int64, error) {
	return r.q.CountFipeAttempts(ctx, day)
}

func (r *Repository) fipePending(ctx context.Context, day time.Time, period, limit int32) ([]FipeReference, error) {
	rows, err := r.q.ListFipePending(ctx, db.ListFipePendingParams{TodayStart: day, CurrentPeriod: period, BatchLimit: limit})
	items := make([]FipeReference, 0, len(rows))
	for _, row := range rows {
		items = append(items, FipeReference{Category: row.Category, Code: row.Code, YearID: row.YearID})
	}
	return items, err
}

func (r *Repository) claimFipe(ctx context.Context, ref FipeReference, day time.Time) (int64, error) {
	return r.q.ClaimFipeAttempt(ctx, db.ClaimFipeAttemptParams{Category: ref.Category, Code: ref.Code, YearID: ref.YearID, TodayStart: day})
}

func (r *Repository) saveFipe(ctx context.Context, ref FipeReference, quote ProviderQuote) error {
	return r.q.SaveFipeQuote(ctx, db.SaveFipeQuoteParams{
		Category: ref.Category, Code: ref.Code, YearID: ref.YearID,
		AmountCents:    pgtype.Int8{Int64: quote.AmountCents, Valid: true},
		ReferenceMonth: quote.ReferenceMonth, ReferencePeriod: quote.ReferencePeriod,
	})
}
