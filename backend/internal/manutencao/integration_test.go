package manutencao_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/frotacerta/frotacerta/backend/internal/app"
	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/frotacerta/frotacerta/backend/internal/manutencao"
	"github.com/frotacerta/frotacerta/backend/internal/platform/database"
	"github.com/frotacerta/frotacerta/backend/internal/platform/jobs"
	"github.com/frotacerta/frotacerta/backend/internal/testutil"
	"github.com/frotacerta/frotacerta/backend/internal/veiculos"
	"github.com/riverqueue/river"
)

func TestMaintenanceAPI(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Postgres(t)
	const password = "Local-test-password-2026!"
	secret := strings.Repeat("maintenance-test-", 3)
	identities, err := identity.NewService(identity.NewRepository(pool), secret)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := identities.Bootstrap(ctx, "Empresa Frota", "Matriz", "Diretoria Frota", "maintenance@example.com", password)
	if err != nil {
		t.Fatal(err)
	}
	other, err := identities.Bootstrap(ctx, "Outra Empresa", "Matriz", "Outra Diretoria", "other@example.com", password)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(ctx, pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	router, services, err := app.HTTP(log, db, secret, "")
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, token string, payload any, status int) []byte {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s retornou %d, esperado %d: %s", method, path, response.Code, status, response.Body.String())
		}
		return response.Body.Bytes()
	}
	login := func(email string) string {
		return decode[identity.TokenPair](t, request("POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": password}, 200)).AccessToken
	}
	admin, foreign := login(owner.Email), login(other.Email)
	branches := "/api/v1/branches"
	matriz := decode[struct{ Data []identity.Branch }](t, request("GET", branches, admin, nil, 200)).Data[0]
	filial := decode[identity.Branch](t, request("POST", branches, admin, identity.BranchInput{Name: "Filial isolada", Active: new(true)}, 201))
	request("POST", "/api/v1/users", admin, identity.UserInput{
		Name: "Manutenção", Email: "filial@example.com", Password: new(password), Role: "MANUTENCAO", BranchID: &filial.ID, Active: new(true),
	}, 201)
	branchUser := login("filial@example.com")
	vehicle := decode[veiculos.Vehicle](t, request("POST", "/api/v1/vehicles", admin, veiculos.Input{
		Plate: "ABC1D23", Renavam: "01234567890", Chassis: "9BWZZZC1ZYP000001", Prefix: "001",
		Brand: "Marca", Model: "Modelo", Year: 2025, Type: "Caminhão", BranchID: matriz.ID, CostCenter: "Frota",
	}, 201))
	path := "/api/v1/vehicles/" + vehicle.ID.String()
	plans, orders, odometer := path+"/maintenance-plans", path+"/work-orders", path+"/maintenance-odometer"
	request("GET", plans, "", nil, 401)
	request("GET", orders, foreign, nil, 404)
	request("GET", plans, branchUser, nil, 404)
	request("GET", odometer, admin, nil, 404)
	request("POST", odometer, admin, manutencao.OdometerInput{KM: new(int32(1000))}, 201)
	request("POST", odometer, admin, manutencao.OdometerInput{KM: new(int32(999))}, 422)

	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(location)
	planInput := manutencao.PlanInput{Name: "Revisão KM", IntervalKM: 100, IntervalDays: 10,
		BaselineKM: new(int32(1000)), BaselineOn: now.Format(time.DateOnly), Active: new(true)}
	invalid := planInput
	invalid.IntervalKM, invalid.IntervalDays = 0, 0
	request("POST", plans, admin, invalid, 422)
	kmPlan := decode[manutencao.Plan](t, request("POST", plans, admin, planInput, 201))
	dateInput := planInput
	dateInput.Name, dateInput.IntervalKM, dateInput.IntervalDays = "Revisão por prazo", 0, 5
	dateInput.BaselineOn = now.AddDate(0, 0, -5).Format(time.DateOnly)
	datePlan := decode[manutencao.Plan](t, request("POST", plans, admin, dateInput, 201))
	request("POST", odometer, admin, manutencao.OdometerInput{KM: new(int32(1100))}, 201)

	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	worker, err := jobs.NewWorker(pool, log, nil, nil, services.Maintenance.RefreshPreventive)
	if err != nil {
		t.Fatal(err)
	}
	events, stopEvents := worker.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed)
	defer stopEvents()
	if err := worker.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stop, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := worker.StopAndCancel(stop); err != nil {
			t.Error(err)
		}
	}()
	select {
	case event := <-events:
		if event.Kind != river.EventKindJobCompleted {
			t.Fatalf("job falhou: %+v", event.Job.Errors)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("job preventivo não executou")
	}
	readOrders := func() []manutencao.Order {
		return decode[struct{ Data []manutencao.Order }](t, request("GET", orders, admin, nil, 200)).Data
	}
	if err := services.Maintenance.RefreshPreventive(ctx, now); err != nil {
		t.Fatal(err)
	}
	initial := readOrders()
	if len(initial) != 2 {
		t.Fatalf("esperadas apenas duas OS preventivas: %+v", initial)
	}
	var kmOrder, dateOrder manutencao.Order
	for _, order := range initial {
		switch order.DueReason {
		case "KM":
			kmOrder = order
		case "DATE":
			dateOrder = order
		}
	}
	if kmOrder.PlanID == nil || *kmOrder.PlanID != kmPlan.ID || dateOrder.PlanID == nil || *dateOrder.PlanID != datePlan.ID {
		t.Fatalf("planos ou motivos incorretos: %+v", initial)
	}
	orderPath := orders + "/" + kmOrder.ID.String()
	request("POST", orderPath+"/items", admin, manutencao.ItemInput{
		Kind: "PART", Description: "Filtro de óleo", Quantity: 2, UnitCostCents: new(int64(5000)),
	}, 201)
	request("POST", orderPath+"/items", admin, manutencao.ItemInput{
		Kind: "LABOR", Description: "Troca de filtros", Quantity: 1, UnitCostCents: new(int64(15000)),
	}, 201)
	request("POST", orderPath+"/close", admin, manutencao.CloseInput{OdometerKM: new(int32(1099))}, 422)
	closed := decode[manutencao.Order](t, request("POST", orderPath+"/close", admin, manutencao.CloseInput{OdometerKM: new(int32(1100))}, 200))
	if closed.Status != "CLOSED" || len(closed.Items) != 2 || closed.TotalCostCents != 25000 {
		t.Fatalf("encerramento incorreto: %+v", closed)
	}
	request("POST", orderPath+"/close", admin, manutencao.CloseInput{OdometerKM: new(int32(1100))}, 200)
	request("POST", orderPath+"/items", admin, manutencao.ItemInput{
		Kind: "PART", Description: "Peça atrasada", Quantity: 1, UnitCostCents: new(int64(1)),
	}, 409)
	if err := services.Maintenance.RefreshPreventive(ctx, now); err != nil {
		t.Fatal(err)
	}
	history := readOrders()
	if len(history) != 2 {
		t.Fatal("encerrou e abriu outra OS sem vencer o novo ciclo")
	}
	currentPlans := decode[struct{ Data []manutencao.Plan }](t, request("GET", plans, admin, nil, 200)).Data
	for _, plan := range currentPlans {
		if plan.ID == kmPlan.ID && (plan.BaselineKM != 1100 || plan.BaselineOn != now.Format(time.DateOnly)) {
			t.Fatalf("ciclo não foi reiniciado: %+v", plan)
		}
	}
	request("POST", odometer, admin, manutencao.OdometerInput{KM: new(int32(1200))}, 201)
	if err := services.Maintenance.RefreshPreventive(ctx, now); err != nil {
		t.Fatal(err)
	}
	if len(readOrders()) != 3 {
		t.Fatal("novo ciclo não abriu nova OS")
	}
	manual := decode[manutencao.Order](t, request("POST", orders, admin, manutencao.OrderInput{Description: "Verificar luz do painel"}, 201))
	if manual.DueReason != "MANUAL" || manual.PlanID != nil {
		t.Fatalf("ordem manual incorreta: %+v", manual)
	}
	var auditCount int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM frotacerta_v2.maintenance_audit WHERE entity_id=$1 AND action='work_order.closed'", kmOrder.ID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("auditoria de encerramento incorreta: %d, %v", auditCount, err)
	}
}

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	return result
}
