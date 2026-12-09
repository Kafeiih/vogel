//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kafeiih/vogel/audit"
	"github.com/kafeiih/vogel/audit/migrations"
	auditpg "github.com/kafeiih/vogel/audit/postgres"
	"github.com/kafeiih/vogel/migrate"
)

// SQLSTATE values the partitioned table raises.
const (
	sqlStateNoPartition      = "23514" // check_violation: no partition of relation found for row
	sqlStateInsufficientPriv = "42501"
	sqlStateInvalidParameter = "22023"
)

func utcYear() int { return time.Now().UTC().Year() }

// insertAt inserts a minimal audit row with the given created_at and returns
// its id.
func insertAt(t *testing.T, pool *pgxpool.Pool, createdAt time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO audit_log (id, resource_type, resource_id, operation_category, actor_id, username, created_at)
		VALUES ($1, 'widget', $2, 'create', 'u-1', 'alice', $3)`,
		id, id.String(), createdAt)
	require.NoError(t, err)
	return id
}

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

func relkind(t *testing.T, pool *pgxpool.Pool, name string) string {
	t.Helper()
	var k string
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT relkind::text FROM pg_class WHERE oid = $1::regclass`, name).Scan(&k))
	return k
}

func partitionNames(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT c.relname FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
		WHERE i.inhparent = 'audit_log'::regclass ORDER BY c.relname`)
	require.NoError(t, err)
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		require.NoError(t, rows.Scan(&n))
		names = append(names, n)
	}
	require.NoError(t, rows.Err())
	return names
}

// queryStrings runs a single-column text query and returns the values.
func queryStrings(t *testing.T, pool *pgxpool.Pool, query string, args ...any) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), query, args...)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		out = append(out, s)
	}
	require.NoError(t, rows.Err())
	return out
}

// privileges lists "grantee:privilege:grantable" for every non-owner ACL entry
// of the table, sorted.
func privileges(t *testing.T, pool *pgxpool.Pool, table string) []string {
	t.Helper()
	return queryStrings(t, pool, `
		SELECT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE pg_get_userbyid(a.grantee) END
		       || ':' || a.privilege_type || ':' || a.is_grantable
		FROM pg_class c, LATERAL aclexplode(c.relacl) a
		WHERE c.oid = $1::regclass AND a.grantee <> c.relowner
		ORDER BY 1`, table)
}

func triggerNames(t *testing.T, pool *pgxpool.Pool, table string) []string {
	t.Helper()
	return queryStrings(t, pool, `
		SELECT tgname FROM pg_trigger WHERE tgrelid = $1::regclass AND NOT tgisinternal ORDER BY 1`, table)
}

func pgErrorCode(t *testing.T, err error) string {
	t.Helper()
	require.Error(t, err)
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr), "expected a *pgconn.PgError, got %T: %v", err, err)
	return pgErr.Code
}

func TestPartitioning_FreshInstall_CreatesPartitionedTableWithYearlyPartitions(t *testing.T) {
	repo, pool := newTestRepository(t)
	ctx := context.Background()

	assert.Equal(t, "p", relkind(t, pool, "audit_log"), "audit_log must be a partitioned table")

	parts := partitionNames(t, pool)
	assert.Contains(t, parts, "audit_log_legacy", "the legacy table is attached as the oldest partition")
	year := utcYear()
	assert.Contains(t, parts, fmt.Sprintf("audit_log_y%d", year+3), "partitions are provisioned through 3 years ahead")

	// A row in every provisioned year routes to a partition and is readable.
	for y := year; y <= year+3; y++ {
		id := insertAt(t, pool, time.Date(y, time.June, 15, 12, 0, 0, 0, time.UTC))
		got, err := repo.GetByID(ctx, id)
		require.NoError(t, err, "year %d", y)
		assert.Equal(t, id.String(), got.ResourceID)
	}

	require.NoError(t, repo.Create(ctx, pool, &audit.Entry{
		ID:                uuid.New(),
		ResourceType:      "widget",
		ResourceID:        "w-1",
		OperationCategory: string(audit.ActionCreate),
		Status:            string(audit.StatusSuccess),
		Source:            string(audit.SourceHTTP),
		CreatedAt:         time.Now().UTC(),
	}))
	entries, total, err := repo.List(ctx, audit.Filters{Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	assert.Len(t, entries, 5)
}

func TestPartitioning_ExistingData_IsAttachedWithoutRewritingAndKeepsGrants(t *testing.T) {
	connStr := startTestPostgres(t)
	ctx := context.Background()
	opts := appendOnlyMigrateOptions()

	// An existing consumer at 002 with real history and a narrowed runtime role.
	require.NoError(t, migrate.UpTo(ctx, connStr, migrations.FS(), 2, opts))
	pool := newAppendOnlyPool(t, connStr)
	old := insertAt(t, pool, time.Date(2019, time.March, 1, 10, 0, 0, 0, time.UTC))
	recent := insertAt(t, pool, time.Now().UTC())
	for _, stmt := range []string{
		`CREATE ROLE app_rt`,
		`CREATE ROLE app_ro`,
		`GRANT SELECT, INSERT ON audit_log TO app_rt`,
		`GRANT SELECT ON audit_log TO app_ro WITH GRANT OPTION`,
	} {
		_, err := pool.Exec(ctx, stmt)
		require.NoError(t, err, stmt)
	}
	grantsBefore := privileges(t, pool, "audit_log")
	require.NotEmpty(t, grantsBefore)

	// 003 prepares; snapshot the physical identity of the table and its
	// indexes, then 004 converts.
	require.NoError(t, migrate.UpTo(ctx, connStr, migrations.FS(), 3, opts))
	const identity = `
		SELECT c.oid::text || '/' || c.relfilenode::text FROM pg_class c WHERE c.oid = 'audit_log'::regclass
		UNION ALL
		SELECT 'idx ' || i.indexrelid::text || '/' || c.relfilenode::text
		FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
		WHERE i.indrelid = 'audit_log'::regclass AND c.relname <> 'audit_log_pkey'
		ORDER BY 1`
	// The old primary key (id) is the one index that goes away: the unique
	// index built by 003 takes its place, so it is excluded from the snapshot.
	before := queryStrings(t, pool, identity)
	require.NoError(t, migrate.Up(ctx, connStr, migrations.FS(), opts))

	after := queryStrings(t, pool, `
		SELECT c.oid::text || '/' || c.relfilenode::text FROM pg_class c WHERE c.oid = 'audit_log_legacy'::regclass
		UNION ALL
		SELECT 'idx ' || i.indexrelid::text || '/' || c.relfilenode::text
		FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid WHERE i.indrelid = 'audit_log_legacy'::regclass
		ORDER BY 1`)
	assert.Equal(t, before, after,
		"attach must be metadata-only: same table OID and relfilenode, and no index built or rewritten on the legacy partition")

	repo := auditpg.NewRepository(pool)
	for _, id := range []uuid.UUID{old, recent} {
		_, err := repo.GetByID(ctx, id)
		require.NoError(t, err, "row %s must be readable through the partitioned parent", id)
	}
	assert.Equal(t, 2, count(t, pool, `SELECT count(*) FROM audit_log`))
	assert.Equal(t, grantsBefore, privileges(t, pool, "audit_log"), "every privilege is copied to the new parent")

	// The runtime role keeps working: INSERT and SELECT, but not UPDATE.
	conn, err := pool.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	_, err = conn.Exec(ctx, `SET ROLE app_rt`)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `
		INSERT INTO audit_log (id, resource_type, resource_id, operation_category, actor_id, username)
		VALUES ($1, 'widget', 'w-rt', 'create', 'u-1', 'alice')`, uuid.New())
	require.NoError(t, err, "the runtime role must still be able to INSERT through the parent")
	var n int
	require.NoError(t, conn.QueryRow(ctx, `SELECT count(*) FROM audit_log`).Scan(&n))
	assert.Equal(t, 3, n)
	_, err = conn.Exec(ctx, `UPDATE audit_log SET username = 'x'`)
	assert.Equal(t, sqlStateInsufficientPriv, pgErrorCode(t, err))
}

func TestPartitioning_AppendOnlyHoldsOnLegacyAndYearlyPartitions(t *testing.T) {
	_, pool := newTestRepository(t)
	ctx := context.Background()

	year := utcYear()
	legacyRow := insertAt(t, pool, time.Date(2019, time.March, 1, 10, 0, 0, 0, time.UTC))
	yearlyRow := insertAt(t, pool, time.Date(year+3, time.June, 1, 10, 0, 0, 0, time.UTC))
	require.Equal(t, 1, count(t, pool, `SELECT count(*) FROM audit_log_legacy WHERE id = $1`, legacyRow))
	require.Equal(t, 1, count(t, pool, fmt.Sprintf(`SELECT count(*) FROM audit_log_y%d WHERE id = $1`, year+3), yearlyRow))

	for name, id := range map[string]uuid.UUID{"legacy": legacyRow, "yearly": yearlyRow} {
		t.Run("UPDATE "+name, func(t *testing.T) {
			_, err := pool.Exec(ctx, `UPDATE audit_log SET username = 'mallory' WHERE id = $1`, id)
			requireAppendOnlyRejection(t, err, "UPDATE")
		})
		t.Run("DELETE "+name, func(t *testing.T) {
			_, err := pool.Exec(ctx, `DELETE FROM audit_log WHERE id = $1`, id)
			requireAppendOnlyRejection(t, err, "DELETE")
		})
	}
	for _, table := range []string{"audit_log", "audit_log_legacy", fmt.Sprintf("audit_log_y%d", year+3)} {
		t.Run("TRUNCATE "+table, func(t *testing.T) {
			_, err := pool.Exec(ctx, `TRUNCATE `+table)
			requireAppendOnlyRejection(t, err, "TRUNCATE")
		})
	}
	assert.Equal(t, 2, count(t, pool, `SELECT count(*) FROM audit_log`), "rejected mutations leave every row in place")
}

func TestPartitioning_MissingYear_FailsUntilEnsurePartitionsCreatesIt(t *testing.T) {
	repo, pool := newTestRepository(t)
	ctx := context.Background()

	far := time.Date(utcYear()+5, time.June, 1, 0, 0, 0, 0, time.UTC)
	_, err := pool.Exec(ctx, `
		INSERT INTO audit_log (id, resource_type, resource_id, operation_category, actor_id, username, created_at)
		VALUES ($1, 'widget', 'w', 'create', 'u-1', 'alice', $2)`, uuid.New(), far)
	assert.Equal(t, sqlStateNoPartition, pgErrorCode(t, err), "there is no DEFAULT partition to absorb the row")

	require.NoError(t, repo.EnsurePartitions(ctx, 5))
	insertAt(t, pool, far)

	before := partitionNames(t, pool)
	require.NoError(t, repo.EnsurePartitions(ctx, 5), "EnsurePartitions is idempotent")
	assert.Equal(t, before, partitionNames(t, pool))

	assert.Equal(t, sqlStateInvalidParameter, pgErrorCode(t, repo.EnsurePartitions(ctx, 11)))
	assert.Equal(t, sqlStateInvalidParameter, pgErrorCode(t, repo.EnsurePartitions(ctx, -1)))
}

func TestPartitioning_DetachExpired_DetachesOnlyPartitionsOlderThanRetention(t *testing.T) {
	repo, pool := newTestRepository(t)
	ctx := context.Background()

	// Rebuild an old-data layout by hand (as the owner): the legacy table
	// ends in 2019, followed by yearly partitions for 2019, 2020 and 2021.
	for _, stmt := range []string{
		`ALTER TABLE audit_log DETACH PARTITION audit_log_legacy`,
		`ALTER TABLE audit_log_legacy DROP CONSTRAINT audit_log_created_at_cutoff`,
		`ALTER TABLE audit_log ATTACH PARTITION audit_log_legacy FOR VALUES FROM (MINVALUE) TO ('2019-01-01 00:00:00+00')`,
		`CREATE TABLE audit_log_y2019 PARTITION OF audit_log FOR VALUES FROM ('2019-01-01 00:00:00+00') TO ('2020-01-01 00:00:00+00')`,
		`CREATE TABLE audit_log_y2020 PARTITION OF audit_log FOR VALUES FROM ('2020-01-01 00:00:00+00') TO ('2021-01-01 00:00:00+00')`,
		`CREATE TABLE audit_log_y2021 PARTITION OF audit_log FOR VALUES FROM ('2021-01-01 00:00:00+00') TO ('2022-01-01 00:00:00+00')`,
	} {
		_, err := pool.Exec(ctx, stmt)
		require.NoError(t, err, stmt)
	}
	// Manually created partitions need the per-table TRUNCATE guard that
	// vogel_audit_log_ensure_partitions adds to the ones it creates.
	for _, table := range []string{"audit_log_y2019", "audit_log_y2020", "audit_log_y2021"} {
		_, err := pool.Exec(ctx, `CREATE TRIGGER vogel_audit_log_no_truncate BEFORE TRUNCATE ON `+table+
			` FOR EACH STATEMENT EXECUTE FUNCTION vogel_audit_log_reject_mutation()`)
		require.NoError(t, err)
	}
	insertAt(t, pool, time.Date(2018, time.May, 1, 0, 0, 0, 0, time.UTC))
	insertAt(t, pool, time.Date(2019, time.May, 1, 0, 0, 0, 0, time.UTC))
	insertAt(t, pool, time.Date(2020, time.May, 1, 0, 0, 0, 0, time.UTC))
	insertAt(t, pool, time.Date(2021, time.May, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, repo.EnsurePartitions(ctx, 3), "the current year has no partition once legacy ends in 2019")
	insertAt(t, pool, time.Now().UTC())

	// A retention that expires everything that ended before mid-2021.
	retention := time.Since(time.Date(2021, time.June, 1, 0, 0, 0, 0, time.UTC))
	detached, err := repo.DetachExpired(ctx, retention)
	require.NoError(t, err)
	assert.Equal(t, []string{"audit_log_legacy", "audit_log_y2019", "audit_log_y2020"}, detached)

	parts := partitionNames(t, pool)
	assert.Contains(t, parts, "audit_log_y2021", "a partition inside the retention period is kept")
	for _, gone := range detached {
		assert.NotContains(t, parts, gone)
		assert.Equal(t, "r", relkind(t, pool, gone), "%s still exists as a plain table", gone)
		assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM `+gone), "%s keeps its row", gone)
		_, err := pool.Exec(ctx, `UPDATE `+gone+` SET username = 'mallory'`)
		requireAppendOnlyRejection(t, err, "UPDATE")
		_, err = pool.Exec(ctx, `TRUNCATE `+gone)
		requireAppendOnlyRejection(t, err, "TRUNCATE")
	}
	assert.Equal(t, 2, count(t, pool, `SELECT count(*) FROM audit_log`), "detached rows disappear from the parent")

	again, err := repo.DetachExpired(ctx, retention)
	require.NoError(t, err)
	assert.Empty(t, again, "nothing left to detach")

	_, err = repo.DetachExpired(ctx, -time.Hour)
	require.Error(t, err)
}

