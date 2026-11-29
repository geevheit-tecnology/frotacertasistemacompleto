package documentos_test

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
	"github.com/frotacerta/frotacerta/backend/internal/documentos"
	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/frotacerta/frotacerta/backend/internal/platform/database"
	"github.com/frotacerta/frotacerta/backend/internal/platform/jobs"
	"github.com/frotacerta/frotacerta/backend/internal/testutil"
	"github.com/frotacerta/frotacerta/backend/internal/veiculos"
	"github.com/google/uuid"
	"github.com/riverqueue/river"
)

func TestDocumentsAPI(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Postgres(t)
	const password = "Local-test-password-2026!"
	secret := strings.Repeat("document-test-", 3)
	identities, err := identity.NewService(identity.NewRepository(pool), secret)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := identities.Bootstrap(ctx, "Empresa Frota", "Matriz", "Diretoria Frota", "docs@example.com", password)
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
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router, services, err := app.HTTP(logger, db, secret, "")
	if err != nil {
		t.Fatal(err)
	}

	request := func(method, path, token, media string, body []byte, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if media != "" {
			req.Header.Set("Content-Type", media)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s retornou %d, esperado %d: %s", method, path, response.Code, status, response.Body.String())
		}
		return response
	}
	send := func(method, path, token string, input any, status int) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		return request(method, path, token, "application/json", body, status)
	}
	login := func(email string) string {
		return decode[identity.TokenPair](t, send("POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": password}, 200)).AccessToken
	}
	admin, foreign := login(owner.Email), login(other.Email)
	active := true
	const branches = "/api/v1/branches"
	matriz := decode[struct{ Data []identity.Branch }](t, request("GET", branches, admin, "", nil, 200)).Data[0]
	filial := decode[identity.Branch](t, send("POST", branches, admin, identity.BranchInput{Name: "Filial", Active: &active}, 201))
	userInput := identity.UserInput{Name: "Gestor", Email: "gestor@example.com", Password: new(password), Role: "GESTOR_FROTA", BranchID: &filial.ID, Active: &active}
	send("POST", "/api/v1/users", admin, userInput, 201)
	manager := login(userInput.Email)
	vehicleInput := veiculos.Input{
		Plate: "ABC1D23", Renavam: "01234567890", Chassis: "9BWZZZC1ZYP000001",
		Prefix: "001", Brand: "Marca", Model: "Modelo", Year: 2025, Type: "Caminhão", BranchID: matriz.ID, CostCenter: "Frota",
	}
	vehicle := decode[veiculos.Vehicle](t, send("POST", "/api/v1/vehicles", admin, vehicleInput, 201))
	path := "/api/v1/vehicles/" + vehicle.ID.String()
	docs := path + "/documents"
	alerts := path + "/document-alerts"
	request("GET", docs, "", "", nil, 401)
	request("GET", docs, manager, "", nil, 404)
	request("GET", docs, foreign, "", nil, 404)
	request("GET", alerts, foreign, "", nil, 404)
	request("GET", docs, admin, "", nil, 200)

	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(location)
	expires := now.AddDate(0, 0, 30)
	input := documentos.Input{Kind: "CRLV", ExpiresOn: expires.Format(time.DateOnly)}
	send("POST", docs, admin, documentos.Input{Kind: "CRLV", ExpiresOn: "2026-02-30"}, 422)
	row := decode[documentos.Document](t, send("POST", docs, admin, input, 201))
	send("POST", docs, admin, input, 409)
	attachmentURL := docs + "/" + row.ID.String() + "/attachment"
	request("GET", attachmentURL, admin, "", nil, 404)
	request("PUT", attachmentURL, admin, "application/pdf", []byte("não é PDF"), 415)
	request("PUT", attachmentURL, admin, "application/pdf", make([]byte, documentos.MaxAttachmentSize+1), 413)
	pdf := []byte("%PDF-1.4\nAnexo de teste\n%%EOF")
	withFile := decode[documentos.Document](t, request("PUT", attachmentURL, admin, "application/pdf", pdf, 200))
	if withFile.AttachmentSize != int32(len(pdf)) || withFile.AttachmentType != "application/pdf" {
		t.Fatalf("metadados inesperados: %+v", withFile)
	}
	download := request("GET", attachmentURL, admin, "", nil, 200)
	if !bytes.Equal(download.Body.Bytes(), pdf) || !strings.HasPrefix(download.Header().Get("Content-Disposition"), "attachment") ||
		download.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("download do anexo incorreto")
	}
	request("GET", attachmentURL, manager, "", nil, 404)
	request("GET", attachmentURL, foreign, "", nil, 404)
	request("GET", docs+"/"+uuid.NewString()+"/attachment", admin, "", nil, 404)

	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	worker, err := jobs.NewWorker(pool, logger, nil, services.Documents.RefreshAlerts, nil)
	if err != nil {
		t.Fatal(err)
	}
	events, closeEvents := worker.Subscribe(river.EventKindJobCompleted, river.EventKindJobFailed)
	defer closeEvents()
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
			t.Fatalf("job de vencimento falhou: %+v", event.Job.Errors)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("job não executou")
	}

	readAlerts := func() []documentos.Alert {
		return decode[struct{ Data []documentos.Alert }](t, request("GET", alerts, admin, "", nil, 200)).Data
	}
	first := readAlerts()
	if len(first) != 1 || (first[0].ThresholdDays != 30) {
		t.Fatalf("alerta inicial incorreto: %+v", first)
	}
	for _, remaining := range []int{15, 15, 7, 7, -1} {
		if err := services.Documents.RefreshAlerts(ctx, expires.AddDate(0, 0, -remaining)); err != nil {
			t.Fatal(err)
		}
	}
	got := map[int32]int{}
	for _, alert := range readAlerts() {
		got[alert.ThresholdDays]++
	}
	if len(got) != 3 || got[30] != 1 || got[15] != 1 || got[7] != 1 {
		t.Fatalf("alertas duplicados ou ausentes: %v", got)
	}
	renewed := documentos.Input{Kind: "CRLV", ExpiresOn: expires.AddDate(0, 1, 0).Format(time.DateOnly)}
	send("PUT", docs+"/"+row.ID.String(), admin, renewed, 200)
	if len(readAlerts()) != 0 {
		t.Fatal("alertas do vencimento anterior aparecem após renovação")
	}
	var auditCount int
	err = pool.QueryRow(ctx, "SELECT count(*) FROM frotacerta_v2.vehicle_document_audit WHERE document_id = $1 AND actor_id = $2", row.ID, owner.ID).Scan(&auditCount)
	if err != nil || auditCount != 3 {
		t.Fatalf("auditoria inesperada: %d, erro %v", auditCount, err)
	}
}

func decode[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var data T
	if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	return data
}
