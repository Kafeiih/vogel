-- Branch lineage: workflow_scope.split_token is the token the split consumed
-- to open the scope (workflow.Scope.SplitToken), and join_token the token the
-- join emitted into the parent scope (workflow.Scope.JoinToken).
-- workflow.BranchLineage walks them to rebuild a branch's path through nested
-- blocks. Both are NULL on the root scope, and join_token is NULL until the
-- scope joins.
--
-- No foreign key to workflow_token: in one call the engine inserts a scope
-- before the tokens it names (a join writes its scope, then the token it
-- emitted), and the history in workflow_event already names both.
--
-- Backfill: the history already holds both values. A "split" event names the
-- consumed token (token_id) and the scope it opened (detail.scope); a
-- "joined" event names the emitted token (token_id) and the scope that joined
-- (scope_id). Both kinds always carry token_id: migration 008 added the
-- column together with splits and joins. Only NULL columns are filled, so the statements can run again
-- (docs/MIGRATION_GUIDE.md) after an older binary wrote scopes without them.
-- workflow_event is only read: the append-only triggers of 005 stay enabled.
-- The "split" statement has no index on detail->>'scope', so on a large
-- workflow_event it scans the table once inside this migration's transaction;
-- it takes no lock that blocks appends.
--
-- Deploy: run this migration before the binaries that use it, because their
-- repository reads and writes the columns. An older binary still running
-- writes scopes without them; run the backfill statements again once it is
-- gone. The event schema does not change.
--
-- Down drops the columns and their values, and the current binaries need
-- them, so they fail on every scope read until the columns are back. Applying
-- this migration again rebuilds the values from the events, which
-- workflow_event keeps (append-only).

-- +goose Up
ALTER TABLE workflow_scope
    ADD COLUMN split_token UUID NULL,
    ADD COLUMN join_token  UUID NULL;

UPDATE workflow_scope s SET split_token = e.token_id
FROM workflow_event e
WHERE e.kind = 'split' AND e.case_id = s.case_id
  AND e.detail->>'scope' = s.id::text
  AND s.split_token IS NULL AND e.token_id IS NOT NULL;

UPDATE workflow_scope s SET join_token = e.token_id
FROM workflow_event e
WHERE e.kind = 'joined' AND e.scope_id = s.id
  AND s.join_token IS NULL AND e.token_id IS NOT NULL;

-- +goose Down
ALTER TABLE workflow_scope
    DROP COLUMN split_token,
    DROP COLUMN join_token;
