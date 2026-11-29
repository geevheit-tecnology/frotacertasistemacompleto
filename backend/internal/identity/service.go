package identity

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type Service struct {
	repo      *Repository
	tokens    *Tokens
	dummyHash []byte
}
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	User         User   `json:"user"`
}

func NewService(repo *Repository, key string) (*Service, error) {
	t, e := NewTokens(key)
	if e != nil {
		return nil, e
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(uuid.NewString()), bcrypt.DefaultCost)
	if e != nil {
		return nil, e
	}
	return &Service{repo: repo, tokens: t, dummyHash: hash}, nil
}
func validName(name string) bool {
	return utf8.RuneCountInString(name) >= 2 && utf8.RuneCountInString(name) <= 120
}
func validPassword(password string) bool { return len(password) >= 12 && len(password) <= 72 }
func emailAddress(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	a, e := mail.ParseAddress(value)
	if e != nil || a.Address != value || len(value) > 254 {
		return "", ErrValidation
	}
	return value, nil
}
func require(u User, p string) error {
	if !u.Active || !allowed(u, p) {
		return ErrForbidden
	}
	return nil
}
func sameBranch(a, b *uuid.UUID) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
func (s *Service) Login(ctx context.Context, email, password string) (TokenPair, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	u, e := s.repo.userByEmail(ctx, email)
	if e != nil && !errors.Is(e, ErrNotFound) {
		return TokenPair{}, e
	}
	hash := s.dummyHash
	if e == nil {
		hash = []byte(u.PasswordHash)
	}
	check := bcrypt.CompareHashAndPassword(hash, []byte(password))
	if e != nil || check != nil || !u.Active {
		return TokenPair{}, ErrCredentials
	}
	sid := uuid.New()
	raw, digest, e := newRefresh(sid)
	if e != nil {
		return TokenPair{}, e
	}
	var pair TokenPair
	e = s.repo.transaction(ctx, func(r *Repository) error {
		// Lock the company before users/sessions, matching administration and refresh lock order.
		if e := r.lockCompany(ctx, u.CompanyID); e != nil {
			return e
		}
		current, e := r.user(ctx, u.ID, User{CompanyID: u.CompanyID})
		if e != nil {
			return e
		}
		if !current.Active || current.PasswordHash != u.PasswordHash {
			return ErrCredentials
		}
		if e := validateBranch(ctx, r, User{CompanyID: current.CompanyID}, current.Role, current.BranchID); e != nil {
			return ErrCredentials
		}
		if e := r.createSession(ctx, session{ID: sid, UserID: u.ID, RefreshHash: digest, ExpiresAt: s.tokens.now().Add(refreshTTL)}); e != nil {
			return e
		}
		if e := r.audit(ctx, current.User, "auth.login", sid, nil, nil); e != nil {
			return e
		}
		pair, e = s.pair(current.User, sid, raw)
		return e
	})
	return pair, e
}
func (s *Service) pair(u User, sid uuid.UUID, refresh string) (TokenPair, error) {
	access, e := s.tokens.access(u.ID, sid)
	return TokenPair{AccessToken: access, RefreshToken: refresh, TokenType: "Bearer", ExpiresIn: int(accessTTL.Seconds()), User: u}, e
}
func (s *Service) Authenticate(ctx context.Context, raw string) (Principal, error) {
	uid, sid, e := s.tokens.parse(raw)
	if e != nil {
		return Principal{}, ErrCredentials
	}
	u, e := s.repo.sessionUser(ctx, sid)
	if errors.Is(e, ErrNotFound) {
		return Principal{}, ErrCredentials
	}
	if e != nil {
		return Principal{}, e
	}
	if u.ID != uid {
		return Principal{}, ErrCredentials
	}
	return Principal{User: u.User, SessionID: sid}, nil
}
func (s *Service) Refresh(ctx context.Context, raw string) (TokenPair, error) {
	sid, e := refreshID(raw)
	if e != nil {
		return TokenPair{}, ErrCredentials
	}
	// Read scope before taking locks; revalidate under the company/session locks.
	current, e := s.repo.sessionUser(ctx, sid)
	if errors.Is(e, ErrNotFound) {
		return TokenPair{}, ErrCredentials
	}
	if e != nil {
		return TokenPair{}, e
	}
	var pair TokenPair
	e = s.repo.transaction(ctx, func(r *Repository) error {
		if e := r.lockCompany(ctx, current.CompanyID); e != nil {
			return e
		}
		sess, e := r.session(ctx, sid)
		if e != nil {
			return e
		}
		if sess.Revoked || !sess.ExpiresAt.After(s.tokens.now()) || subtle.ConstantTimeCompare(sess.RefreshHash, digest(raw)) != 1 {
			return ErrCredentials
		}
		u, e := r.sessionUser(ctx, sid)
		if e != nil {
			return ErrCredentials
		}
		fresh, hash, e := newRefresh(sid)
		if e != nil {
			return e
		}
		if e := r.rotate(ctx, sid, hash); e != nil {
			return e
		}
		pair, e = s.pair(u.User, sid, fresh)
		return e
	})
	return pair, e
}
func (s *Service) Logout(ctx context.Context, p Principal) error {
	return s.repo.transaction(ctx, func(r *Repository) error {
		if err := r.lockCompany(ctx, p.User.CompanyID); err != nil {
			return err
		}
		if e := r.revoke(ctx, p.SessionID); e != nil {
			return e
		}
		return r.audit(ctx, p.User, "auth.logout", p.SessionID, nil, nil)
	})
}
func (s *Service) Profiles() []Profile {
	out := make([]Profile, 0, len(profiles))
	for _, p := range profiles {
		out = append(out, Profile{Code: p.Code, Name: p.Name, Permissions: permissions(p.Code)})
	}
	return out
}
func (s *Service) Users(ctx context.Context, p Principal, l, o int32) ([]User, error) {
	if e := require(p.User, "users.manage"); e != nil {
		return nil, e
	}
	return s.repo.users(ctx, p.User, l, o)
}
func (s *Service) User(ctx context.Context, p Principal, id uuid.UUID) (User, error) {
	if e := require(p.User, "users.manage"); e != nil {
		return User{}, e
	}
	u, e := s.repo.user(ctx, id, p.User)
	return u.User, e
}
func validateBranch(ctx context.Context, r *Repository, actor User, role string, id *uuid.UUID) error {
	if len(permissions(role)) == 0 {
		return ErrValidation
	}
	if actor.BranchID != nil && !sameBranch(actor.BranchID, id) {
		return ErrValidation
	}
	if id == nil {
		if role != "DIRETORIA" {
			return ErrValidation
		}
		return nil
	}
	b, e := r.branch(ctx, *id, User{CompanyID: actor.CompanyID})
	if e != nil {
		if errors.Is(e, ErrNotFound) {
			return ErrValidation
		}
		return e
	}
	if !b.Active {
		return ErrValidation
	}
	return nil
}
func (s *Service) actorForWrite(ctx context.Context, r *Repository, p Principal, permission string) (User, error) {
	if e := r.lockCompany(ctx, p.User.CompanyID); e != nil {
		return User{}, e
	}
	u, e := r.sessionUser(ctx, p.SessionID)
	if e != nil {
		return User{}, ErrCredentials
	}
	if u.ID != p.User.ID || u.CompanyID != p.User.CompanyID {
		return User{}, ErrCredentials
	}
	if e := require(u.User, permission); e != nil {
		return User{}, e
	}
	return u.User, nil
}
func (s *Service) SaveUser(ctx context.Context, p Principal, id uuid.UUID, in UserInput, create bool) (User, error) {
	if e := require(p.User, "users.manage"); e != nil {
		return User{}, e
	}
	in.Name = strings.TrimSpace(in.Name)
	email, e := emailAddress(in.Email)
	if e != nil || !validName(in.Name) || in.Active == nil {
		return User{}, ErrValidation
	}
	if (create && in.Password == nil) || (in.Password != nil && !validPassword(*in.Password)) {
		return User{}, ErrValidation
	}
	var hash []byte
	if in.Password != nil {
		hash, e = bcrypt.GenerateFromPassword([]byte(*in.Password), bcrypt.DefaultCost)
		if e != nil {
			return User{}, e
		}
	}
	var out User
	e = s.repo.transaction(ctx, func(r *Repository) error {
		actor, e := s.actorForWrite(ctx, r, p, "users.manage")
		if e != nil {
			return e
		}
		if e := validateBranch(ctx, r, actor, in.Role, in.BranchID); e != nil {
			return e
		}
		before := storedUser{}
		if !create {
			before, e = r.user(ctx, id, actor)
			if e != nil {
				return e
			}
		} else {
			id = uuid.New()
		}
		if in.Role == "DIRETORIA" && (create || before.Role != "DIRETORIA") {
			claimed, err := r.q.InstallationClaimed(ctx)
			if err != nil {
				return err
			}
			if claimed {
				return ErrAdditionalAdmin
			}
		}
		if !create && before.ID == actor.ID && (!*in.Active || in.Role != before.Role || !sameBranch(in.BranchID, before.BranchID)) {
			return ErrConflict
		}
		passwordHash := before.PasswordHash
		if len(hash) > 0 {
			passwordHash = string(hash)
		}
		saved, e := r.saveUser(ctx, storedUser{User: User{ID: id, CompanyID: actor.CompanyID, BranchID: in.BranchID, Name: in.Name, Email: email, Role: in.Role, Active: *in.Active}, PasswordHash: passwordHash}, create)
		if e != nil {
			return e
		}
		count, e := r.countDirectors(ctx, actor.CompanyID)
		if e != nil {
			return e
		}
		if count == 0 {
			return ErrConflict
		}
		if !create && (len(hash) > 0 || !saved.Active || saved.Role != before.Role || !sameBranch(saved.BranchID, before.BranchID)) {
			if e := r.revokeUser(ctx, id); e != nil {
				return e
			}
		}
		action := "user.updated"
		var old any = before.User
		if create {
			action = "user.created"
			old = nil
		}
		if e := r.audit(ctx, actor, action, id, old, saved.User); e != nil {
			return e
		}
		out = saved.User
		return nil
	})
	return out, e
}
func (s *Service) Branches(ctx context.Context, p Principal, l, o int32) ([]Branch, error) {
	return s.repo.branches(ctx, p.User, l, o)
}
func (s *Service) Branch(ctx context.Context, p Principal, id uuid.UUID) (Branch, error) {
	return s.repo.branch(ctx, id, p.User)
}
func (s *Service) SaveBranch(ctx context.Context, p Principal, id uuid.UUID, in BranchInput, create bool) (Branch, error) {
	if e := require(p.User, "branches.manage"); e != nil {
		return Branch{}, e
	}
	in.Name = strings.TrimSpace(in.Name)
	if !validName(in.Name) || in.Active == nil {
		return Branch{}, ErrValidation
	}
	var out Branch
	e := s.repo.transaction(ctx, func(r *Repository) error {
		actor, e := s.actorForWrite(ctx, r, p, "branches.manage")
		if e != nil {
			return e
		}
		before := Branch{}
		if create {
			if actor.BranchID != nil {
				return ErrForbidden
			}
			id = uuid.New()
		} else {
			before, e = r.branch(ctx, id, actor)
			if e != nil {
				return e
			}
		}
		if !*in.Active {
			count, e := r.branchUsers(ctx, id)
			if e != nil {
				return e
			}
			if count > 0 {
				return ErrConflict
			}
		}
		out, e = r.saveBranch(ctx, Branch{ID: id, CompanyID: actor.CompanyID, Name: in.Name, Active: *in.Active}, create)
		if e != nil {
			return e
		}
		action := "branch.updated"
		var old any = before
		if create {
			action = "branch.created"
			old = nil
		}
		return r.audit(ctx, actor, action, id, old, out)
	})
	return out, e
}
func (s *Service) Bootstrap(ctx context.Context, company, branch, name, email, password string) (User, error) {
	return s.bootstrap(ctx, company, branch, name, email, password, false)
}

