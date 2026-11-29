-- +goose Up
CREATE TABLE frotacerta_v2.vehicle_documents (
 id uuid PRIMARY KEY,
 vehicle_id uuid NOT NULL REFERENCES frotacerta_v2.vehicles(id),
 kind text NOT NULL CHECK (kind IN ('CRLV','SEGURO','RNTRC','IPVA','LICENCIAMENTO','TACOGRAFO')),
 expires_on date NOT NULL,
 attachment_type text NOT NULL DEFAULT '',
 attachment_size integer NOT NULL DEFAULT 0,
 attachment bytea,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE (vehicle_id, kind),
 CHECK (
  (attachment IS NULL AND attachment_type = '' AND attachment_size = 0)
  OR (attachment IS NOT NULL AND attachment_type IN ('application/pdf','image/jpeg','image/png')
    AND attachment_size BETWEEN 1 AND 2097152 AND octet_length(attachment) = attachment_size)
 )
);
CREATE INDEX vehicle_documents_expiration ON frotacerta_v2.vehicle_documents(expires_on);

CREATE TABLE frotacerta_v2.vehicle_document_audit (
 id uuid PRIMARY KEY,
 document_id uuid NOT NULL REFERENCES frotacerta_v2.vehicle_documents(id),
 actor_id uuid NOT NULL REFERENCES frotacerta_v2.users(id),
 action text NOT NULL CHECK (action IN ('CREATED','UPDATED','ATTACHMENT_SET')),
 before_data jsonb,
 after_data jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX vehicle_document_audit_document ON frotacerta_v2.vehicle_document_audit(document_id, created_at);

CREATE TABLE frotacerta_v2.vehicle_document_alerts (
 document_id uuid NOT NULL REFERENCES frotacerta_v2.vehicle_documents(id),
 expires_on date NOT NULL,
 threshold_days integer NOT NULL CHECK (threshold_days IN (7,15,30)),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY (document_id, expires_on, threshold_days)
);
UPDATE frotacerta_v2.schema_metadata SET version = 7 WHERE id = 1;

-- +goose Down
DROP TABLE frotacerta_v2.vehicle_document_alerts;
DROP TABLE frotacerta_v2.vehicle_document_audit;
DROP TABLE frotacerta_v2.vehicle_documents;
UPDATE frotacerta_v2.schema_metadata SET version = 6 WHERE id = 1;
