-- +goose Up
CREATE TABLE frotacerta_v2.maintenance_plans (
 id uuid PRIMARY KEY,
 vehicle_id uuid NOT NULL REFERENCES frotacerta_v2.vehicles(id),
 name text NOT NULL CHECK(length(name) BETWEEN 2 AND 120),
 interval_km integer NOT NULL CHECK(interval_km BETWEEN 0 AND 1000000),
 interval_days integer NOT NULL CHECK(interval_days BETWEEN 0 AND 3650),
 baseline_km integer NOT NULL CHECK(baseline_km BETWEEN 0 AND 10000000),
 baseline_on date NOT NULL,
 active boolean NOT NULL,
 UNIQUE (id, vehicle_id),
 UNIQUE (vehicle_id, name),
 CHECK (interval_km > 0 OR interval_days > 0)
);
CREATE INDEX maintenance_plans_vehicle ON frotacerta_v2.maintenance_plans(vehicle_id, id);
CREATE INDEX maintenance_active_plans ON frotacerta_v2.maintenance_plans(id) WHERE active;

CREATE TABLE frotacerta_v2.maintenance_odometer (
 vehicle_id uuid PRIMARY KEY REFERENCES frotacerta_v2.vehicles(id),
 km integer NOT NULL CHECK(km BETWEEN 0 AND 10000000)
);

CREATE TABLE frotacerta_v2.maintenance_orders (
 id uuid PRIMARY KEY,
 vehicle_id uuid NOT NULL REFERENCES frotacerta_v2.vehicles(id),
 plan_id uuid,
 description text NOT NULL CHECK(length(description) BETWEEN 2 AND 500),
 status text NOT NULL CHECK(status IN ('OPEN','CLOSED')),
 due_reason text NOT NULL CHECK(due_reason IN ('MANUAL','KM','DATE','BOTH')),
 opened_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 closed_at timestamptz,
 closed_km integer CHECK(closed_km BETWEEN 0 AND 10000000),
 FOREIGN KEY (plan_id, vehicle_id) REFERENCES frotacerta_v2.maintenance_plans(id, vehicle_id),
 CHECK ((plan_id IS NULL) = (due_reason = 'MANUAL')),
 CHECK ((status = 'CLOSED' AND closed_at IS NOT NULL AND closed_km IS NOT NULL)
     OR (status = 'OPEN' AND closed_at IS NULL AND closed_km IS NULL))
);
CREATE UNIQUE INDEX maintenance_one_open_order ON frotacerta_v2.maintenance_orders(plan_id) WHERE status = 'OPEN';
CREATE INDEX maintenance_orders_vehicle ON frotacerta_v2.maintenance_orders(vehicle_id, opened_at DESC, id DESC);

CREATE TABLE frotacerta_v2.maintenance_order_items (
 id uuid PRIMARY KEY,
 order_id uuid NOT NULL REFERENCES frotacerta_v2.maintenance_orders(id),
 kind text NOT NULL CHECK(kind IN ('PART','LABOR')),
 description text NOT NULL CHECK(length(description) BETWEEN 2 AND 250),
 quantity integer NOT NULL CHECK(quantity BETWEEN 1 AND 10000),
 unit_cost_cents bigint NOT NULL CHECK(unit_cost_cents BETWEEN 0 AND 1000000000),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX maintenance_items_order ON frotacerta_v2.maintenance_order_items(order_id, created_at, id);

CREATE TABLE frotacerta_v2.maintenance_audit (
 id uuid PRIMARY KEY,
 vehicle_id uuid NOT NULL REFERENCES frotacerta_v2.vehicles(id),
 actor_id uuid REFERENCES frotacerta_v2.users(id),
 entity_id uuid NOT NULL,
 action text NOT NULL,
 changes jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX maintenance_audit_vehicle ON frotacerta_v2.maintenance_audit(vehicle_id, created_at);
UPDATE frotacerta_v2.schema_metadata SET version = 8 WHERE id = 1;

-- +goose Down
DROP TABLE frotacerta_v2.maintenance_audit;
DROP TABLE frotacerta_v2.maintenance_order_items;
DROP TABLE frotacerta_v2.maintenance_orders;
DROP TABLE frotacerta_v2.maintenance_odometer;
DROP TABLE frotacerta_v2.maintenance_plans;
UPDATE frotacerta_v2.schema_metadata SET version = 7 WHERE id = 1;
