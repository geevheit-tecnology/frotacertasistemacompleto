package identity

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/frotacerta/frotacerta/backend/db/migrations"
	"github.com/frotacerta/frotacerta/backend/internal/platform/httpapi"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

const testPassword = "Local-test-password-2026!"

func integrationService(t *testing.T) (*Service, *pgxpool.Pool) {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL ausente; use PostgreSQL local descartável")
	}
	u, e := url.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	if (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("teste exige PostgreSQL local e banco de origem com sufixo _test")
	}
	ctx := context.Background()
	admin, e := pgx.Connect(ctx, raw)
	if e != nil {
		t.Fatal(e)
	}
	name := "frotacerta_auth_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, e = admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); e != nil {
		admin.Close(ctx)
		t.Fatal(e)
	}
	t.Cleanup(func() {
		_, e := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
		admin.Close(ctx)
		if e != nil {
			t.Error(e)
		}
	})
	u.Path = "/" + name
	db, e := sql.Open("pgx", u.String())
	if e != nil {
		t.Fatal(e)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("goose_frotacerta_v2_version")
	if e := goose.SetDialect("postgres"); e != nil {
		t.Fatal(e)
	}
	e = goose.UpContext(ctx, db, ".")
	db.Close()
	if e != nil {
		t.Fatal(e)
	}
	pool, e := pgxpool.New(ctx, u.String())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	s, e := NewService(NewRepository(pool), strings.Repeat("integration-key-", 3))
	if e != nil {
		t.Fatal(e)
	}
	return s, pool
}

type apiClient struct {
	t        *testing.T
	handler  http.Handler
	sequence atomic.Int32
}

