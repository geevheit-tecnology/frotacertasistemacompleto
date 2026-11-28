-- +goose Up
ALTER TABLE frotacerta_v2.vehicles
 ADD COLUMN fipe_category text NOT NULL DEFAULT '',
 ADD COLUMN fipe_code text NOT NULL DEFAULT '',
 ADD COLUMN fipe_year_id text NOT NULL DEFAULT '',
 ADD CONSTRAINT vehicle_fipe_reference CHECK (
   (fipe_category = '' AND fipe_code = '' AND fipe_year_id = '')
   OR (fipe_category IN ('cars','motorcycles','trucks') AND fipe_code ~ '^[0-9]{6}-[0-9]$'
       AND fipe_year_id ~ '^([0-9]{4}|32000)-[0-9]$')
 );
CREATE INDEX vehicle_fipe_lookup ON frotacerta_v2.vehicles(fipe_category, fipe_code, fipe_year_id) WHERE fipe_code <> '';
CREATE TABLE frotacerta_v2.fipe_quotes (
 category text NOT NULL,
 code text NOT NULL,
 year_id text NOT NULL,
 last_attempt_at timestamptz NOT NULL,
 amount_cents bigint CHECK (amount_cents > 0),
 reference_month text NOT NULL DEFAULT '',
 reference_period integer NOT NULL DEFAULT 0,
 checked_at timestamptz,
 PRIMARY KEY (category, code, year_id)
);
UPDATE frotacerta_v2.schema_metadata SET version = 4 WHERE id = 1;

-- +goose Down
DROP TABLE frotacerta_v2.fipe_quotes;
ALTER TABLE frotacerta_v2.vehicles DROP CONSTRAINT vehicle_fipe_reference,
 DROP COLUMN fipe_category, DROP COLUMN fipe_code, DROP COLUMN fipe_year_id;
UPDATE frotacerta_v2.schema_metadata SET version = 3 WHERE id = 1;
