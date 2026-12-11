package httpx_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kafeiih/vogel/idempotency"
	idemhttp "github.com/kafeiih/vogel/idempotency/httpx"
	"github.com/kafeiih/vogel/pgxtx"
)

// benchStore answers Reserve with a fixed token, or with replay when set, and
// keeps nothing, so the benchmark does not grow with b.N the way fakeStore's
// call log would.
type benchStore struct{ replay *idempotency.Response }

func (s benchStore) Reserve(context.Context, pgxtx.DBTX, idempotency.Request, time.Duration) (idempotency.Reservation, error) {
	return idempotency.Reservation{Token: uuid.UUID{1}, Replay: s.replay}, nil
}

func (benchStore) Complete(context.Context, pgxtx.DBTX, idempotency.Request, uuid.UUID, idempotency.Response) error {
	return nil
}

func (benchStore) Release(context.Context, pgxtx.DBTX, idempotency.Request, uuid.UUID) error {
	return nil
}

// BenchmarkMiddleware measures the idempotency middleware around a handler
// that answers 201 with a small body, against a no-op store. It is hot because
// it wraps every unsafe request: "no-key" is the pass-through, "first" reads
// and fingerprints the body, reserves the key, records the response and
// completes it, and "replay" answers from the stored response without
// running the handler. Each iteration also builds the request and recorder
// (httptest), which the numbers include.
func BenchmarkMiddleware(b *testing.B) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":1}`))
	})
	stored := &idempotency.Response{
		Status: http.StatusCreated,
		Header: map[string][]string{"Content-Type": {"application/json"}},
		Body:   []byte(`{"id":1}`),
	}
	for _, tc := range []struct {
		name  string
		store benchStore
		key   string
	}{
		{"no-key", benchStore{}, ""},
		{"first", benchStore{}, "key-0001"},
		{"replay", benchStore{replay: stored}, "key-0001"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			h := idemhttp.Middleware(idemhttp.Config{
				Store: tc.store, Logger: slog.New(slog.DiscardHandler),
			})(handler)
			b.ReportAllocs()
			for b.Loop() {
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, newRequest(`{"amount":1000}`, tc.key, "user-1"))
				if rec.Code != http.StatusCreated && tc.key != "" {
					b.Fatalf("status = %d", rec.Code)
				}
			}
		})
	}
}
