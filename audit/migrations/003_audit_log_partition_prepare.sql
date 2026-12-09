-- Step 1 of 2 in converting audit_log into a table partitioned by year (the
-- step that follows is 004_audit_log_partition_convert.sql).
--
-- Converting an existing, populated table to a partitioned one normally means
-- copying every row. This pair of migrations avoids the copy: the existing
-- table is kept as-is and attached, as the oldest partition, under a new
-- partitioned parent. For that attach to be a metadata-only change, the
-- database must already be able to PROVE two things about the old table, and
-- proving them is what this migration does without blocking audit writes:
--
--   1. A unique index on (id, created_at). The partitioned parent has
--      PRIMARY KEY (id, created_at); the attach reuses this index instead of
--      building one. It is built with CREATE INDEX CONCURRENTLY, which does
--      not block INSERTs (it waits for older transactions, so it can take a
--      while on a big table, but it takes no lock that stops writers).
--   2. A CHECK (created_at < cutoff) that is VALIDATED. The attach needs to
--      know every row fits the partition bound; a validated CHECK lets it skip
--      the full-table scan. It is added NOT VALID (a brief lock, no scan) and
--      then validated (a scan under SHARE UPDATE EXCLUSIVE, which does not
--      block INSERTs).
--
-- The cutoff is the next 1 January 00:00 UTC, or the one after it when fewer
-- than 7 days of the year remain, so rows written between this migration and
-- 004 never violate the CHECK. When the table already holds rows dated in the
-- future (for example after a Down of 004, which folds yearly partitions back
-- into one table), the latest row date is used instead of now(), so the CHECK
-- can always be validated. It is stored in the constraint itself;
-- 004 reads it back from there instead of recomputing it.
--
-- This migration is NO TRANSACTION because CREATE INDEX CONCURRENTLY cannot
-- run inside one. Goose runs each statement on its own, so a failure part-way
-- leaves earlier statements applied. It is written to be safe to re-run: a
-- failed CONCURRENTLY build leaves an INVALID index that is dropped and
-- rebuilt, and an existing constraint is kept (or replaced when its cutoff is
-- too close or already past). Fix the cause (usually a lock timeout) and run
-- migrate up again.
--
-- Locks: the two short ALTER TABLE statements wait up to 5 seconds for the
-- table lock and fail instead of queueing every writer behind them.

-- +goose NO TRANSACTION

-- +goose Up

-- Drop a leftover INVALID index from a previously failed CONCURRENTLY build.
-- DROP INDEX CONCURRENTLY cannot run inside a DO block, so a plain DROP INDEX
-- is used; it only runs on the retry path and is bounded by lock_timeout.
-- +goose StatementBegin
DO $$
BEGIN
    PERFORM set_config('lock_timeout', '5s', true);
    IF EXISTS (
        SELECT 1 FROM pg_index
        WHERE indexrelid = to_regclass('idx_audit_log_id_created') AND NOT indisvalid
    ) THEN
        DROP INDEX idx_audit_log_id_created;
    END IF;
END;
$$;
-- +goose StatementEnd

CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS idx_audit_log_id_created
    ON audit_log (id, created_at);

-- Add the cutoff CHECK (NOT VALID: no scan). Idempotent: an existing
-- constraint is kept unless its cutoff is less than 7 days away or in the
-- past, in which case it is replaced with a fresh one.
-- +goose StatementBegin
DO $$
DECLARE
    existing text;
    cutoff   timestamptz;
    base     timestamptz;
    this_yr  integer;
BEGIN
    PERFORM set_config('lock_timeout', '5s', true);

    -- Served by idx_audit_log_created: no table scan.
    SELECT greatest(now(), max(created_at)) INTO base FROM audit_log;
    this_yr := extract(year FROM base AT TIME ZONE 'UTC');

    SELECT pg_get_constraintdef(oid) INTO existing
    FROM pg_constraint
    WHERE conrelid = 'audit_log'::regclass AND conname = 'audit_log_created_at_cutoff';

    IF existing IS NOT NULL THEN
        cutoff := substring(existing from '''([^'']+)''::timestamp with time zone')::timestamptz;
        IF cutoff >= base + interval '7 days' THEN
            RETURN;
        END IF;
        ALTER TABLE audit_log DROP CONSTRAINT audit_log_created_at_cutoff;
    END IF;

    cutoff := make_timestamptz(this_yr + 1, 1, 1, 0, 0, 0, 'UTC');
    IF cutoff < base + interval '7 days' THEN
        cutoff := make_timestamptz(this_yr + 2, 1, 1, 0, 0, 0, 'UTC');
    END IF;

    EXECUTE format(
        'ALTER TABLE audit_log ADD CONSTRAINT audit_log_created_at_cutoff CHECK (created_at < %L::timestamptz) NOT VALID',
        to_char(cutoff AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"+00"'));
END;
$$;
-- +goose StatementEnd

-- Scan the existing rows once. Validating an already valid constraint is a no-op.
ALTER TABLE audit_log VALIDATE CONSTRAINT audit_log_created_at_cutoff;

-- +goose Down
ALTER TABLE audit_log DROP CONSTRAINT IF EXISTS audit_log_created_at_cutoff;
DROP INDEX CONCURRENTLY IF EXISTS idx_audit_log_id_created;
