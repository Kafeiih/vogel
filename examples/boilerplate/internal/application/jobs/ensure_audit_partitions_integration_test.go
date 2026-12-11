//go:build integration

package jobs

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	auditmigrations "github.com/kafeiih/vogel/audit/migrations"
	auditpg "github.com/kafeiih/vogel/audit/postgres"
	"github.com/kafeiih/vogel/migrate"
)

// TestEnsureAuditPartitionsWorker_AsRuntimeRole runs the job through a role that
// owns nothing (like app_runtime): it works once granted EXECUTE on the ensure
// function, which is all runtime-grants.sql gives it, and it cannot detach.
func TestEnsureAuditPartitionsWorker_AsRuntimeRole(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	container, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("test_db"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := migrate.Up(ctx, dsn, auditmigrations.FS(), migrate.Options{Logger: logger, TableName: auditmigrations.DefaultTableName}); err != nil {
		t.Fatalf("audit migrations: %v", err)
	}

	owner, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("owner pool: %v", err)
	}
	t.Cleanup(owner.Close)
	for _, stmt := range []string{
		`CREATE ROLE job_runtime LOGIN PASSWORD 'rt'`,
		`GRANT SELECT, INSERT ON audit_log TO job_runtime`,
	} {
		if _, err := owner.Exec(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	// Start from a database without next year's partitions.
	next := time.Now().UTC().Year() + 2
	part := fmt.Sprintf("audit_log_y%d", next)
	if _, err := owner.Exec(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS %s`, part)); err != nil {
		t.Fatalf("drop %s: %v", part, err)
	}

	cfg := owner.Config().ConnConfig
	runtime, err := pgxpool.New(ctx, fmt.Sprintf("postgres://job_runtime:rt@%s:%d/test_db?sslmode=disable", cfg.Host, cfg.Port))
	if err != nil {
		t.Fatalf("runtime pool: %v", err)
	}
	t.Cleanup(runtime.Close)

	w := &EnsureAuditPartitionsWorker{Partitions: auditpg.NewRepository(runtime)}
	job := &river.Job[EnsureAuditPartitionsArgs]{}

	if err := w.Work(ctx, job); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("Work() without EXECUTE = %v, want permission denied", err)
	}

	if _, err := owner.Exec(ctx, `GRANT EXECUTE ON FUNCTION vogel_audit_log_ensure_partitions(integer) TO job_runtime`); err != nil {
		t.Fatalf("grant execute: %v", err)
	}
	for i := 0; i < 2; i++ { // twice: the job is idempotent
		if err := w.Work(ctx, job); err != nil {
			t.Fatalf("Work() run %d: %v", i+1, err)
		}
	}
	var exists bool
	if err := owner.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, part).Scan(&exists); err != nil || !exists {
		t.Fatalf("partition %s exists = %t (err %v), want true", part, exists, err)
	}

	if _, err := runtime.Exec(ctx, `SELECT vogel_audit_log_detach_expired('0 seconds')`); err == nil {
		t.Error("runtime role could run vogel_audit_log_detach_expired, want permission denied")
	}
}
