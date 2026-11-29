-- +goose Up
CREATE TABLE frotacerta_v2.installation_owner (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 user_id uuid NOT NULL REFERENCES frotacerta_v2.users(id),
 created_at timestamptz NOT NULL DEFAULT now()
);
UPDATE frotacerta_v2.schema_metadata SET version = 5 WHERE id = 1;

-- +goose Down
DROP TABLE frotacerta_v2.installation_owner;
UPDATE frotacerta_v2.schema_metadata SET version = 4 WHERE id = 1;