func (a *apiClient) request(method, path, token string, body any) *httptest.ResponseRecorder {
	a.t.Helper()
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(data))
	r.RemoteAddr = fmt.Sprintf("192.0.2.%d:1234", a.sequence.Add(1))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	return w
}
func expectStatus(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("got %d want %d: %s", w.Code, status, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "password_hash") || strings.Contains(w.Body.String(), testPassword) {
		t.Fatal("password leaked")
	}
}
func decodeResponse[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
		t.Fatal(e)
	}
	return out
}
func loginAPI(t *testing.T, a *apiClient, email string) TokenPair {
	t.Helper()
	w := a.request("POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": testPassword})
	expectStatus(t, w, 200)
	return decodeResponse[TokenPair](t, w)
}
func TestIdentityAPI(t *testing.T) {
	s, pool := integrationService(t)
	ctx := context.Background()
	owner, e := s.Bootstrap(ctx, "Empresa Alpha", "Matriz", "Diretor Alpha", "alpha@example.com", testPassword)
	if e != nil {
		t.Fatal(e)
	}
	other, e := s.Bootstrap(ctx, "Empresa Beta", "Matriz", "Diretor Beta", "beta@example.com", testPassword)
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.Bootstrap(ctx, "Duplicada", "Matriz", "Diretor Duplicado", "ALPHA@example.com", testPassword)
	if e != ErrConflict {
		t.Fatal("duplicate bootstrap should rollback", e)
	}
	a := &apiClient{t: t, handler: httpapi.New(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, NewHandler(s).Register)}
	ownerPair := loginAPI(t, a, " ALPHA@example.com ")
	otherPair := loginAPI(t, a, other.Email)
	t.Run("invalid_login_and_auth", func(t *testing.T) {
		for _, email := range []string{owner.Email, "unknown@example.com"} {
			w := a.request("POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": "incorrect"})
			expectStatus(t, w, 401)
		}
		expectStatus(t, a.request("GET", "/api/v1/auth/me", "", nil), 401)
		expectStatus(t, a.request("GET", "/api/v1/auth/me", ownerPair.AccessToken+"tampered", nil), 401)
		expectStatus(t, a.request("POST", "/api/v1/auth/login", "", map[string]any{"email": owner.Email, "password": testPassword, "role": "DIRETORIA"}), 400)
		expectStatus(t, a.request("GET", "/api/v1/users?limit=10000", ownerPair.AccessToken, nil), 422)
		w := a.request("GET", "/api/v1/profiles", ownerPair.AccessToken, nil)
		expectStatus(t, w, 200)
		var data struct{ Data []Profile }
		_ = json.Unmarshal(w.Body.Bytes(), &data)
		if len(data.Data) != 6 {
			t.Fatal("missing profiles")
		}
	})
	getBranches := func(token string) []Branch {
		w := a.request("GET", "/api/v1/branches", token, nil)
		expectStatus(t, w, 200)
		var body struct{ Data []Branch }
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		return body.Data
	}
	branchA := getBranches(ownerPair.AccessToken)[0]
	foreignBranch := getBranches(otherPair.AccessToken)[0]
	w := a.request("POST", "/api/v1/branches", ownerPair.AccessToken, map[string]any{"name": "Filial Sul", "active": true})
	expectStatus(t, w, 201)
	branchB := decodeResponse[Branch](t, w)
	createUser := func(email, role string, branch *uuid.UUID) User {
		t.Helper()
		w := a.request("POST", "/api/v1/users", ownerPair.AccessToken, map[string]any{"name": "Pessoa Teste", "email": email, "password": testPassword, "role": role, "branch_id": branch, "active": true})
		expectStatus(t, w, 201)
		return decodeResponse[User](t, w)
	}
	users := map[string]User{}
	t.Run("all_profiles_enforced", func(t *testing.T) {
		for _, role := range []string{"FINANCEIRO", "GESTOR_FROTA", "MANUTENCAO", "OFICINA", "MOTORISTA"} {
			u := createUser(strings.ToLower(role)+"@example.com", role, &branchA.ID)
			users[role] = u
			pair := loginAPI(t, a, u.Email)
			expectStatus(t, a.request("GET", "/api/v1/users", pair.AccessToken, nil), 403)
			expectStatus(t, a.request("POST", "/api/v1/branches", pair.AccessToken, map[string]any{"name": "Forbidden", "active": true}), 403)
			if got := getBranches(pair.AccessToken); len(got) != 1 || got[0].ID != branchA.ID {
				t.Fatal("branch leak")
			}
			expectStatus(t, a.request("GET", "/api/v1/branches/"+branchB.ID.String(), pair.AccessToken, nil), 404)
		}
	})
	scoped := createUser("scoped@example.com", "DIRETORIA", &branchA.ID)
	scopedPair := loginAPI(t, a, scoped.Email)
	t.Run("company_and_branch_isolation", func(t *testing.T) {
		expectStatus(t, a.request("GET", "/api/v1/users/"+other.ID.String(), ownerPair.AccessToken, nil), 404)
		expectStatus(t, a.request("PUT", "/api/v1/users/"+other.ID.String(), ownerPair.AccessToken, map[string]any{"name": "Invalid Change", "email": other.Email, "role": "DIRETORIA", "branch_id": nil, "active": true}), 404)
		expectStatus(t, a.request("PUT", "/api/v1/branches/"+foreignBranch.ID.String(), ownerPair.AccessToken, map[string]any{"name": "Invalid Change", "active": true}), 404)
		for _, branch := range []*uuid.UUID{&foreignBranch.ID, nil, &branchB.ID} {
			token := ownerPair.AccessToken
			if branch == nil || *branch == branchB.ID {
				token = scopedPair.AccessToken
			}
			expectStatus(t, a.request("POST", "/api/v1/users", token, map[string]any{"name": "Outside Scope", "email": "outside@example.com", "password": testPassword, "role": "DIRETORIA", "branch_id": branch, "active": true}), 422)
		}
		expectStatus(t, a.request("POST", "/api/v1/branches", scopedPair.AccessToken, map[string]any{"name": "Outside Branch", "active": true}), 403)
		listed := a.request("GET", "/api/v1/users", scopedPair.AccessToken, nil)
		expectStatus(t, listed, 200)
		var list struct{ Data []User }
		_ = json.Unmarshal(listed.Body.Bytes(), &list)
		for _, u := range list.Data {
			if u.BranchID == nil || *u.BranchID != branchA.ID {
				t.Fatal("user list leaked branch")
			}
		}
		expectStatus(t, a.request("GET", "/api/v1/users/"+owner.ID.String(), scopedPair.AccessToken, nil), 404)
		expectStatus(t, a.request("POST", "/api/v1/users", ownerPair.AccessToken, map[string]any{"name": "Injected Company", "email": "inject@example.com", "password": testPassword, "role": "DIRETORIA", "branch_id": nil, "active": true, "company_id": other.CompanyID}), 400)
	})
	t.Run("validation_and_admin_safety", func(t *testing.T) {
		for _, body := range []map[string]any{
			{"name": "No Branch", "email": "no-branch@example.com", "password": testPassword, "role": "MOTORISTA", "active": true},
			{"name": "Invalid Role", "email": "bad-role@example.com", "password": testPassword, "role": "ADMIN", "active": true},
			{"name": "Short Password", "email": "short@example.com", "password": "short", "role": "DIRETORIA", "active": true},
		} {
			expectStatus(t, a.request("POST", "/api/v1/users", ownerPair.AccessToken, body), 422)
		}
		expectStatus(t, a.request("PUT", "/api/v1/users/"+owner.ID.String(), ownerPair.AccessToken, map[string]any{"name": owner.Name, "email": owner.Email, "role": "DIRETORIA", "branch_id": nil, "active": false}), 409)
		expectStatus(t, a.request("PUT", "/api/v1/branches/"+branchA.ID.String(), ownerPair.AccessToken, map[string]any{"name": branchA.Name, "active": false}), 409)
		expectStatus(t, a.request("PUT", "/api/v1/branches/"+branchB.ID.String(), ownerPair.AccessToken, map[string]any{"name": branchB.Name, "active": false}), 200)
		expectStatus(t, a.request("POST", "/api/v1/users", ownerPair.AccessToken, map[string]any{"name": "Inactive Branch", "email": "inactive-branch@example.com", "password": testPassword, "role": "MOTORISTA", "branch_id": branchB.ID, "active": true}), 422)
	})
	t.Run("refresh_rotation_concurrency_and_logout", func(t *testing.T) {
		pair := loginAPI(t, a, owner.Email)
		w := a.request("POST", "/api/v1/auth/refresh", "", map[string]string{"refresh_token": pair.RefreshToken})
		expectStatus(t, w, 200)
		fresh := decodeResponse[TokenPair](t, w)
		if fresh.RefreshToken == pair.RefreshToken {
			t.Fatal("refresh was not rotated")
		}
		expectStatus(t, a.request("POST", "/api/v1/auth/refresh", "", map[string]string{"refresh_token": pair.RefreshToken}), 401)
		var wg sync.WaitGroup
		codes := make(chan int, 2)
		pairs := make(chan TokenPair, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				w := a.request("POST", "/api/v1/auth/refresh", "", map[string]string{"refresh_token": fresh.RefreshToken})
				codes <- w.Code
				if w.Code == 200 {
					var p TokenPair
					_ = json.Unmarshal(w.Body.Bytes(), &p)
					pairs <- p
				}
			}()
		}
		wg.Wait()
		close(codes)
		success, denied := 0, 0
		for code := range codes {
			switch code {
			case 200:
				success++
			case 401:
				denied++
			}
		}
		if success != 1 || denied != 1 {
			t.Fatal("refresh reused concurrently", success, denied)
		}
		latest := <-pairs
		expectStatus(t, a.request("POST", "/api/v1/auth/logout", latest.AccessToken, nil), 204)
		expectStatus(t, a.request("GET", "/api/v1/auth/me", latest.AccessToken, nil), 401)
		expectStatus(t, a.request("GET", "/api/v1/auth/me", pair.AccessToken, nil), 401)
		expectStatus(t, a.request("POST", "/api/v1/auth/refresh", "", map[string]string{"refresh_token": latest.RefreshToken}), 401)
	})
	t.Run("deactivation_revokes_sessions", func(t *testing.T) {
		u := users["MOTORISTA"]
		pair := loginAPI(t, a, u.Email)
		body := map[string]any{"name": u.Name, "email": u.Email, "role": u.Role, "branch_id": u.BranchID, "active": false}
		expectStatus(t, a.request("PUT", "/api/v1/users/"+u.ID.String(), ownerPair.AccessToken, body), 200)
		expectStatus(t, a.request("GET", "/api/v1/auth/me", pair.AccessToken, nil), 401)
		expectStatus(t, a.request("POST", "/api/v1/auth/refresh", "", map[string]string{"refresh_token": pair.RefreshToken}), 401)
		expectStatus(t, a.request("POST", "/api/v1/auth/login", "", map[string]string{"email": u.Email, "password": testPassword}), 401)
		body["active"] = true
		expectStatus(t, a.request("PUT", "/api/v1/users/"+u.ID.String(), ownerPair.AccessToken, body), 200)
		expectStatus(t, a.request("GET", "/api/v1/auth/me", pair.AccessToken, nil), 401)
	})

	t.Run("role_password_and_expiration_revoke_access", func(t *testing.T) {
		u := users["OFICINA"]
		pair := loginAPI(t, a, u.Email)
		body := map[string]any{"name": u.Name, "email": u.Email, "role": "MANUTENCAO", "branch_id": u.BranchID, "active": true}
		expectStatus(t, a.request("PUT", "/api/v1/users/"+u.ID.String(), ownerPair.AccessToken, body), 200)
		expectStatus(t, a.request("GET", "/api/v1/auth/me", pair.AccessToken, nil), 401)
		expectStatus(t, a.request("POST", "/api/v1/auth/refresh", "", map[string]string{"refresh_token": pair.RefreshToken}), 401)
		fresh := loginAPI(t, a, u.Email)
		body["password"] = ""
		expectStatus(t, a.request("PUT", "/api/v1/users/"+u.ID.String(), ownerPair.AccessToken, body), 422)
		body["password"] = "New-local-password-2026!"
		expectStatus(t, a.request("PUT", "/api/v1/users/"+u.ID.String(), ownerPair.AccessToken, body), 200)
		expectStatus(t, a.request("GET", "/api/v1/auth/me", fresh.AccessToken, nil), 401)
		expectStatus(t, a.request("POST", "/api/v1/auth/login", "", map[string]string{"email": u.Email, "password": testPassword}), 401)
		w := a.request("POST", "/api/v1/auth/login", "", map[string]string{"email": u.Email, "password": "New-local-password-2026!"})
		expectStatus(t, w, 200)
		changed := decodeResponse[TokenPair](t, w)
		_, sid, e := s.tokens.parse(changed.AccessToken)
		if e != nil {
			t.Fatal(e)
		}
		if _, e := pool.Exec(ctx, "UPDATE frotacerta_v2.sessions SET expires_at=now()-interval '1 second' WHERE id=$1", sid); e != nil {
			t.Fatal(e)
		}
		expectStatus(t, a.request("GET", "/api/v1/auth/me", changed.AccessToken, nil), 401)
		expectStatus(t, a.request("POST", "/api/v1/auth/refresh", "", map[string]string{"refresh_token": changed.RefreshToken}), 401)
	})
	t.Run("foreign_branch_foreign_key", func(t *testing.T) {
		if _, e := pool.Exec(ctx, "UPDATE frotacerta_v2.users SET branch_id=$1 WHERE id=$2", foreignBranch.ID, users["FINANCEIRO"].ID); e == nil {
			t.Fatal("foreign company branch accepted by database")
		}
	})
	t.Run("audit_and_stored_secrets", func(t *testing.T) {
		var count int
		var leaked bool
		if e := pool.QueryRow(ctx, "SELECT count(*),coalesce(bool_or(changes::text LIKE '%password%' OR changes::text LIKE '%refresh_token%'),false) FROM frotacerta_v2.identity_audit").Scan(&count, &leaked); e != nil {
			t.Fatal(e)
		}
		if count < 10 || leaked {
			t.Fatal("audit missing or leaking", count, leaked)
		}
		var hash string
		if e := pool.QueryRow(ctx, "SELECT password_hash FROM frotacerta_v2.users WHERE id=$1", owner.ID).Scan(&hash); e != nil {
			t.Fatal(e)
		}
		if hash == testPassword || !strings.HasPrefix(hash, "$2") {
			t.Fatal("password not hashed")
		}
		var size int
		if e := pool.QueryRow(ctx, "SELECT octet_length(refresh_hash) FROM frotacerta_v2.sessions LIMIT 1").Scan(&size); e != nil || size != 32 {
			t.Fatal("refresh not hashed", e)
		}
	})
}
