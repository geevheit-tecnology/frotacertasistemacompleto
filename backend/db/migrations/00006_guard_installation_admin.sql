-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION frotacerta_v2.guard_installation_admin() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    owner_id uuid;
BEGIN
    SELECT user_id INTO owner_id FROM frotacerta_v2.installation_owner WHERE singleton;
    IF owner_id IS NULL THEN
        RETURN NEW;
    END IF;
    IF NEW.id = owner_id THEN
        IF NEW.role <> 'DIRETORIA' OR NOT NEW.active OR NEW.branch_id IS NOT NULL THEN
            RAISE EXCEPTION 'installation administrator must remain active' USING ERRCODE = '23514';
        END IF;
    ELSIF NEW.role = 'DIRETORIA' THEN
        RAISE EXCEPTION 'installation allows only one administrator' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER guard_installation_admin
BEFORE INSERT OR UPDATE OF role, active, branch_id ON frotacerta_v2.users
FOR EACH ROW EXECUTE FUNCTION frotacerta_v2.guard_installation_admin();
UPDATE frotacerta_v2.schema_metadata SET version = 6 WHERE id = 1;

-- +goose Down
DROP TRIGGER guard_installation_admin ON frotacerta_v2.users;
DROP FUNCTION frotacerta_v2.guard_installation_admin();
UPDATE frotacerta_v2.schema_metadata SET version = 5 WHERE id = 1;