func TestPartitioning_Down_RestoresPlainTableWithAllRows(t *testing.T) {
	connStr := startTestPostgres(t)
	ctx := context.Background()
	opts := appendOnlyMigrateOptions()

	require.NoError(t, migrate.UpTo(ctx, connStr, migrations.FS(), 2, opts))
	pool := newAppendOnlyPool(t, connStr)
	_, err := pool.Exec(ctx, `CREATE ROLE app_rt`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `GRANT SELECT, INSERT ON audit_log TO app_rt`)
	require.NoError(t, err)
	insertAt(t, pool, time.Date(2019, time.March, 1, 10, 0, 0, 0, time.UTC))
	indexesBefore := queryStrings(t, pool, `SELECT indexname || ' ' || indexdef FROM pg_indexes WHERE tablename = 'audit_log' ORDER BY 1`)
	triggersBefore := triggerNames(t, pool, "audit_log")
	grantsBefore := privileges(t, pool, "audit_log")

	require.NoError(t, migrate.Up(ctx, connStr, migrations.FS(), opts))
	yearlyRow := insertAt(t, pool, time.Date(utcYear()+3, time.June, 1, 0, 0, 0, 0, time.UTC))
	insertAt(t, pool, time.Now().UTC())
	require.Equal(t, "p", relkind(t, pool, "audit_log"))

	// Down 004 then Down 003 returns to version 2.
	require.NoError(t, migrate.Down(ctx, connStr, migrations.FS(), opts))
	require.NoError(t, migrate.Down(ctx, connStr, migrations.FS(), opts))

	assert.Equal(t, "r", relkind(t, pool, "audit_log"), "audit_log is a plain table again")
	assert.Equal(t, 3, count(t, pool, `SELECT count(*) FROM audit_log`), "every row survives, including the one from a yearly partition")
	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM audit_log WHERE id = $1`, yearlyRow))
	assert.Zero(t, count(t, pool, `SELECT count(*) FROM pg_class WHERE relname = 'audit_log_legacy' OR relname LIKE 'audit_log_y%'`),
		"no partition tables are left behind")
	assert.Zero(t, count(t, pool, `SELECT count(*) FROM pg_proc WHERE proname LIKE 'vogel_audit_log_%_partitions' OR proname = 'vogel_audit_log_detach_expired'`))
	assert.Equal(t, indexesBefore, queryStrings(t, pool, `SELECT indexname || ' ' || indexdef FROM pg_indexes WHERE tablename = 'audit_log' ORDER BY 1`),
		"original indexes restored")
	assert.Equal(t, triggersBefore, triggerNames(t, pool, "audit_log"))
	assert.Equal(t, grantsBefore, privileges(t, pool, "audit_log"))

	_, err = pool.Exec(ctx, `UPDATE audit_log SET username = 'mallory'`)
	requireAppendOnlyRejection(t, err, "UPDATE")
	_, err = pool.Exec(ctx, `TRUNCATE audit_log`)
	requireAppendOnlyRejection(t, err, "TRUNCATE")

	// Up again converts the restored table once more.
	require.NoError(t, migrate.Up(ctx, connStr, migrations.FS(), opts))
	assert.Equal(t, "p", relkind(t, pool, "audit_log"))
	assert.Equal(t, 3, count(t, pool, `SELECT count(*) FROM audit_log`))
}

func TestPartitioning_003_IsSafeToRerunAfterPartialFailure(t *testing.T) {
	tests := []struct {
		name   string
		damage []string
	}{
		{
			name: "invalid index left by a failed concurrent build",
			damage: []string{
				`UPDATE pg_index SET indisvalid = false WHERE indexrelid = 'idx_audit_log_id_created'::regclass`,
			},
		},
		{
			name: "constraint present but not validated",
			damage: []string{
				`ALTER TABLE audit_log DROP CONSTRAINT audit_log_created_at_cutoff`,
				`ALTER TABLE audit_log ADD CONSTRAINT audit_log_created_at_cutoff CHECK (created_at < now() + interval '200 days') NOT VALID`,
			},
		},
		{
			name: "constraint whose cutoff is already too close",
			damage: []string{
				`ALTER TABLE audit_log DROP CONSTRAINT audit_log_created_at_cutoff`,
				`ALTER TABLE audit_log ADD CONSTRAINT audit_log_created_at_cutoff CHECK (created_at < now() + interval '1 day')`,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			connStr := startTestPostgres(t)
			ctx := context.Background()
			opts := appendOnlyMigrateOptions()

			require.NoError(t, migrate.UpTo(ctx, connStr, migrations.FS(), 3, opts))
			pool := newAppendOnlyPool(t, connStr)
			insertAt(t, pool, time.Date(2019, time.March, 1, 10, 0, 0, 0, time.UTC))

			// Simulate 003 having failed part-way: its leftovers are in place and
			// goose never recorded the version.
			for _, stmt := range tt.damage {
				_, err := pool.Exec(ctx, stmt)
				require.NoError(t, err, stmt)
			}
			_, err := pool.Exec(ctx, `DELETE FROM `+migrations.DefaultTableName+` WHERE version_id = 3`)
			require.NoError(t, err)

			require.NoError(t, migrate.Up(ctx, connStr, migrations.FS(), opts), "re-running 003 and 004 must succeed")
			assert.Equal(t, "p", relkind(t, pool, "audit_log"))
			assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM audit_log`))
			assert.Zero(t, count(t, pool, `SELECT count(*) FROM pg_index WHERE NOT indisvalid AND indrelid = 'audit_log_legacy'::regclass`))
		})
	}
}

