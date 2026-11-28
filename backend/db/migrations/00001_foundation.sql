-- +goose Up
CREATE SCHEMA frotacerta_v2;
CREATE TABLE frotacerta_v2.schema_metadata (
    id integer PRIMARY KEY CHECK (id = 1),
    version integer NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO frotacerta_v2.schema_metadata (id, version) VALUES (1, 1);

-- +goose Down
DROP TABLE frotacerta_v2.schema_metadata;
DROP SCHEMA frotacerta_v2;
