package identity

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	db "github.com/frotacerta/frotacerta/backend/internal/identity/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool, q: db.New(pool)} }
func (r *Repository) transaction(ctx context.Context, fn func(*Repository) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fn(&Repository{pool: r.pool, q: r.q.WithTx(tx)}); err != nil {
		return dbError(err)
	}
	return dbError(tx.Commit(ctx))
}
func dbError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var p *pgconn.PgError
	if errors.As(err, &p) {
		switch p.Code {
		case "23505":
			return ErrConflict
		case "23503", "23514":
			return ErrValidation
		}
	}
	return err
}
func userModel(u db.FrotacertaV2User) storedUser {
	return storedUser{User: User{ID: u.ID, CompanyID: u.CompanyID, BranchID: u.BranchID, Name: u.Name, Email: u.Email, Role: u.Role, Active: u.Active, Permissions: permissions(u.Role)}, PasswordHash: u.PasswordHash}
}
func branchModel(b db.FrotacertaV2Branch) Branch {
	return Branch{ID: b.ID, CompanyID: b.CompanyID, Name: b.Name, Active: b.Active}
}
func (r *Repository) userByEmail(ctx context.Context, email string) (storedUser, error) {
	u, e := r.q.UserByEmail(ctx, email)
	return userModel(u), dbError(e)
}
func (r *Repository) user(ctx context.Context, id uuid.UUID, scope User) (storedUser, error) {
	u, e := r.q.UserByID(ctx, db.UserByIDParams{ID: id, CompanyID: scope.CompanyID, ScopeBranch: scope.BranchID})
	return userModel(u), dbError(e)
}
func (r *Repository) users(ctx context.Context, scope User, limit, offset int32) ([]User, error) {
	rows, e := r.q.ListUsers(ctx, db.ListUsersParams{CompanyID: scope.CompanyID, ScopeBranch: scope.BranchID, Limit: limit, Offset: offset})
	out := make([]User, 0, len(rows))
	for _, u := range rows {
		out = append(out, userModel(u).User)
	}
	return out, dbError(e)
}
func (r *Repository) saveUser(ctx context.Context, u storedUser, create bool) (storedUser, error) {
	var row db.FrotacertaV2User
	var err error
	if create {
		row, err = r.q.CreateUser(ctx, db.CreateUserParams{ID: u.ID, CompanyID: u.CompanyID, BranchID: u.BranchID, Name: u.Name, Email: u.Email, PasswordHash: u.PasswordHash, Role: u.Role, Active: u.Active})
	} else {
		row, err = r.q.UpdateUser(ctx, db.UpdateUserParams{ID: u.ID, CompanyID: u.CompanyID, BranchID: u.BranchID, Name: u.Name, Email: u.Email, PasswordHash: u.PasswordHash, Role: u.Role, Active: u.Active})
	}
	return userModel(row), dbError(err)
}
func (r *Repository) branch(ctx context.Context, id uuid.UUID, scope User) (Branch, error) {
	b, e := r.q.BranchByID(ctx, db.BranchByIDParams{ID: id, CompanyID: scope.CompanyID, ScopeBranch: scope.BranchID})
	return branchModel(b), dbError(e)
}
func (r *Repository) branches(ctx context.Context, scope User, limit, offset int32) ([]Branch, error) {
	rows, e := r.q.ListBranches(ctx, db.ListBranchesParams{CompanyID: scope.CompanyID, ScopeBranch: scope.BranchID, Limit: limit, Offset: offset})
	out := make([]Branch, 0, len(rows))
	for _, b := range rows {
		out = append(out, branchModel(b))
	}
	return out, dbError(e)
}
func (r *Repository) saveBranch(ctx context.Context, b Branch, create bool) (Branch, error) {
	var row db.FrotacertaV2Branch
	var err error
	if create {
		row, err = r.q.CreateBranch(ctx, db.CreateBranchParams{ID: b.ID, CompanyID: b.CompanyID, Name: b.Name, Active: b.Active})
	} else {
		row, err = r.q.UpdateBranch(ctx, db.UpdateBranchParams{ID: b.ID, CompanyID: b.CompanyID, Name: b.Name, Active: b.Active})
	}
	return branchModel(row), dbError(err)
}
func (r *Repository) lockCompany(ctx context.Context, id uuid.UUID) error {
	_, err := r.q.LockCompany(ctx, id)
	return dbError(err)
}
func (r *Repository) createCompany(ctx context.Context, id uuid.UUID, name string) error {
	return dbError(r.q.CreateCompany(ctx, db.CreateCompanyParams{ID: id, Name: name}))
}
func (r *Repository) countDirectors(ctx context.Context, id uuid.UUID) (int64, error) {
	return r.q.CountDirectors(ctx, id)
}
func (r *Repository) branchUsers(ctx context.Context, id uuid.UUID) (int64, error) {
	return r.q.CountBranchUsers(ctx, &id)
}
func (r *Repository) audit(ctx context.Context, actor User, action string, id uuid.UUID, before, after any) error {
	data, err := json.Marshal(map[string]any{"before": before, "after": after})
	if err != nil {
		return err
	}
	return r.q.InsertAudit(ctx, db.InsertAuditParams{ID: uuid.New(), CompanyID: actor.CompanyID, ActorID: actor.ID, Action: action, EntityID: id, Changes: data})
}

type session struct {
	ID, UserID  uuid.UUID
	RefreshHash []byte
	ExpiresAt   time.Time
	Revoked     bool
}

func (r *Repository) createSession(ctx context.Context, s session) error {
	return r.q.CreateSession(ctx, db.CreateSessionParams{ID: s.ID, UserID: s.UserID, RefreshHash: s.RefreshHash, ExpiresAt: s.ExpiresAt})
}
func (r *Repository) session(ctx context.Context, id uuid.UUID) (session, error) {
	s, e := r.q.SessionForRefresh(ctx, id)
	return session{ID: s.ID, UserID: s.UserID, RefreshHash: s.RefreshHash, ExpiresAt: s.ExpiresAt, Revoked: s.Revoked}, dbError(e)
}
func (r *Repository) sessionUser(ctx context.Context, id uuid.UUID) (storedUser, error) {
	u, e := r.q.SessionUser(ctx, id)
	return userModel(u), dbError(e)
}
func (r *Repository) rotate(ctx context.Context, id uuid.UUID, hash []byte) error {
	return r.q.RotateSession(ctx, db.RotateSessionParams{ID: id, RefreshHash: hash})
}
func (r *Repository) revoke(ctx context.Context, id uuid.UUID) error {
	return r.q.RevokeSession(ctx, id)
}
func (r *Repository) revokeUser(ctx context.Context, id uuid.UUID) error {
	return r.q.RevokeUserSessions(ctx, id)
}

func (r *Repository) installationEmpty(ctx context.Context) (bool, error) {
	empty, err := r.q.InstallationEmpty(ctx)
	return empty.Valid && empty.Bool, err
}
