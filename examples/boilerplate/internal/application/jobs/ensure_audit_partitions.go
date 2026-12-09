package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
)

// AuditPartitionYearsAhead is how many years past the current one the job
// provisions. audit_log has no DEFAULT partition, so an INSERT for a year
// without a partition fails (and rolls back the business write that audited
// it); two years of margin means a stopped worker has to stay down for a long
// time before that can happen.
const AuditPartitionYearsAhead = 2

// AuditPartitionEnsurer creates the yearly audit_log partitions. It is
// satisfied by *audit/postgres.Repository.
type AuditPartitionEnsurer interface {
	EnsurePartitions(ctx context.Context, yearsAhead int) error
}

// EnsureAuditPartitionsArgs is the periodic job that keeps the audit_log
// partitions provisioned ahead of time.
type EnsureAuditPartitionsArgs struct{}

func (EnsureAuditPartitionsArgs) Kind() string { return "audit_ensure_partitions" }

// EnsureAuditPartitionsWorker runs EnsurePartitions. The call is idempotent, so
// retries and overlapping runs are harmless.
type EnsureAuditPartitionsWorker struct {
	river.WorkerDefaults[EnsureAuditPartitionsArgs]

	Partitions AuditPartitionEnsurer
}

func (w *EnsureAuditPartitionsWorker) Work(ctx context.Context, _ *river.Job[EnsureAuditPartitionsArgs]) error {
	if err := w.Partitions.EnsurePartitions(ctx, AuditPartitionYearsAhead); err != nil {
		return fmt.Errorf("ensuring audit_log partitions: %w", err)
	}
	slog.InfoContext(ctx, "audit_log partitions ensured", "years_ahead", AuditPartitionYearsAhead)
	return nil
}

// EnsureAuditPartitionsPeriodicJob returns the daily schedule for the job,
// also run when the worker starts so a fresh deploy does not wait a day.
func EnsureAuditPartitionsPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(
		river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) {
			return EnsureAuditPartitionsArgs{}, nil
		},
		&river.PeriodicJobOpts{ID: "audit_ensure_partitions", RunOnStart: true},
	)
}
