-- name: ListVehicles :many
SELECT * FROM frotacerta_v2.vehicles
WHERE company_id = $1 AND (sqlc.narg(scope_branch)::uuid IS NULL OR branch_id = sqlc.narg(scope_branch))
ORDER BY id
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: GetVehicle :one
SELECT * FROM frotacerta_v2.vehicles
WHERE id = $1 AND company_id = $2 AND (sqlc.narg(scope_branch)::uuid IS NULL OR branch_id = sqlc.narg(scope_branch));

-- name: LockVehicle :one
SELECT * FROM frotacerta_v2.vehicles
WHERE id = $1 AND company_id = $2 AND (sqlc.narg(scope_branch)::uuid IS NULL OR branch_id = sqlc.narg(scope_branch))
FOR UPDATE;

-- name: CreateVehicle :one
INSERT INTO frotacerta_v2.vehicles (id, company_id, branch_id, plate, renavam, chassis, prefix, brand, model, year, type, cost_center, status, fipe_category, fipe_code, fipe_year_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
RETURNING *;

-- name: UpdateVehicle :one
UPDATE frotacerta_v2.vehicles
SET branch_id = $3, plate = $4, renavam = $5, chassis = $6, prefix = $7, brand = $8,
    model = $9, year = $10, type = $11, cost_center = $12, status = $13, fipe_category = $14, fipe_code = $15, fipe_year_id = $16, updated_at = clock_timestamp()
WHERE id = $1 AND company_id = $2
RETURNING *;

-- name: AddTimelineEvent :exec
INSERT INTO frotacerta_v2.vehicle_timeline (id, vehicle_id, actor_id, branch_id, action, before_data, after_data, reason)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8);

-- name: ListTimeline :many
SELECT e.* FROM frotacerta_v2.vehicle_timeline e
JOIN frotacerta_v2.vehicles v ON v.id = e.vehicle_id
WHERE v.id = $1 AND v.company_id = $2
  AND (sqlc.narg(scope_branch)::uuid IS NULL OR (v.branch_id = sqlc.narg(scope_branch) AND e.branch_id = sqlc.narg(scope_branch)))
ORDER BY e.created_at DESC, e.id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: VehicleLifecycleStatus :one
SELECT status FROM frotacerta_v2.vehicles WHERE id = $1;
