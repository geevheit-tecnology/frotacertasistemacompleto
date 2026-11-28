-- +goose Up
CREATE TABLE frotacerta_v2.companies (
 id uuid PRIMARY KEY,
 name text NOT NULL CHECK (length(name) BETWEEN 2 AND 120)
);
CREATE TABLE frotacerta_v2.profiles (
 code text PRIMARY KEY,
 name text NOT NULL
);
INSERT INTO frotacerta_v2.profiles (code,name) VALUES
 ('DIRETORIA','Diretoria'),('FINANCEIRO','Financeiro'),('GESTOR_FROTA','Gestor de frota'),
 ('MANUTENCAO','Manutenção'),('OFICINA','Oficina'),('MOTORISTA','Motorista');
CREATE TABLE frotacerta_v2.branches (
 id uuid PRIMARY KEY,
 company_id uuid NOT NULL REFERENCES frotacerta_v2.companies(id),
 name text NOT NULL CHECK (length(name) BETWEEN 2 AND 120),
 active boolean NOT NULL DEFAULT true,
 UNIQUE (id, company_id),
 UNIQUE (company_id, name)
);
CREATE TABLE frotacerta_v2.users (
 id uuid PRIMARY KEY,
 company_id uuid NOT NULL REFERENCES frotacerta_v2.companies(id),
 branch_id uuid,
 name text NOT NULL CHECK (length(name) BETWEEN 2 AND 120),
 email text NOT NULL UNIQUE CHECK (email = lower(email)),
 password_hash text NOT NULL,
 role text NOT NULL REFERENCES frotacerta_v2.profiles(code),
 active boolean NOT NULL DEFAULT true,
 FOREIGN KEY (branch_id,company_id) REFERENCES frotacerta_v2.branches(id,company_id),
 CHECK (branch_id IS NOT NULL OR role = 'DIRETORIA')
);
CREATE INDEX identity_users_scope ON frotacerta_v2.users(company_id,branch_id,id);
CREATE TABLE frotacerta_v2.sessions (
 id uuid PRIMARY KEY,
 user_id uuid NOT NULL REFERENCES frotacerta_v2.users(id),
 refresh_hash bytea NOT NULL,
 expires_at timestamptz NOT NULL,
 revoked boolean NOT NULL DEFAULT false
);
CREATE INDEX identity_sessions_user ON frotacerta_v2.sessions(user_id);
CREATE TABLE frotacerta_v2.identity_audit (
 id uuid PRIMARY KEY,
 company_id uuid NOT NULL REFERENCES frotacerta_v2.companies(id),
 actor_id uuid NOT NULL REFERENCES frotacerta_v2.users(id),
 action text NOT NULL,
 entity_id uuid NOT NULL,
 changes jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX identity_audit_scope ON frotacerta_v2.identity_audit(company_id,created_at);
UPDATE frotacerta_v2.schema_metadata SET version = 2 WHERE id = 1;

-- +goose Down
DROP TABLE frotacerta_v2.identity_audit;
DROP TABLE frotacerta_v2.sessions;
DROP TABLE frotacerta_v2.users;
DROP TABLE frotacerta_v2.branches;
DROP TABLE frotacerta_v2.profiles;
DROP TABLE frotacerta_v2.companies;
UPDATE frotacerta_v2.schema_metadata SET version = 1 WHERE id = 1;
