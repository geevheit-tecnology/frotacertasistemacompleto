package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/frotacerta/frotacerta/backend/internal/platform/config"
	"github.com/frotacerta/frotacerta/backend/internal/platform/database"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "Bootstrap não concluído:", e)
		os.Exit(1)
	}
}
func run() error {
	email := flag.String("email", "", "Email do administrador (obrigatório)")
	company := flag.String("company", "Empresa Principal", "Nome da empresa")
	branch := flag.String("branch", "Matriz", "Nome da filial inicial")
	name := flag.String("name", "Administrador", "Nome do administrador")
	flag.Parse()
	c, e := config.Load()
	if e != nil {
		return e
	}
	password := os.Getenv("BOOTSTRAP_PASSWORD")
	if password == "" || *email == "" {
		return fmt.Errorf("informe -email e BOOTSTRAP_PASSWORD (12 a 72 bytes)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, e := database.Open(ctx, c.DatabaseURL)
	if e != nil {
		return fmt.Errorf("configuração de banco inválida")
	}
	defer db.Close()
	s, e := identity.NewService(identity.NewRepository(db.Pool()), c.JWTSecret)
	if e != nil {
		return e
	}
	u, e := s.Bootstrap(ctx, *company, *branch, *name, *email, password)
	if e != nil {
		return e
	}
	fmt.Printf("Administrador criado: %s\nEmpresa: %s\n", u.Email, u.CompanyID)
	return nil
}
