-- name: CreateWarranty :one
INSERT INTO frotacerta_v2.warranties (id,vehicle_id,order_id,item_id,item_kind,item_description,supplier,invoice,starts_on,starts_km,expires_on,expires_km)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING *;

-- name: ListWarranties :many
SELECT * FROM frotacerta_v2.warranties WHERE vehicle_id=$1 ORDER BY id
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: LockWarranty :one
SELECT * FROM frotacerta_v2.warranties WHERE id=$1 AND vehicle_id=$2 FOR UPDATE;

-- name: FindWarrantyFailure :one
SELECT * FROM frotacerta_v2.warranty_failures WHERE warranty_id=$1 AND request_id=$2;

-- name: CreateWarrantyFailure :one
INSERT INTO frotacerta_v2.warranty_failures (id,warranty_id,request_id,occurred_on,odometer_km,description,covered)
VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING *;

-- name: LinkWarrantyFailureClaim :exec
UPDATE frotacerta_v2.warranty_failures SET claim_id=$2 WHERE id=$1;

-- name: FindActiveWarrantyClaim :one
SELECT * FROM frotacerta_v2.warranty_claims WHERE warranty_id=$1 AND status IN ('OPEN','SUBMITTED') FOR UPDATE;

-- name: OpenWarrantyClaim :one
INSERT INTO frotacerta_v2.warranty_claims (id,warranty_id,failure_id,status,notes)
VALUES ($1,$2,$3,'OPEN','') RETURNING *;

-- name: LockWarrantyClaim :one
SELECT c.*,w.supplier,w.invoice FROM frotacerta_v2.warranty_claims c
JOIN frotacerta_v2.warranties w ON w.id=c.warranty_id WHERE c.id=$1 AND w.vehicle_id=$2 FOR UPDATE OF c;

-- name: ListWarrantyClaims :many
SELECT c.*,w.supplier,w.invoice FROM frotacerta_v2.warranty_claims c
JOIN frotacerta_v2.warranties w ON w.id=c.warranty_id
WHERE w.vehicle_id=$1 AND (NOT sqlc.arg(active_only)::bool OR c.status IN ('OPEN','SUBMITTED'))
ORDER BY c.created_at DESC,c.id DESC LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: UpdateWarrantyClaim :one
UPDATE frotacerta_v2.warranty_claims SET status=$2,notes=$3,updated_at=clock_timestamp()
WHERE id=$1 RETURNING *;

-- name: AddWarrantyAudit :exec
INSERT INTO frotacerta_v2.warranty_audit (id,vehicle_id,actor_id,entity_id,action,changes)
VALUES ($1,$2,$3,$4,$5,$6);
