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

type documentAlertsArgs struct{}

func (documentAlertsArgs) Kind() string { return "refresh_document_alerts" }

type documentAlertsWorker struct {
	river.WorkerDefaults[documentAlertsArgs]
	refresh func(context.Context, time.Time) error
}

func (w *documentAlertsWorker) Work(ctx context.Context, _ *river.Job[documentAlertsArgs]) error {
	return w.refresh(ctx, time.Now())
}

type maintenanceArgs struct{}

func (maintenanceArgs) Kind() string { return "generate_preventive_maintenance" }

type maintenanceWorker struct {
	river.WorkerDefaults[maintenanceArgs]
	refresh func(context.Context, time.Time) error
}

func (w *maintenanceWorker) Work(ctx context.Context, _ *river.Job[maintenanceArgs]) error {
	return w.refresh(ctx, time.Now())
}

func NewFipeWorker(pool *pgxpool.Pool, logger *slog.Logger, refresh func(context.Context, time.Time) error) (*river.Client[pgx.Tx], error) {
	return NewWorker(pool, logger, refresh, nil, nil)
}

func NewWorker(pool *pgxpool.Pool, logger *slog.Logger, refreshFipe, refreshDocuments, refreshMaintenance func(context.Context, time.Time) error) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	queues := map[string]river.QueueConfig{}
	periodic := []*river.PeriodicJob{}
	if refreshFipe != nil {
		river.AddWorker(workers, &fipeWorker{refresh: refreshFipe})
		queues["fipe"] = river.QueueConfig{MaxWorkers: 1}
		const interval = 6 * time.Hour
		periodic = append(periodic, river.NewPeriodicJob(river.PeriodicInterval(interval), func() (river.JobArgs, *river.InsertOpts) {
			return fipeArgs{}, &river.InsertOpts{Queue: "fipe", MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByPeriod: interval}}
		}, &river.PeriodicJobOpts{RunOnStart: true}))
	}
	if refreshDocuments != nil {
		river.AddWorker(workers, &documentAlertsWorker{refresh: refreshDocuments})
		queues["document_alerts"] = river.QueueConfig{MaxWorkers: 1}
		const interval = time.Hour
		periodic = append(periodic, river.NewPeriodicJob(river.PeriodicInterval(interval), func() (river.JobArgs, *river.InsertOpts) {
			return documentAlertsArgs{}, &river.InsertOpts{Queue: "document_alerts", MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByPeriod: interval}}
		}, &river.PeriodicJobOpts{RunOnStart: true}))
	}
	if refreshMaintenance != nil {
		river.AddWorker(workers, &maintenanceWorker{refresh: refreshMaintenance})
		queues["preventive_maintenance"] = river.QueueConfig{MaxWorkers: 1}
		const interval = time.Hour
		periodic = append(periodic, river.NewPeriodicJob(river.PeriodicInterval(interval), func() (river.JobArgs, *river.InsertOpts) {
			return maintenanceArgs{}, &river.InsertOpts{Queue: "preventive_maintenance", MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByPeriod: interval}}
		}, &river.PeriodicJobOpts{RunOnStart: true}))
	}
	return river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger: logger, Schema: schema, Workers: workers,
		Queues: queues, JobTimeout: 10 * time.Minute, PeriodicJobs: periodic,
	})
}
