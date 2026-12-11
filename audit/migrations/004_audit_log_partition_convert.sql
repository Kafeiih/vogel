-- Step 2 of 2 in converting audit_log into a table partitioned by year (see
-- 003_audit_log_partition_prepare.sql for why there are two steps and what the
-- first one proves).
--
-- What this does, all in ONE transaction:
--   1. Renames the existing table to audit_log_legacy (and its indexes to
--      idx_audit_log_legacy_*), and swaps its primary key (id) for the unique
--      index (id, created_at) that 003 built. Both are metadata-only.
--   2. Creates the partitioned parent audit_log, partitioned by RANGE
--      (created_at), with the same columns and index names and
--      PRIMARY KEY (id, created_at).
--   3. Attaches audit_log_legacy as the oldest partition, FROM (MINVALUE) TO
--      (cutoff). The cutoff is read back from the CHECK constraint 003 added.
--      Because that CHECK is validated and the index already exists, the
--      attach neither scans the table nor builds an index: it is a metadata
--      change, so audit_log_legacy keeps its physical storage and rows.
--   4. Creates the append-only guards on the parent (row trigger, cloned to
--      every partition; TRUNCATE trigger, which is per table) and creates the
--      yearly partitions from the current year through 3 years ahead. The
--      legacy table's own row trigger is dropped in the same transaction,
--      right before the attach, because the parent's cloned trigger carries
--      the same name and PostgreSQL refuses to attach a partition that already
--      has one; no other session can observe the table between the two steps.
--   5. Copies every table privilege audit_log had (any grantee, PUBLIC
--      included, with its grant option) onto the new parent: without INSERT on
--      the parent, every audited mutation of a consumer would start failing.
--      Column-level privileges are not copied.
--
-- Locking: SET LOCAL lock_timeout makes the migration fail after 5 seconds
-- instead of queueing every audit write behind its ACCESS EXCLUSIVE lock. If
-- that happens nothing was changed (the transaction rolled back): retry when
-- the table is quieter. The lock is held only for catalog changes, not for the
-- size of the table.
--
-- Maintenance after this migration (see the two functions below):
--   - vogel_audit_log_ensure_partitions creates the yearly partitions ahead of
--     time. There is deliberately NO DEFAULT partition: a row for a year that
--     was not provisioned fails the INSERT loudly instead of silently piling
--     up in a catch-all. Because audit.Record runs inside the caller's
--     business transaction, that failure would roll the business write back, so
--     something must call it periodically (a daily job is plenty).
--   - vogel_audit_log_detach_expired is the retention procedure that replaces
--     the trigger-disabling DELETE described in 002: it detaches partitions
--     that are entirely older than the retention period and returns their
--     names. It never drops anything; the owner archives the detached tables
--     and drops them.
--
-- Down restores a plain audit_log table that holds every row, including rows
-- that landed in yearly partitions (they are copied into the legacy table, the
-- only step that moves rows), the original indexes, triggers and grants. The
-- original primary key (id) and the unique index from 003 are rebuilt. Down
-- fails if audit_log_legacy was already detached by retention, and yearly
-- partitions that were detached earlier are not restored.

-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Reads and checks what 003 left behind; fails early, with a clear message, if
-- 003 was skipped, did not finish, or the cutoff constraint was dropped.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.vogel_audit_cutoff() RETURNS timestamptz
LANGUAGE plpgsql AS $$
DECLARE
    def       text;
    validated boolean;
