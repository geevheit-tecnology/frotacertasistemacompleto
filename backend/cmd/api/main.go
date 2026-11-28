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

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/frotacerta/frotacerta/backend/internal/platform/config"
	"github.com/frotacerta/frotacerta/backend/internal/platform/database"
	"github.com/frotacerta/frotacerta/backend/internal/platform/httpapi"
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
	identityService, err := identity.NewService(identity.NewRepository(db.Pool()), c.JWTSecret)
	if err != nil {
		return errors.New("configuração de autenticação inválida")
	}
	server := &http.Server{Addr: c.HTTPAddr, Handler: httpapi.New(log, db, identity.NewHandler(identityService).Register), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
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
