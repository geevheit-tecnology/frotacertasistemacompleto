package server

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"sync"

	"github.com/frotacerta/frotacerta/backend/internal/app"
	"github.com/frotacerta/frotacerta/backend/internal/platform/config"
	"github.com/frotacerta/frotacerta/backend/internal/platform/database"
	"github.com/frotacerta/frotacerta/backend/internal/platform/httpapi"
)

var handler = sync.OnceValue(func() http.Handler {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("vercel_configuration_failed", "reason", err.Error())
		return nil
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	db, err := database.OpenWithLimit(context.Background(), cfg.DatabaseURL, 2)
	if err != nil {
		log.Error("vercel_database_configuration_failed")
		return nil
	}
	router, _, err := app.HTTP(log, db, cfg.JWTSecret, os.Getenv("FIPE_TOKEN"))
	if err != nil {
		db.Close()
		log.Error("vercel_auth_configuration_failed")
		return nil
	}
	return router
})

// ServeHTTP is the HTTP entry point used by the Vercel Go runtime bridge.
func ServeHTTP(w http.ResponseWriter, r *http.Request) {
	router := handler()
	if router == nil {
		httpapi.WriteError(w, r, http.StatusServiceUnavailable, "configuration_unavailable", "Configuração da API indisponível.")
		return
	}
	router.ServeHTTP(w, r)
}
