-- +goose Up
ALTER TABLE frotacerta_v2.maintenance_orders ADD CONSTRAINT warranty_order_vehicle_unique UNIQUE(id, vehicle_id);
ALTER TABLE frotacerta_v2.maintenance_order_items ADD CONSTRAINT warranty_item_order_unique UNIQUE(id, order_id);

CREATE TABLE frotacerta_v2.warranties (
 id uuid PRIMARY KEY,
 vehicle_id uuid NOT NULL,
 order_id uuid NOT NULL,
 item_id uuid NOT NULL UNIQUE,
 item_kind text NOT NULL CHECK (item_kind IN ('PART','LABOR')),
 item_description text NOT NULL CHECK (length(item_description) BETWEEN 2 AND 250),
 supplier text NOT NULL CHECK (length(supplier) BETWEEN 2 AND 120),
 invoice text NOT NULL CHECK (length(invoice) BETWEEN 1 AND 80),
 starts_on date NOT NULL,
 starts_km integer NOT NULL CHECK (starts_km BETWEEN 0 AND 10000000),
 expires_on date CHECK (expires_on >= starts_on),
 expires_km integer CHECK (expires_km BETWEEN starts_km AND 10000000),
 UNIQUE (id, vehicle_id),
 CHECK (expires_on IS NOT NULL OR expires_km IS NOT NULL),
 FOREIGN KEY (order_id, vehicle_id) REFERENCES frotacerta_v2.maintenance_orders(id, vehicle_id),
 FOREIGN KEY (item_id, order_id) REFERENCES frotacerta_v2.maintenance_order_items(id, order_id)
);
CREATE INDEX warranties_vehicle ON frotacerta_v2.warranties(vehicle_id,id);

CREATE TABLE frotacerta_v2.warranty_failures (
 id uuid PRIMARY KEY,
 warranty_id uuid NOT NULL,
 request_id uuid NOT NULL,
 occurred_on date NOT NULL,
 odometer_km integer NOT NULL CHECK (odometer_km BETWEEN 0 AND 10000000),
 description text NOT NULL CHECK (length(description) BETWEEN 2 AND 500),
 covered boolean NOT NULL,
 claim_id uuid,
 UNIQUE(warranty_id, request_id),
 UNIQUE(id,warranty_id),
 FOREIGN KEY (warranty_id) REFERENCES frotacerta_v2.warranties(id)
);

CREATE TABLE frotacerta_v2.warranty_claims (
 id uuid PRIMARY KEY,
 warranty_id uuid NOT NULL,
 failure_id uuid NOT NULL UNIQUE,
 status text NOT NULL CHECK (status IN ('OPEN','SUBMITTED','REIMBURSED','REJECTED')),
 notes text NOT NULL CHECK (length(notes) <= 500),
 UNIQUE(id,warranty_id),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY (failure_id,warranty_id) REFERENCES frotacerta_v2.warranty_failures(id,warranty_id)
);
ALTER TABLE frotacerta_v2.warranty_failures ADD CONSTRAINT warranty_failure_claim_fk
 FOREIGN KEY (claim_id,warranty_id) REFERENCES frotacerta_v2.warranty_claims(id,warranty_id);
CREATE INDEX warranty_claims_warranty ON frotacerta_v2.warranty_claims(warranty_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX warranty_one_active_claim ON frotacerta_v2.warranty_claims(warranty_id) WHERE status IN ('OPEN','SUBMITTED');

CREATE TABLE frotacerta_v2.warranty_audit (
 id uuid PRIMARY KEY,
 vehicle_id uuid NOT NULL REFERENCES frotacerta_v2.vehicles(id),
 actor_id uuid NOT NULL REFERENCES frotacerta_v2.users(id),
 entity_id uuid NOT NULL,
 action text NOT NULL,
 changes jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX warranty_audit_vehicle ON frotacerta_v2.warranty_audit(vehicle_id,created_at);
UPDATE frotacerta_v2.schema_metadata SET version = 9 WHERE id = 1;

-- +goose Down
DROP TABLE frotacerta_v2.warranty_audit;
ALTER TABLE frotacerta_v2.warranty_failures DROP CONSTRAINT warranty_failure_claim_fk;
DROP TABLE frotacerta_v2.warranty_claims;
DROP TABLE frotacerta_v2.warranty_failures;
DROP TABLE frotacerta_v2.warranties;
ALTER TABLE frotacerta_v2.maintenance_order_items DROP CONSTRAINT warranty_item_order_unique;
ALTER TABLE frotacerta_v2.maintenance_orders DROP CONSTRAINT warranty_order_vehicle_unique;
UPDATE frotacerta_v2.schema_metadata SET version = 8 WHERE id = 1;
