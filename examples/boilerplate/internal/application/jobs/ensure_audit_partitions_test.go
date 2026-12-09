package jobs

import (
	"context"
	"errors"
	"testing"

	"github.com/riverqueue/river"
)

type fakeEnsurer struct {
	calls     int
	yearsSeen int
	err       error
}

func (f *fakeEnsurer) EnsurePartitions(_ context.Context, yearsAhead int) error {
	f.calls++
	f.yearsSeen = yearsAhead
	return f.err
}

func TestEnsureAuditPartitionsArgs_Kind(t *testing.T) {
	if got := (EnsureAuditPartitionsArgs{}).Kind(); got != "audit_ensure_partitions" {
		t.Errorf("Kind(): got %q, want %q", got, "audit_ensure_partitions")
	}
}

func TestEnsureAuditPartitionsWorker_Work(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name    string
		err     error
		wantErr error
	}{
		{name: "success"},
		{name: "repository error is returned wrapped so River retries", err: boom, wantErr: boom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeEnsurer{err: tt.err}
			w := &EnsureAuditPartitionsWorker{Partitions: f}

			err := w.Work(context.Background(), &river.Job[EnsureAuditPartitionsArgs]{})

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Work() error = %v, want %v", err, tt.wantErr)
			}
			if f.calls != 1 || f.yearsSeen != AuditPartitionYearsAhead {
				t.Errorf("EnsurePartitions calls = %d (years %d), want 1 call with %d years", f.calls, f.yearsSeen, AuditPartitionYearsAhead)
			}
		})
	}
}

func TestEnsureAuditPartitionsPeriodicJob_ReturnsAFreshJob(t *testing.T) {
	// River rejects duplicate periodic job IDs, so each call must build its own
	// job; the schedule (daily, RunOnStart) is not observable from outside river.
	a, b := EnsureAuditPartitionsPeriodicJob(), EnsureAuditPartitionsPeriodicJob()
	if a == nil || b == nil || a == b {
		t.Fatalf("EnsureAuditPartitionsPeriodicJob() = %v, %v; want two distinct non-nil jobs", a, b)
	}
}
