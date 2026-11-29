package database

import (
	"context"
	"fmt"
	"github.com/frotacerta/frotacerta/backend/internal/platform/dbgen"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}

func Open(ctx context.Context, connection string) (*Repository, error) {
	return OpenWithLimit(ctx, connection, 10)
}

func OpenWithLimit(ctx context.Context, connection string, maxConns int32) (*Repository, error) {
	config, err := pgxpool.ParseConfig(connection)
	if err != nil {
		return nil, err
	}
	config.MaxConns = maxConns
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	return &Repository{pool: pool, queries: dbgen.New(pool)}, nil
}

func (r *Repository) Ready(ctx context.Context) error {
	version, err := r.queries.GetSchemaVersion(ctx)
	if err != nil {
		return err
	}
	if version < 9 {
		return fmt.Errorf("migrations pendentes")
	}
	return nil
}
func (r *Repository) Close() { r.pool.Close() }

func (r *Repository) Pool() *pgxpool.Pool { return r.pool }
