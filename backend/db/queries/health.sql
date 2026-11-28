-- name: GetSchemaVersion :one
SELECT version FROM frotacerta_v2.schema_metadata WHERE id = 1;
