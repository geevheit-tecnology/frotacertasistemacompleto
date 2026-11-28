package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

const schema = "frotacerta_v2"

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), &rivermigrate.Config{Schema: schema})
	if err != nil {
		return err
	}
	_, err = migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}

type fipeArgs struct{}

func (fipeArgs) Kind() string { return "refresh_fipe" }

type fipeWorker struct {
	river.WorkerDefaults[fipeArgs]
	refresh func(context.Context, time.Time) error
}

func (w *fipeWorker) Work(ctx context.Context, _ *river.Job[fipeArgs]) error {
	return w.refresh(ctx, time.Now())
}

func NewFipeWorker(pool *pgxpool.Pool, logger *slog.Logger, refresh func(context.Context, time.Time) error) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &fipeWorker{refresh: refresh})
	return river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger: logger, Schema: schema, Workers: workers,
		Queues:     map[string]river.QueueConfig{"fipe": {MaxWorkers: 1}},
		JobTimeout: 10 * time.Minute,
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(river.PeriodicInterval(6*time.Hour), func() (river.JobArgs, *river.InsertOpts) {
				return fipeArgs{}, &river.InsertOpts{Queue: "fipe", MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByPeriod: 6 * time.Hour}}
			}, &river.PeriodicJobOpts{RunOnStart: true}),
		},
	})
}
