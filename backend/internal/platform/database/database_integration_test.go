package database

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/frotacerta/frotacerta/backend/db/migrations"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Requires an empty, disposable PostgreSQL database.
func TestFoundationMigration(t *testing.T) {
	connection := os.Getenv("TEST_DATABASE_URL")
	if connection == "" {
		t.Skip("TEST_DATABASE_URL ausente; use somente banco descartável")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", connection)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM information_schema.schemata WHERE schema_name = 'frotacerta_v2')").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("teste requer banco descartável sem schema frotacerta_v2")
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("goose_frotacerta_v2_version")
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	repo, err := Open(ctx, connection)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	if err := repo.Ready(ctx); err == nil {
		t.Fatal("ready deve falhar antes da migration")
	}
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatal(err)
	}
	if err := repo.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatal("migration deve ser idempotente", err)
	}
	if err := goose.DownToContext(ctx, db, ".", 0); err != nil {
		t.Fatal(err)
	}
	if err := repo.Ready(ctx); err == nil {
		t.Fatal("ready deve falhar após rollback")
	}
}
