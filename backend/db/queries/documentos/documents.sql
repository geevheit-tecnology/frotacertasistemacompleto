-- name: ListDocuments :many
SELECT id, vehicle_id, kind, expires_on, attachment_type, attachment_size, created_at, updated_at
FROM frotacerta_v2.vehicle_documents WHERE vehicle_id = $1 ORDER BY kind;

-- name: LockDocument :one
SELECT id, vehicle_id, kind, expires_on, attachment_type, attachment_size, created_at, updated_at
FROM frotacerta_v2.vehicle_documents WHERE id = $1 AND vehicle_id = $2 FOR UPDATE;

-- name: CreateDocument :one
INSERT INTO frotacerta_v2.vehicle_documents (id, vehicle_id, kind, expires_on) VALUES ($1,$2,$3,$4)
RETURNING id, vehicle_id, kind, expires_on, attachment_type, attachment_size, created_at, updated_at;

-- name: UpdateDocument :one
UPDATE frotacerta_v2.vehicle_documents SET kind = $3, expires_on = $4, updated_at = clock_timestamp()
WHERE id = $1 AND vehicle_id = $2
RETURNING id, vehicle_id, kind, expires_on, attachment_type, attachment_size, created_at, updated_at;

-- name: SetDocumentAttachment :one
UPDATE frotacerta_v2.vehicle_documents SET attachment_type = $3, attachment_size = $4,
 attachment = $5, updated_at = clock_timestamp()
WHERE id = $1 AND vehicle_id = $2
RETURNING id, vehicle_id, kind, expires_on, attachment_type, attachment_size, created_at, updated_at;

-- name: GetDocumentAttachment :one
SELECT attachment_type, attachment FROM frotacerta_v2.vehicle_documents
WHERE id = $1 AND vehicle_id = $2 AND attachment IS NOT NULL;

-- name: AddDocumentAudit :exec
INSERT INTO frotacerta_v2.vehicle_document_audit (id, document_id, actor_id, action, before_data, after_data)
VALUES ($1,$2,$3,$4,$5,$6);

-- name: GenerateDocumentAlerts :execrows
INSERT INTO frotacerta_v2.vehicle_document_alerts (document_id, expires_on, threshold_days)
SELECT id, expires_on, CASE
 WHEN expires_on - sqlc.arg(today)::date <= 7 THEN 7
 WHEN expires_on - sqlc.arg(today)::date <= 15 THEN 15
 ELSE 30 END
FROM frotacerta_v2.vehicle_documents
WHERE expires_on BETWEEN sqlc.arg(today)::date AND sqlc.arg(today)::date + 30
ON CONFLICT (document_id, expires_on, threshold_days) DO NOTHING;

-- name: ListDocumentAlerts :many
SELECT a.document_id, d.kind, a.expires_on, a.threshold_days, a.created_at
FROM frotacerta_v2.vehicle_document_alerts a JOIN frotacerta_v2.vehicle_documents d
 ON d.id = a.document_id AND d.expires_on = a.expires_on
WHERE d.vehicle_id = $1
ORDER BY a.created_at DESC, a.document_id, a.threshold_days;
