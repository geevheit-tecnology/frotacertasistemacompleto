package app

import (
	"errors"
	"log/slog"
	"net/http"
	"os"

	"github.com/frotacerta/frotacerta/backend/internal/documentos"
	"github.com/frotacerta/frotacerta/backend/internal/garantias"
	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/frotacerta/frotacerta/backend/internal/integracoes/parallelum"
	"github.com/frotacerta/frotacerta/backend/internal/manutencao"
	"github.com/frotacerta/frotacerta/backend/internal/platform/database"
	"github.com/frotacerta/frotacerta/backend/internal/platform/httpapi"
	"github.com/frotacerta/frotacerta/backend/internal/veiculos"
	"github.com/go-chi/chi/v5"
)

type Services struct {
	Vehicles    *veiculos.Service
	Documents   *documentos.Service
	Maintenance *manutencao.Service
}

func HTTP(log *slog.Logger, db *database.Repository, jwtSecret, fipeToken string) (http.Handler, Services, error) {
	identityService, err := identity.NewService(identity.NewRepository(db.Pool()), jwtSecret)
	if err != nil {
		return nil, Services{}, errors.New("configuração de autenticação inválida")
	}
	identityHandler := identity.NewHandler(identityService)
	vehicleService := veiculos.NewService(veiculos.NewRepository(db.Pool()), identityService, parallelum.New(fipeToken))
	vehicleHandler := veiculos.NewHandler(vehicleService, identityHandler.Authenticate)
	documentService := documentos.NewService(documentos.NewRepository(db.Pool()), vehicleService)
	documentHandler := documentos.NewHandler(documentService, identityHandler.Authenticate)
	maintenanceService, err := manutencao.NewService(manutencao.NewRepository(db.Pool()), vehicleService)
	if err != nil {
		return nil, Services{}, err
	}
	maintenanceHandler := manutencao.NewHandler(maintenanceService, identityHandler.Authenticate)
	warrantyService, err := garantias.NewService(garantias.NewRepository(db.Pool()), vehicleService, maintenanceService)
	if err != nil {
		return nil, Services{}, err
	}
	warrantyHandler := garantias.NewHandler(warrantyService, identityHandler.Authenticate)
	setupKey := os.Getenv("INSTALLATION_SETUP_CODE")
	registerSetup := func(r chi.Router) { identityHandler.RegisterSetup(r, setupKey) }
	return httpapi.New(log, db, identityHandler.Register, vehicleHandler.Register, documentHandler.Register, maintenanceHandler.Register, warrantyHandler.Register, registerSetup), Services{Vehicles: vehicleService, Documents: documentService, Maintenance: maintenanceService}, nil
}
