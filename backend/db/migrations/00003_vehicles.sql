-- +goose Up
CREATE TABLE frotacerta_v2.vehicles (
 id uuid PRIMARY KEY,
 company_id uuid NOT NULL REFERENCES frotacerta_v2.companies(id),
 branch_id uuid NOT NULL,
 plate text NOT NULL CHECK (plate ~ '^[A-Z]{3}[0-9][A-Z0-9][0-9]{2}$'),
 renavam text NOT NULL CHECK (renavam ~ '^[0-9]{11}$'),
 chassis text NOT NULL CHECK (chassis ~ '^[A-HJ-NPR-Z0-9]{17}$'),
 prefix text NOT NULL CHECK (length(prefix) BETWEEN 1 AND 30),
 brand text NOT NULL CHECK (length(brand) BETWEEN 1 AND 80),
 model text NOT NULL CHECK (length(model) BETWEEN 1 AND 80),
 year integer NOT NULL CHECK (year BETWEEN 1900 AND 9999),
 type text NOT NULL CHECK (length(type) BETWEEN 1 AND 50),
 cost_center text NOT NULL CHECK (length(cost_center) BETWEEN 1 AND 80),
 status text NOT NULL CHECK (status IN ('EM_AQUISICAO','EM_IMPLANTACAO','ATIVO','EM_MANUTENCAO','BLOQUEADO','RESERVA','EM_VENDA','BAIXADO')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY (branch_id, company_id) REFERENCES frotacerta_v2.branches(id, company_id),
 UNIQUE (company_id, plate),
 UNIQUE (company_id, renavam),
 UNIQUE (company_id, chassis)
);
CREATE INDEX vehicles_company_branch ON frotacerta_v2.vehicles(company_id, branch_id, id);
CREATE INDEX vehicles_company ON frotacerta_v2.vehicles(company_id, id);

CREATE TABLE frotacerta_v2.vehicle_timeline (
 id uuid PRIMARY KEY,
 vehicle_id uuid NOT NULL REFERENCES frotacerta_v2.vehicles(id),
 actor_id uuid NOT NULL REFERENCES frotacerta_v2.users(id),
 branch_id uuid REFERENCES frotacerta_v2.branches(id),
 action text NOT NULL CHECK (action IN ('CREATED','UPDATED','STATUS_CHANGED')),
 before_data jsonb,
 after_data jsonb NOT NULL,
 reason text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX vehicle_timeline_order ON frotacerta_v2.vehicle_timeline(vehicle_id, created_at DESC, id DESC);
UPDATE frotacerta_v2.schema_metadata SET version = 3 WHERE id = 1;

-- +goose Down
DROP TABLE frotacerta_v2.vehicle_timeline;
DROP TABLE frotacerta_v2.vehicles;
UPDATE frotacerta_v2.schema_metadata SET version = 2 WHERE id = 1;