// ensure_partitions must decide which years are covered from the catalog: the
// text of an "overlap" error follows the server's lc_messages, and matching on
// it made the function (and migration 004) fail on a Spanish server.
func TestPartitioning_EnsurePartitions_DoesNotDependOnErrorMessages(t *testing.T) {
	repo, pool := newTestRepository(t)
	ctx := context.Background()

	var def string
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT pg_get_functiondef('vogel_audit_log_ensure_partitions(integer)'::regprocedure)`).Scan(&def))
	assert.NotContains(t, def, "SQLERRM")

	// The legacy partition covers the current year until its cutoff, so this
	// call must skip those years without trying (and failing) to create them.
	require.NoError(t, repo.EnsurePartitions(ctx, 4))
}

// Creating a partition takes ACCESS EXCLUSIVE on audit_log. With a transaction
// holding a lock on the table, ensure_partitions must give up after its
// lock_timeout instead of queueing every audit write behind it indefinitely.
func TestPartitioning_EnsurePartitions_GivesUpWhenTheTableIsBusy(t *testing.T) {
	repo, pool := newTestRepository(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	_, err = tx.Exec(ctx, `
		INSERT INTO audit_log (id, resource_type, resource_id, operation_category, actor_id, username)
		VALUES ($1, 'widget', 'w', 'create', 'u-1', 'alice')`, uuid.New())
	require.NoError(t, err)

	callCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	start := time.Now()
	err = repo.EnsurePartitions(callCtx, 8) // years beyond the 3 the migration provisioned
	assert.Equal(t, "55P03", pgErrorCode(t, err), "lock_not_available, not a context deadline")
	assert.Less(t, time.Since(start), 10*time.Second)
}

// Default privileges of the owner can grant DML on every new table. A partition
// created later by ensure_partitions must still be limited to SELECT and INSERT
// for everyone but the owner.
func TestPartitioning_EnsurePartitions_NarrowsPrivilegesOnNewPartitions(t *testing.T) {
	repo, pool := newTestRepository(t)
	ctx := context.Background()

	for _, stmt := range []string{
		`CREATE ROLE app_dp`,
		`ALTER DEFAULT PRIVILEGES GRANT ALL ON TABLES TO app_dp`,
	} {
		_, err := pool.Exec(ctx, stmt)
		require.NoError(t, err)
	}
	require.NoError(t, repo.EnsurePartitions(ctx, 6))

	part := fmt.Sprintf("audit_log_y%d", utcYear()+6)
	for priv, want := range map[string]bool{
		"SELECT": true, "INSERT": true, "UPDATE": false, "DELETE": false, "TRUNCATE": false,
	} {
		var got bool
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT has_table_privilege('app_dp', $1, $2)`, part, priv).Scan(&got))
		assert.Equal(t, want, got, "%s on %s", priv, part)
	}
}