BEGIN
    SELECT pg_get_constraintdef(oid), convalidated INTO def, validated
    FROM pg_constraint
    WHERE conrelid = 'audit_log'::regclass AND conname = 'audit_log_created_at_cutoff';
    IF def IS NULL THEN
        RAISE EXCEPTION 'audit_log has no audit_log_created_at_cutoff constraint: migration 003 has not completed'
            USING HINT = 'Run migration 003 again (migrate down, then up) and retry.';
    END IF;
    IF NOT validated THEN
        RAISE EXCEPTION 'audit_log_created_at_cutoff is not validated: migration 003 did not finish'
            USING HINT = 'Run migration 003 again (migrate down, then up) and retry.';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_index
        WHERE indexrelid = to_regclass('idx_audit_log_id_created') AND indisvalid AND indisunique
    ) THEN
        RAISE EXCEPTION 'idx_audit_log_id_created is missing or INVALID: migration 003 did not finish'
            USING HINT = 'Run migration 003 again (migrate down, then up) and retry.';
    END IF;
    RETURN substring(def from '''([^'']+)''::timestamp with time zone')::timestamptz;
END;
$$;
-- +goose StatementEnd

-- Fail before touching anything, and remember the cutoff for the attach below
-- (after the rename, audit_log is the new parent and no longer carries it).
SELECT set_config('vogel.audit_log_cutoff', pg_temp.vogel_audit_cutoff()::text, true);

ALTER TABLE audit_log RENAME TO audit_log_legacy;

-- Swap the legacy primary key (id) for the unique index (id, created_at): the
-- partitioned parent's PRIMARY KEY (id, created_at) needs a matching
-- constraint-backed index on every partition, and a partition cannot have two
-- primary keys. Lookups by id still probe this index (id is its first column).
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    SELECT conname INTO pk
    FROM pg_constraint
    WHERE conrelid = 'audit_log_legacy'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format(
            'ALTER TABLE audit_log_legacy DROP CONSTRAINT %I, ADD CONSTRAINT audit_log_legacy_pkey PRIMARY KEY USING INDEX idx_audit_log_id_created',
            pk);
    ELSE
        EXECUTE 'ALTER TABLE audit_log_legacy ADD CONSTRAINT audit_log_legacy_pkey PRIMARY KEY USING INDEX idx_audit_log_id_created';
    END IF;
END;
$$;
-- +goose StatementEnd

-- idx_audit_log_resource -> idx_audit_log_legacy_resource, and so on.
-- +goose StatementBegin
DO $$
DECLARE
    idx text;
BEGIN
    FOR idx IN
        SELECT c.relname
        FROM pg_index i
        JOIN pg_class c ON c.oid = i.indexrelid
        WHERE i.indrelid = 'audit_log_legacy'::regclass
          AND c.relname LIKE 'idx\_audit\_log\_%'
          AND c.relname NOT LIKE 'idx\_audit\_log\_legacy\_%'
    LOOP
        EXECUTE format('ALTER INDEX %I RENAME TO %I', idx,
            'idx_audit_log_legacy_' || substr(idx, length('idx_audit_log_') + 1));
    END LOOP;
END;
$$;
-- +goose StatementEnd

CREATE TABLE audit_log (
    id                  UUID NOT NULL,
    resource_type       TEXT NOT NULL,
    resource_id         TEXT NOT NULL,
    aggregate_type      TEXT,
    aggregate_id        TEXT,
    operation_category  TEXT NOT NULL,
    operation_name      TEXT NOT NULL DEFAULT '',
    status              TEXT NOT NULL DEFAULT 'success',
    actor_id            TEXT NOT NULL,
    username            TEXT NOT NULL,
    source              TEXT NOT NULL DEFAULT 'http',
    request_id          TEXT,
    ip                  TEXT DEFAULT '',
    user_agent          TEXT DEFAULT '',
    object_repr         TEXT DEFAULT '',
    input_payload       JSONB,
    before_snapshot     JSONB,
    after_snapshot      JSONB,
    changed_fields      JSONB,
    affected_resources  JSONB,
    error_code          TEXT,
    error_message       TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);

CREATE INDEX idx_audit_log_resource  ON audit_log (resource_type, resource_id);
CREATE INDEX idx_audit_log_aggregate ON audit_log (aggregate_type, aggregate_id)
    WHERE aggregate_type IS NOT NULL;
CREATE INDEX idx_audit_log_actor     ON audit_log (actor_id);
CREATE INDEX idx_audit_log_category  ON audit_log (operation_category);
CREATE INDEX idx_audit_log_name      ON audit_log (operation_name);
CREATE INDEX idx_audit_log_status    ON audit_log (status);
CREATE INDEX idx_audit_log_created   ON audit_log (created_at DESC);

-- Append-only guards on the parent. The row trigger is cloned to every
-- partition (including ones created later); the TRUNCATE trigger is not, so it
-- is added to each partition when it is created.
CREATE TRIGGER vogel_audit_log_no_update_delete
    BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION vogel_audit_log_reject_mutation();

CREATE TRIGGER vogel_audit_log_no_truncate
    BEFORE TRUNCATE ON audit_log
    FOR EACH STATEMENT EXECUTE FUNCTION vogel_audit_log_reject_mutation();

-- Replaced by the clone from the parent when the partition is attached (same
-- transaction: the table is never unguarded). The legacy table keeps its own
-- TRUNCATE trigger so truncating it directly is still rejected.
DROP TRIGGER vogel_audit_log_no_update_delete ON audit_log_legacy;

-- +goose StatementBegin
DO $$
BEGIN
    EXECUTE format(
        'ALTER TABLE audit_log ATTACH PARTITION audit_log_legacy FOR VALUES FROM (MINVALUE) TO (%L)',
        current_setting('vogel.audit_log_cutoff'));
END;
$$;
-- +goose StatementEnd

-- Creates audit_log_y<YYYY> for the current UTC year through years_ahead years
-- from now, skipping years that already have a partition or are covered by
-- audit_log_legacy. Idempotent. Call it periodically: a row for a year without
-- a partition makes the INSERT fail. SECURITY DEFINER because creating a
-- partition needs ownership of audit_log, which the runtime role does not
-- have; EXECUTE is therefore not granted to PUBLIC (grant it to the role that
-- runs the periodic job). Its search_path is pinned with pg_temp last.
--
-- Years already covered are found in the catalog, never by matching an error
-- message: the message text follows the server's lc_messages, and a localized
-- "would overlap" made this function fail on non-English servers. Creating a
-- partition takes ACCESS EXCLUSIVE on audit_log, so lock_timeout bounds how
-- long audit writes can queue behind it; on timeout (55P03) the caller retries
-- later. DateStyle and TimeZone are fixed so the legacy bound read back from
-- pg_get_expr always parses.
-- +goose StatementBegin
CREATE FUNCTION vogel_audit_log_ensure_partitions(years_ahead integer) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER
SET lock_timeout = '5s' SET datestyle = 'ISO, YMD' SET timezone = 'UTC' AS $$
DECLARE
    first_year   integer := extract(year FROM now() AT TIME ZONE 'UTC');
    yr           integer;
    part         text;
    part_oid     oid;
    qualified    text;
    parent_oid   oid;
    parent_nsp   text;
    legacy_upper timestamptz;
    grantee_name text;
BEGIN
    IF years_ahead IS NULL OR years_ahead < 0 OR years_ahead > 10 THEN
        RAISE EXCEPTION 'years_ahead must be between 0 and 10, got %', years_ahead
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    -- Serialize concurrent callers (two workers, or a worker and a deploy).
    PERFORM pg_advisory_xact_lock(hashtext('vogel_audit_log_ensure_partitions'));

    -- The search_path is pinned to pg_catalog, <schema>, pg_temp (set below),
    -- so a caller's temporary table cannot shadow audit_log. Everything after
    -- this point names objects by schema or by OID, never by bare name.
    parent_oid := 'audit_log'::regclass;
    SELECT n.nspname INTO parent_nsp
      FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
     WHERE c.oid = parent_oid;

    -- Upper bound of audit_log_legacy while it is attached: FOR VALUES FROM
    -- (MINVALUE) TO ('<cutoff>'). Once retention detaches it, it covers nothing.
    SELECT (regexp_match(pg_get_expr(c.relpartbound, c.oid), 'TO \(''([^'']+)''\)'))[1]::timestamptz
      INTO legacy_upper
      FROM pg_inherits i
      JOIN pg_class c ON c.oid = i.inhrelid
     WHERE i.inhparent = parent_oid
       AND c.relname = 'audit_log_legacy';

    FOR yr IN first_year .. first_year + years_ahead LOOP
        part := format('audit_log_y%s', yr);

        -- Skip a year that already has its partition, or that the legacy
        -- partition still covers (its cutoff is after the year's start).
        IF EXISTS (
            SELECT 1
              FROM pg_inherits i
              JOIN pg_class c ON c.oid = i.inhrelid
             WHERE i.inhparent = parent_oid
               AND c.relname = part
        ) OR (legacy_upper IS NOT NULL AND make_timestamptz(yr, 1, 1, 0, 0, 0, 'UTC') < legacy_upper) THEN
            CONTINUE;
        END IF;

        qualified := format('%I.%I', parent_nsp, part);
        EXECUTE format(
            'CREATE TABLE %s PARTITION OF %I.audit_log FOR VALUES FROM (%L) TO (%L)',
            qualified, parent_nsp, format('%s-01-01 00:00:00+00', yr), format('%s-01-01 00:00:00+00', yr + 1));

        SELECT c.oid INTO part_oid
          FROM pg_inherits i
          JOIN pg_class c ON c.oid = i.inhrelid
         WHERE i.inhparent = parent_oid
           AND c.relname = part;

        -- Default privileges of the owner may hand DML on the new table to
        -- other roles. Rows are reached through audit_log, so nobody but the
        -- owner needs more than SELECT and INSERT on a partition.
        EXECUTE format('REVOKE UPDATE, DELETE, TRUNCATE ON %s FROM PUBLIC', qualified);
        FOR grantee_name IN
            SELECT DISTINCT quote_ident(r.rolname)
              FROM pg_class c, aclexplode(c.relacl) a, pg_roles r
             WHERE c.oid = part_oid
               AND a.grantee <> 0
               AND a.grantee <> c.relowner
               AND r.oid = a.grantee
        LOOP
            EXECUTE format('REVOKE UPDATE, DELETE, TRUNCATE ON %s FROM %s', qualified, grantee_name);
        END LOOP;

        EXECUTE format(
            'CREATE TRIGGER vogel_audit_log_no_truncate BEFORE TRUNCATE ON %s FOR EACH STATEMENT EXECUTE FUNCTION %I.vogel_audit_log_reject_mutation()',
            qualified, parent_nsp);
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- Pin the search_path to the schema the migration runs in, with pg_temp last:
-- a SECURITY DEFINER function must not resolve names through the caller's
-- temporary schema (PostgreSQL searches pg_temp first unless it is listed).
-- +goose StatementBegin
DO $$
BEGIN
    EXECUTE format(
        'ALTER FUNCTION vogel_audit_log_ensure_partitions(integer) SET search_path = pg_catalog, %I, pg_temp',
        current_schema());
END;
$$;
-- +goose StatementEnd

-- Detaches every partition of audit_log (yearly ones and audit_log_legacy)
-- whose upper bound is at or before now() - retention, and returns their
-- names. Detached tables keep their rows and stay append-only (PostgreSQL
-- removes the row trigger cloned from the parent on detach, so it is recreated
-- as the table's own); this never drops anything: archive them, then drop them
-- as the table owner. It
-- needs ownership of audit_log (SECURITY INVOKER on purpose: the runtime role
-- must not be able to run it) and takes an ACCESS EXCLUSIVE lock on audit_log
-- briefly per partition, so it fails after 5 seconds instead of queueing
-- writers; run it from a periodic job as the owner.
-- +goose StatementBegin
CREATE FUNCTION vogel_audit_log_detach_expired(retention interval) RETURNS SETOF text
LANGUAGE plpgsql SET lock_timeout = '5s' AS $$
DECLARE
    part        record;
    upper_bound timestamptz;
BEGIN
    IF retention IS NULL OR retention < interval '0' THEN
        RAISE EXCEPTION 'retention must not be negative'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    FOR part IN
        SELECT c.relname, n.nspname, pg_get_expr(c.relpartbound, c.oid) AS bound
        FROM pg_inherits i
        JOIN pg_class c ON c.oid = i.inhrelid
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE i.inhparent = 'audit_log'::regclass
        ORDER BY c.relname
    LOOP
        upper_bound := substring(part.bound from 'TO \(''([^'']+)''\)')::timestamptz;
        IF upper_bound IS NOT NULL AND upper_bound <= now() - retention THEN
            EXECUTE format('ALTER TABLE audit_log DETACH PARTITION %I.%I', part.nspname, part.relname);
            EXECUTE format(
                'CREATE TRIGGER vogel_audit_log_no_update_delete BEFORE UPDATE OR DELETE ON %I.%I FOR EACH ROW EXECUTE FUNCTION vogel_audit_log_reject_mutation()',
                part.nspname, part.relname);
            RETURN NEXT part.relname::text;
        END IF;
    END LOOP;
END;
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION vogel_audit_log_ensure_partitions(integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION vogel_audit_log_detach_expired(interval) FROM PUBLIC;

SELECT vogel_audit_log_ensure_partitions(3);

-- Copy the old table's privileges to the new parent.
-- +goose StatementBegin
DO $$
DECLARE
    acl record;
BEGIN
    FOR acl IN
        SELECT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE quote_ident(pg_get_userbyid(a.grantee)) END AS grantee,
               a.privilege_type,
               a.is_grantable
        FROM pg_class c, LATERAL aclexplode(c.relacl) a
        WHERE c.oid = 'audit_log_legacy'::regclass
          AND a.grantee <> (SELECT oid FROM pg_roles WHERE rolname = current_user)
    LOOP
        EXECUTE format('GRANT %s ON audit_log TO %s%s',
            acl.privilege_type, acl.grantee,
            CASE WHEN acl.is_grantable THEN ' WITH GRANT OPTION' ELSE '' END);
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout = '5s';

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_inherits
        WHERE inhrelid = to_regclass('audit_log_legacy') AND inhparent = to_regclass('audit_log')
    ) THEN
        RAISE EXCEPTION 'audit_log_legacy is not a partition of audit_log (already detached by retention?): cannot restore the plain table'
            USING HINT = 'Restore audit_log_legacy by hand or rebuild audit_log from the remaining partitions.';
    END IF;
END;
$$;
-- +goose StatementEnd

-- From here the parent holds only the yearly partitions. The legacy table is
-- standalone again; its rows stay where they are, and the rows of the yearly
-- partitions are appended to it. The cutoff CHECK would reject them, so it
-- goes; applying 003 and then this migration again re-creates it.
ALTER TABLE audit_log DETACH PARTITION audit_log_legacy;
ALTER TABLE audit_log_legacy DROP CONSTRAINT IF EXISTS audit_log_created_at_cutoff;
INSERT INTO audit_log_legacy SELECT * FROM audit_log;
DROP TABLE audit_log;
ALTER TABLE audit_log_legacy RENAME TO audit_log;

-- Original primary key (id) and the unique index 003 built. These are the
-- only index builds of Down.
CREATE UNIQUE INDEX idx_audit_log_id_created ON audit_log (id, created_at);
ALTER TABLE audit_log DROP CONSTRAINT audit_log_legacy_pkey;
ALTER TABLE audit_log ADD CONSTRAINT audit_log_pkey PRIMARY KEY (id);

-- +goose StatementBegin
DO $$
DECLARE
    idx text;
BEGIN
    FOR idx IN
        SELECT c.relname
        FROM pg_index i
        JOIN pg_class c ON c.oid = i.indexrelid
        WHERE i.indrelid = 'audit_log'::regclass
          AND c.relname LIKE 'idx\_audit\_log\_legacy\_%'
    LOOP
        EXECUTE format('ALTER INDEX %I RENAME TO %I', idx,
            'idx_audit_log_' || substr(idx, length('idx_audit_log_legacy_') + 1));
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- Detaching removed the row trigger cloned from the parent (and the legacy
-- table's own was dropped by Up); recreate it so the table is as 002 left it.
CREATE TRIGGER vogel_audit_log_no_update_delete
    BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION vogel_audit_log_reject_mutation();

DROP FUNCTION vogel_audit_log_detach_expired(interval);
DROP FUNCTION vogel_audit_log_ensure_partitions(integer);