func (s *Service) ClaimInstallation(ctx context.Context, in SetupInput) (User, error) {
	return s.bootstrap(ctx, in.Company, in.Branch, in.Name, in.Email, in.Password, true)
}

func (s *Service) InstallationAvailable(ctx context.Context) (bool, error) {
	return s.repo.installationEmpty(ctx)
}

func (s *Service) bootstrap(ctx context.Context, company, branch, name, email, password string, claim bool) (User, error) {
	company = strings.TrimSpace(company)
	branch = strings.TrimSpace(branch)
	name = strings.TrimSpace(name)
	email, e := emailAddress(email)
	if e != nil || !validName(company) || !validName(branch) || !validName(name) || !validPassword(password) {
		return User{}, ErrValidation
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if e != nil {
		return User{}, e
	}
	var out User
	e = s.repo.transaction(ctx, func(r *Repository) error {
		if err := r.q.LockInstallation(ctx); err != nil {
			return err
		}
		claimed, err := r.q.InstallationClaimed(ctx)
		if err != nil {
			return err
		}
		if claimed {
			return ErrSetupClosed
		}
		if claim {
			empty, err := r.installationEmpty(ctx)
			if err != nil {
				return err
			}
			if !empty {
				return ErrSetupClosed
			}
		}
		cid := uuid.New()
		if e := r.createCompany(ctx, cid, company); e != nil {
			return e
		}
		b, e := r.saveBranch(ctx, Branch{ID: uuid.New(), CompanyID: cid, Name: branch, Active: true}, true)
		if e != nil {
			return e
		}
		u, e := r.saveUser(ctx, storedUser{User: User{ID: uuid.New(), CompanyID: cid, Name: name, Email: email, Role: "DIRETORIA", Active: true}, PasswordHash: string(hash)}, true)
		if e != nil {
			return e
		}
		if e := r.audit(ctx, u.User, "company.bootstrap", cid, nil, map[string]any{"company": company, "branch": b, "user": u.User}); e != nil {
			return e
		}
		if claim {
			if err := r.q.ClaimInstallation(ctx, u.ID); err != nil {
				return err
			}
		}
		out = u.User
		return nil
	})
	return out, e
}