// ensure_partitions runs as the owner (SECURITY DEFINER). A caller must not be
// able to shadow the new partition with a temporary table of the same name and
// so divert the privilege narrowing and the TRUNCATE trigger away from the real
// partition: pg_temp has to be searched last, and lookups must target the
// partition that was actually created.
func TestPartitioning_EnsurePartitions_CannotBeDivertedByATempTable(t *testing.T) {
	_, pool := newTestRepository(t)
	ctx := context.Background()

	year := utcYear() + 7
	part := fmt.Sprintf("audit_log_y%d", year)
	for _, stmt := range []string{
		`CREATE ROLE app_tmp`,
		`ALTER DEFAULT PRIVILEGES GRANT ALL ON TABLES TO app_tmp`,
		`GRANT EXECUTE ON FUNCTION vogel_audit_log_ensure_partitions(integer) TO app_tmp`,
	} {
		_, err := pool.Exec(ctx, stmt)
		require.NoError(t, err)
	}

	conn, err := pool.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	for _, stmt := range []string{
		`SET ROLE app_tmp`,
		fmt.Sprintf(`CREATE TEMP TABLE %s (x int)`, part),
		`SELECT vogel_audit_log_ensure_partitions(7)`,
		`RESET ROLE`,
		fmt.Sprintf(`DROP TABLE pg_temp.%s`, part),
	} {
		_, err := conn.Exec(ctx, stmt)
		require.NoError(t, err, stmt)
	}

	real := "public." + part
	for priv, want := range map[string]bool{"INSERT": true, "UPDATE": false, "DELETE": false, "TRUNCATE": false} {
		var got bool
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT has_table_privilege('app_tmp', $1, $2)`, real, priv).Scan(&got))
		assert.Equal(t, want, got, "%s on %s", priv, real)
	}
	assert.Contains(t, triggerNames(t, pool, real), "vogel_audit_log_no_truncate")
}
