-- name: GetFipeQuote :one
SELECT * FROM frotacerta_v2.fipe_quotes
WHERE category = $1 AND code = $2 AND year_id = $3 AND checked_at IS NOT NULL;

-- name: ListFipePending :many
WITH active AS (
 SELECT DISTINCT fipe_category AS category, fipe_code AS code, fipe_year_id AS year_id
 FROM frotacerta_v2.vehicles WHERE fipe_code <> '' AND status <> 'BAIXADO'
)
SELECT a.category, a.code, a.year_id FROM active a
LEFT JOIN frotacerta_v2.fipe_quotes q USING (category, code, year_id)
WHERE (q.reference_period IS NULL OR q.reference_period < sqlc.arg(current_period))
 AND (q.last_attempt_at IS NULL OR q.last_attempt_at < sqlc.arg(today_start))
ORDER BY q.last_attempt_at NULLS FIRST, a.category, a.code, a.year_id
LIMIT sqlc.arg(batch_limit);

-- name: CountFipeAttempts :one
SELECT count(*) FROM frotacerta_v2.fipe_quotes WHERE last_attempt_at >= $1;

-- name: ClaimFipeAttempt :execrows
INSERT INTO frotacerta_v2.fipe_quotes (category, code, year_id, last_attempt_at)
VALUES ($1, $2, $3, clock_timestamp())
ON CONFLICT (category, code, year_id) DO UPDATE SET last_attempt_at = EXCLUDED.last_attempt_at
WHERE frotacerta_v2.fipe_quotes.last_attempt_at < sqlc.arg(today_start)::timestamptz;

-- name: SaveFipeQuote :exec
UPDATE frotacerta_v2.fipe_quotes
SET amount_cents = sqlc.arg(amount_cents), reference_month = sqlc.arg(reference_month),
 reference_period = sqlc.arg(reference_period), checked_at = clock_timestamp()
WHERE category = sqlc.arg(category) AND code = sqlc.arg(code) AND year_id = sqlc.arg(year_id)
 AND reference_period <= sqlc.arg(reference_period);
