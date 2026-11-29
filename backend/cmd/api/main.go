package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/frotacerta/frotacerta/backend/internal/app"
	"github.com/frotacerta/frotacerta/backend/internal/platform/config"
	"github.com/frotacerta/frotacerta/backend/internal/platform/database"
	"github.com/frotacerta/frotacerta/backend/internal/platform/jobs"
)

func main() {
	if err := run(); err != nil {
		slog.Error("startup_failed", "message", err.Error())
		os.Exit(1)
	}
}
func run() error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: c.LogLevel}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(ctx, c.DatabaseURL)
	if err != nil {
		return errors.New("configuração PostgreSQL inválida")
	}
	defer db.Close()
	router, services, err := app.HTTP(log, db, c.JWTSecret, os.Getenv("FIPE_TOKEN"))
	if err != nil {
		return err
	}
	var refreshFipe, refreshDocuments, refreshMaintenance func(context.Context, time.Time) error
	if os.Getenv("FIPE_SYNC_ENABLED") == "true" {
		refreshFipe = services.Vehicles.RefreshFipe
	}
	if os.Getenv("DOCUMENT_ALERTS_ENABLED") == "true" {
		refreshDocuments = services.Documents.RefreshAlerts
	}
	if os.Getenv("MAINTENANCE_SYNC_ENABLED") == "true" {
		refreshMaintenance = services.Maintenance.RefreshPreventive
	}
	if refreshFipe != nil || refreshDocuments != nil || refreshMaintenance != nil {
		worker, err := jobs.NewWorker(db.Pool(), log, refreshFipe, refreshDocuments, refreshMaintenance)
		if err != nil {
			return err
		}
		if err := worker.Start(ctx); err != nil {
			return err
		}
		defer func() {
			stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := worker.StopAndCancel(stopCtx); err != nil {
				log.Warn("river_worker_stop_failed")
			}
		}()
	}
	server := &http.Server{Addr: c.HTTPAddr, Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { log.Info("server_started", "address", c.HTTPAddr); done <- server.ListenAndServe() }()
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
