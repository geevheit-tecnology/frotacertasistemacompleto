package identity

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/frotacerta/frotacerta/backend/internal/platform/httpapi"
	"github.com/go-chi/chi/v5"
)

func TestInstallationClaim(t *testing.T) {
	service, pool := integrationService(t)
	const code = "local-installation-secret-at-least-32"
	h := NewHandler(service)
	router := httpapi.New(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, h.Register,
		func(r chi.Router) { h.RegisterSetup(r, code) })
	client := &apiClient{t: t, handler: router}
	const path = "/api/v1/setup"
	get := func() bool {
		response := client.request("GET", path, "", nil)
		expectStatus(t, response, 200)
		return decodeResponse[struct {
			Available bool `json:"available"`
		}](t, response).Available
	}
	if !get() {
		t.Fatal("instalação vazia indisponível")
	}
	in := SetupInput{SetupCode: "different", Company: "Frota", Branch: "Matriz",
		Name: "Primeira Conta", Email: "owner@example.com", Password: testPassword}
	expectStatus(t, client.request("POST", path, "", in), 403)
	in.SetupCode = code
	results := make(chan int, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() { results <- client.request("POST", path, "", in).Code })
	}
	group.Wait()
	close(results)
	counts := map[int]int{}
	for status := range results {
		counts[status]++
	}
	if counts[201] != 1 || counts[409] != 1 {
		t.Fatalf("resultado concorrente inesperado: %v", counts)
	}
	if get() {
		t.Fatal("instalação não foi fechada")
	}
	token := loginAPI(t, client, in.Email).AccessToken
	branches := decodeResponse[struct{ Data []Branch }](t, client.request("GET", "/api/v1/branches", token, nil))
	if len(branches.Data) != 1 {
		t.Fatal("filial inicial ausente")
	}
	input := UserInput{Name: "Conta Operacional", Email: "user@example.com", Role: "GESTOR_FROTA",
		Active: new(true), BranchID: &branches.Data[0].ID, Password: new(testPassword)}
	userPath := "/api/v1/users"
	adminInput := input
	adminInput.Role = "DIRETORIA"
	expectStatus(t, client.request("POST", userPath, token, adminInput), 403)
	response := client.request("POST", userPath, token, input)
	expectStatus(t, response, 201)
	user := decodeResponse[User](t, response)
	expectStatus(t, client.request("PUT", userPath+"/"+user.ID.String(), token, adminInput), 403)
	if _, err := service.Bootstrap(context.Background(), "Outra Empresa", "Matriz", "Outra Conta", "other@example.com", testPassword); err != ErrSetupClosed {
		t.Fatalf("bootstrap após configuração: %v", err)
	}
	if _, err := pool.Exec(context.Background(), "UPDATE frotacerta_v2.users SET role='DIRETORIA' WHERE id=$1", user.ID); err == nil {
		t.Fatal("o PostgreSQL permitiu promover uma segunda conta")
	}
	var admins int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM frotacerta_v2.users WHERE role='DIRETORIA'").Scan(&admins); err != nil || admins != 1 {
		t.Fatalf("esperado um administrador: %d, erro %v", admins, err)
	}
}
