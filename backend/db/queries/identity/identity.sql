-- name: CreateCompany :exec
INSERT INTO frotacerta_v2.companies (id,name) VALUES ($1,$2);
-- name: LockCompany :one
SELECT id FROM frotacerta_v2.companies WHERE id = $1 FOR UPDATE;
-- name: CreateBranch :one
INSERT INTO frotacerta_v2.branches (id,company_id,name,active) VALUES ($1,$2,$3,$4) RETURNING *;
-- name: BranchByID :one
SELECT * FROM frotacerta_v2.branches WHERE id = $1 AND company_id = $2 AND (sqlc.narg(scope_branch)::uuid IS NULL OR id = sqlc.narg(scope_branch));
-- name: ListBranches :many
SELECT * FROM frotacerta_v2.branches WHERE company_id = $1 AND (sqlc.narg(scope_branch)::uuid IS NULL OR id = sqlc.narg(scope_branch)) ORDER BY name,id LIMIT $2 OFFSET $3;
-- name: UpdateBranch :one
UPDATE frotacerta_v2.branches SET name = $3,active = $4 WHERE id = $1 AND company_id = $2 RETURNING *;
-- name: CountBranchUsers :one
SELECT count(*) FROM frotacerta_v2.users WHERE branch_id = $1 AND active = true;
-- name: CreateUser :one
INSERT INTO frotacerta_v2.users (id,company_id,branch_id,name,email,password_hash,role,active) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING *;
-- name: UserByEmail :one
SELECT * FROM frotacerta_v2.users WHERE email = $1;
-- name: UserByID :one
SELECT * FROM frotacerta_v2.users WHERE id = $1 AND company_id = $2 AND (sqlc.narg(scope_branch)::uuid IS NULL OR branch_id = sqlc.narg(scope_branch));
-- name: ListUsers :many
SELECT * FROM frotacerta_v2.users WHERE company_id = $1 AND (sqlc.narg(scope_branch)::uuid IS NULL OR branch_id = sqlc.narg(scope_branch)) ORDER BY name,id LIMIT $2 OFFSET $3;
-- name: UpdateUser :one
UPDATE frotacerta_v2.users SET branch_id = $3,name = $4,email = $5,password_hash = $6,role = $7,active = $8 WHERE id = $1 AND company_id = $2 RETURNING *;
-- name: CountDirectors :one
SELECT count(*) FROM frotacerta_v2.users WHERE company_id = $1 AND role = 'DIRETORIA' AND active = true;
-- name: CreateSession :exec
INSERT INTO frotacerta_v2.sessions (id,user_id,refresh_hash,expires_at) VALUES ($1,$2,$3,$4);
-- name: SessionForRefresh :one
SELECT * FROM frotacerta_v2.sessions WHERE id = $1 FOR UPDATE;
-- name: RotateSession :exec
UPDATE frotacerta_v2.sessions SET refresh_hash = $2 WHERE id = $1;
-- name: SessionUser :one
SELECT u.* FROM frotacerta_v2.sessions s JOIN frotacerta_v2.users u ON u.id = s.user_id
LEFT JOIN frotacerta_v2.branches b ON b.id = u.branch_id AND b.company_id = u.company_id
WHERE s.id = $1 AND s.revoked = false AND s.expires_at > now() AND u.active = true AND (u.branch_id IS NULL OR b.active = true);
-- name: RevokeSession :exec
UPDATE frotacerta_v2.sessions SET revoked = true WHERE id = $1;
-- name: RevokeUserSessions :exec
UPDATE frotacerta_v2.sessions SET revoked = true WHERE user_id = $1;
-- name: InsertAudit :exec
INSERT INTO frotacerta_v2.identity_audit (id,company_id,actor_id,action,entity_id,changes) VALUES ($1,$2,$3,$4,$5,$6);

-- name: LockInstallation :exec
SELECT pg_advisory_xact_lock(128711, 5);
-- name: InstallationClaimed :one
SELECT EXISTS (SELECT 1 FROM frotacerta_v2.installation_owner);
-- name: InstallationEmpty :one
SELECT NOT EXISTS (SELECT 1 FROM frotacerta_v2.users)
   AND NOT EXISTS (SELECT 1 FROM frotacerta_v2.companies);
-- name: ClaimInstallation :exec
INSERT INTO frotacerta_v2.installation_owner (user_id) VALUES ($1);
