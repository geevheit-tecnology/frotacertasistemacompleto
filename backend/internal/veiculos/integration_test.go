package veiculos

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"

	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/frotacerta/frotacerta/backend/internal/platform/httpapi"
	"github.com/frotacerta/frotacerta/backend/internal/platform/jobs"
	"github.com/frotacerta/frotacerta/backend/internal/testutil"
	"github.com/google/uuid"
	"github.com/riverqueue/river"
)

func TestVehicleAPI(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Postgres(t)
	identityService, err := identity.NewService(identity.NewRepository(pool), strings.Repeat("integration-key-", 3))
	if err != nil {
		t.Fatal(err)
	}
	const password = "Local-test-password-2026!"
	owner, err := identityService.Bootstrap(ctx, "Empresa Alpha", "Matriz", "Diretoria Alpha", "alpha@example.com", password)
	if err != nil {
		t.Fatal(err)
	}
	other, err := identityService.Bootstrap(ctx, "Empresa Beta", "Matriz", "Diretoria Beta", "beta@example.com", password)
	if err != nil {
		t.Fatal(err)
	}

	provider := &testFipeProvider{}
	service := NewService(NewRepository(pool), identityService, provider)
	auth := identity.NewHandler(identityService)
	router := httpapi.New(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, auth.Register, NewHandler(service, auth.Authenticate).Register)
	request := func(method, path, token string, body any, expected int) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != expected {
			t.Fatalf("%s %s: esperado %d, recebido %d: %s", method, path, expected, w.Code, w.Body)
		}
		return w
	}
	login := func(email string) string {
		t.Helper()
		w := request("POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": password}, 200)
		return readResponse[identity.TokenPair](t, w).AccessToken
	}

	admin := login(owner.Email)
	foreignAdmin := login(other.Email)
	active := true
	branch := func(name string) identity.Branch {
		w := request("POST", "/api/v1/branches", admin, identity.BranchInput{Name: name, Active: &active}, 201)
		return readResponse[identity.Branch](t, w)
	}
	east, west := branch("Leste"), branch("Oeste")
	foreignBranch := readResponse[identity.Branch](t, request("POST", "/api/v1/branches", foreignAdmin,
		identity.BranchInput{Name: "Beta Operações", Active: &active}, 201))
	createUser := func(role, email string, branchID uuid.UUID) string {
		userPassword := password
		request("POST", "/api/v1/users", admin, identity.UserInput{
			Name: "Operador de testes", Email: email, Role: role, BranchID: &branchID, Active: &active,
			Password: &userPassword,
		}, 201)
		return login(email)
	}
	manager := createUser("GESTOR_FROTA", "gestor@example.com", east.ID)
	viewer := createUser("FINANCEIRO", "financeiro@example.com", west.ID)
	driver := createUser("MOTORISTA", "motorista@example.com", east.ID)

	const endpoint = "/api/v1/vehicles"
	input := validInput(east.ID)
	request("GET", endpoint, "", nil, 401)
	request("POST", endpoint, viewer, input, 403)
	request("GET", endpoint, driver, nil, 403)

	mismatch := input
	mismatch.BranchID = west.ID
	request("POST", endpoint, manager, mismatch, 422)
	mismatch.BranchID = foreignBranch.ID
	request("POST", endpoint, admin, mismatch, 422)
	vehicle := readResponse[Vehicle](t, request("POST", endpoint, manager, input, 201))
	if vehicle.Status != initialStatus || vehicle.Plate != "ABC1D23" {
		t.Fatalf("veículo inesperado: %+v", vehicle)
	}
	request("POST", endpoint, admin, input, 409)
	mismatch.BranchID = foreignBranch.ID
	request("POST", endpoint, foreignAdmin, mismatch, 201)

	path := endpoint + "/" + vehicle.ID.String()
	request("GET", path, manager, nil, 200)
	request("GET", path, viewer, nil, 404)
	request("GET", path, foreignAdmin, nil, 404)
	request("GET", path+"/timeline", foreignAdmin, nil, 404)
	request("GET", endpoint+"?limit=0", admin, nil, 422)
	list := readResponse[page[Vehicle]](t, request("GET", endpoint+"?limit=1", admin, nil, 200))
	if len(list.Data) != 1 || list.Data[0].ID != vehicle.ID {
		t.Fatalf("escopo da lista incorreto: %+v", list)
	}

	request("PATCH", path+"/status", manager, StatusInput{Status: "INVALIDO", Reason: "Teste"}, 422)
	request("PATCH", path+"/status", manager, StatusInput{Status: "ATIVO", Reason: "  "}, 422)
	status := StatusInput{Status: "ATIVO", Reason: "  Entrada em operação  "}
	request("PATCH", path+"/status", manager, status, 200)
	request("PATCH", path+"/status", manager, status, 200)
	input.Model = "Modelo atualizado"
	saved := readResponse[Vehicle](t, request("PUT", path, manager, input, 200))
	if saved.Status != "ATIVO" || saved.Model != input.Model {
		t.Fatalf("edição não preservou status: %+v", saved)
	}
	timeline := readResponse[page[Event]](t, request("GET", path+"/timeline", manager, nil, 200))
	if len(timeline.Data) != 3 {
		t.Fatalf("esperados três eventos: %+v", timeline.Data)
	}
	change := timeline.Data[1]
	if change.Action != "STATUS_CHANGED" || change.Reason != "Entrada em operação" || change.ActorID == uuid.Nil ||
		!bytes.Contains(change.Before, []byte(initialStatus)) || !bytes.Contains(change.After, []byte("ATIVO")) {
		t.Fatalf("histórico de status incompleto: %+v", change)
	}

	input.BranchID = west.ID
	request("PUT", path, admin, input, 200)
	request("GET", path, manager, nil, 404)
	request("GET", path, viewer, nil, 200)
	restricted := readResponse[page[Event]](t, request("GET", path+"/timeline", viewer, nil, 200))
	if len(restricted.Data) != 0 {
		t.Fatalf("histórico anterior à transferência exposto: %+v", restricted.Data)
	}
	complete := readResponse[page[Event]](t, request("GET", path+"/timeline", admin, nil, 200))
	if len(complete.Data) != 4 {
		t.Fatalf("histórico da diretoria incompleto: %+v", complete.Data)
	}

	// A missing audit actor makes the event insert fail and must roll back the vehicle.
	failed := validInput(east.ID)
	failed.Plate, failed.Renavam, failed.Chassis = "ZZZ9999", "11111111111", "9BWZZZC1ZYP000002"
	invalidActor := owner
	invalidActor.ID = uuid.New()
	if _, err := service.Save(ctx, identity.Principal{User: invalidActor}, uuid.Nil, failed); err == nil {
		t.Fatal("gravação sem auditoria foi aceita")
	}
	request("POST", endpoint, admin, failed, 201)
	t.Run("fipe_agendada_com_cache_e_escopo", func(t *testing.T) {
		ref := &FipeReference{Code: "123456-7", Category: "trucks", YearID: "2025-3"}
		input.Fipe = ref
		request("PUT", path, admin, input, 200)
		failed.Fipe = ref
		list := readResponse[page[Vehicle]](t, request("GET", endpoint, admin, nil, 200))
		for _, item := range list.Data {
			if item.Plate == failed.Plate {
				request("PUT", endpoint+"/"+item.ID.String(), admin, failed, 200)
			}
		}
		request("GET", path+"/fipe", foreignAdmin, nil, 404)
		before := readResponse[VehicleFipe](t, request("GET", path+"/fipe", viewer, nil, 200))
		if before.Reference == nil || before.Quote != nil {
			t.Fatalf("esperada referência sem cotação: %+v", before)
		}
		years := readResponse[[]FipeYear](t, request("GET", "/api/v1/fipe/years?category=trucks&code=123456-7", admin, nil, 200))
		if len(years) != 1 || years[0].Code != ref.YearID {
			t.Fatalf("anos incorretos: %+v", years)
		}
		request("GET", "/api/v1/fipe/years?category=invalid&code=123456-7", admin, nil, 422)
		if err := jobs.Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
		worker, err := jobs.NewFipeWorker(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), service.RefreshFipe)
		if err != nil {
			t.Fatal(err)
		}
		events, stopEvents := worker.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed)
		defer stopEvents()
		if err := worker.Start(ctx); err != nil {
			t.Fatal(err)
		}
		defer func() {
			stopCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			if err := worker.StopAndCancel(stopCtx); err != nil {
				t.Error(err)
			}
		}()
		select {
		case event := <-events:
			if event.Kind != river.EventKindJobCompleted {
				t.Fatalf("job falhou: %+v", event.Job.Errors)
			}
		case <-time.After(12 * time.Second):
			t.Fatal("job FIPE não executou")
		}
		saved := readResponse[VehicleFipe](t, request("GET", path+"/fipe", viewer, nil, 200))
		if saved.Quote == nil || saved.Quote.AmountCents != 12345678 || provider.calls.Load() != 1 {
			t.Fatalf("cotação ou deduplicação incorreta: %+v, consultas: %d", saved, provider.calls.Load())
		}
		if _, err := pool.Exec(ctx, "UPDATE frotacerta_v2.fipe_quotes SET reference_period = 202401, last_attempt_at = now() - interval '2 days'"); err != nil {
			t.Fatal(err)
		}
		provider.fail.Store(true)
		if err := service.RefreshFipe(ctx, time.Now()); !errors.Is(err, ErrFipeUnavailable) {
			t.Fatalf("esperada falha do provedor: %v", err)
		}
		retained := readResponse[VehicleFipe](t, request("GET", path+"/fipe", viewer, nil, 200))
		if retained.Quote == nil || *retained.Quote != *saved.Quote {
			t.Fatalf("última cotação foi perdida: %+v", retained)
		}
		input.Fipe = nil
		request("PUT", path, admin, input, 200)
		stillLinked := readResponse[VehicleFipe](t, request("GET", path+"/fipe", viewer, nil, 200))
		if stillLinked.Reference == nil {
			t.Fatal("edição cadastral sem FIPE removeu a referência")
		}
		request("DELETE", path+"/fipe", viewer, nil, 403)
		request("DELETE", path+"/fipe", admin, nil, 204)
		cleared := readResponse[VehicleFipe](t, request("GET", path+"/fipe", viewer, nil, 200))
		if cleared.Reference != nil || cleared.Quote != nil {
			t.Fatalf("referência não removida: %+v", cleared)
		}
	})

}

func readResponse[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

type testFipeProvider struct {
	calls atomic.Int32
	fail  atomic.Bool
}

func (*testFipeProvider) Years(context.Context, string, string) ([]FipeYear, error) {
	return []FipeYear{{Code: "2025-3", Name: "2025 Diesel"}}, nil
}

func (p *testFipeProvider) Quote(context.Context, FipeReference) (ProviderQuote, error) {
	p.calls.Add(1)
	if p.fail.Load() {
		return ProviderQuote{}, errors.New("falha simulada")
	}
	now := time.Now().UTC()
	return ProviderQuote{AmountCents: 12345678, ReferenceMonth: "Mês simulado", ReferencePeriod: int32(now.Year()*100 + int(now.Month()))}, nil
}
