package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	"github.com/frotacerta/frotacerta/backend/db/migrations"
	"github.com/frotacerta/frotacerta/backend/internal/platform/jobs"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) != 2 || (os.Args[1] != "up" && os.Args[1] != "status") {
		return fmt.Errorf("uso: migrate up|status")
	}
	connection := os.Getenv("DATABASE_URL")
	if connection == "" {
		return fmt.Errorf("DATABASE_URL é obrigatória; use o banco isolado da nova aplicação")
	}
	db, err := sql.Open("pgx", connection)
	if err != nil {
		return fmt.Errorf("configuração PostgreSQL inválida")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("banco indisponível; confira DATABASE_URL e conexão")
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("goose_frotacerta_v2_version")
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	if err := goose.RunContext(ctx, os.Args[1], db, "."); err != nil || os.Args[1] != "up" {
		return err
	}
	pool, err := pgxpool.New(ctx, connection)
	if err != nil {
		return fmt.Errorf("configuração da fila PostgreSQL inválida")
	}
	defer pool.Close()
	return jobs.Migrate(ctx, pool)
}
