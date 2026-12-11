package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/kafeiih/vogel/logger"
)

// benchWriter is a ResponseWriter that discards the body and keeps one header
// map across iterations, so a benchmark loop measures the middleware and not
// the allocation of an httptest.ResponseRecorder. Header values set by the
// middleware are overwritten on every iteration.
type benchWriter struct{ h http.Header }

func newBenchWriter() *benchWriter { return &benchWriter{h: make(http.Header)} }

func (w *benchWriter) Header() http.Header         { return w.h }
func (w *benchWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *benchWriter) WriteHeader(int)             {}

// benchOK is the trivial downstream handler every benchmark wraps, so the
// numbers are the middleware's own cost.
var benchOK = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
})

// benchServe runs h once per iteration against one shared request and
// writer. The request is built outside the loop; its construction cost is
// excluded.
func benchServe(b *testing.B, h http.Handler, r *http.Request) {
	b.Helper()
	w := newBenchWriter()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		h.ServeHTTP(w, r)
	}
}

// BenchmarkRequestID measures the per-request ID generation: 16 bytes of
// crypto/rand, hex encoding, three context values, the client-ID sanitizer
// and the response header. It is hot because it runs on every request, first
// in the chain.
func BenchmarkRequestID(b *testing.B) {
	b.Run("no_client_id", func(b *testing.B) {
		benchServe(b, RequestID(benchOK), httptest.NewRequest(http.MethodGet, "/items", nil))
	})
	b.Run("with_client_id", func(b *testing.B) {
		r := httptest.NewRequest(http.MethodGet, "/items", nil)
		r.Header.Set(RequestIDHeader, "client-supplied-id-0123456789")
		benchServe(b, RequestID(benchOK), r)
	})
}

// BenchmarkRequestContext measures the reqctx writer: request ID read, user
// slot, host:port split and RequestInfo. It is hot because it runs on every
// request and allocates the context chain every later reader walks.
func BenchmarkRequestContext(b *testing.B) {
	r := httptest.NewRequest(http.MethodGet, "/items", nil)
	r.RemoteAddr = "198.51.100.10:44321"
	r.Header.Set("User-Agent", "bench-agent/1.0")
	benchServe(b, RequestContext(benchOK), r)
}

// BenchmarkStructuredLogger measures the access-log middleware writing one
// JSON line per request to io.Discard through logger.New: response wrapper,
// timing, attribute assembly and slog handling with redaction. It is hot
// because it runs on every request, last in the chain.
func BenchmarkStructuredLogger(b *testing.B) {
	log := logger.New("production", io.Discard).Logger
	b.Run("default", func(b *testing.B) {
		r := httptest.NewRequest(http.MethodGet, "/items", nil)
		r.RemoteAddr = "198.51.100.10:44321"
		benchServe(b, StructuredLogger(log)(benchOK), r)
	})
	b.Run("truncated_addr_no_user_agent", func(b *testing.B) {
		r := httptest.NewRequest(http.MethodGet, "/items", nil)
		r.RemoteAddr = "198.51.100.10:44321"
		h := StructuredLogger(log, WithRemoteAddr(RemoteAddrTruncated), WithoutUserAgent())(benchOK)
		benchServe(b, h, r)
	})
}

// BenchmarkSecurityHeaders measures setting the eleven fixed security headers
// on the response. It is hot because it runs on every response.
func BenchmarkSecurityHeaders(b *testing.B) {
	benchServe(b, SecurityHeaders(benchOK), httptest.NewRequest(http.MethodGet, "/items", nil))
}

// BenchmarkRealIP measures client-address resolution behind trusted proxies:
// peer parse, prefix match and a two-entry X-Forwarded-For walk. It is hot
// because it runs on every request when proxies are configured. The request's
// RemoteAddr is restored each iteration because the middleware rewrites it.
func BenchmarkRealIP(b *testing.B) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	h := RealIP(trusted...)(benchOK)
	cases := []struct {
		name, peer, xff string
	}{
		{"trusted_peer_xff", "10.0.0.1:5000", "203.0.113.7, 10.0.0.2"},
		{"untrusted_peer", "198.51.100.10:5000", "203.0.113.7"},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			r := httptest.NewRequest(http.MethodGet, "/items", nil)
			r.Header.Set("X-Forwarded-For", c.xff)
			w := newBenchWriter()
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				r.RemoteAddr = c.peer
				h.ServeHTTP(w, r)
			}
		})
	}
}

// BenchmarkRecovery measures the recover wrapper. no_panic is the cost every
// request pays (a deferred recover); panic is the failure path: stack
// capture, error log and the 500 JSON body.
func BenchmarkRecovery(b *testing.B) {
	log := logger.New("production", io.Discard).Logger
	b.Run("no_panic", func(b *testing.B) {
		benchServe(b, Recovery(log)(benchOK), httptest.NewRequest(http.MethodGet, "/items", nil))
	})
	b.Run("panic", func(b *testing.B) {
		boom := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })
		benchServe(b, Recovery(log)(boom), httptest.NewRequest(http.MethodGet, "/items", nil))
	})
}

// BenchmarkFullStack measures the chain in the order docs/WIRING.md and
// examples/api recommend (RequestID, RequestContext, Recovery,
// SecurityHeaders, StructuredLogger; the metrics middleware is left out
// because it needs a Prometheus registry). It is the per-request floor of a
// vogel service before any route or handler work.
func BenchmarkFullStack(b *testing.B) {
	log := logger.New("production", io.Discard).Logger
	var h http.Handler = benchOK
	for _, mw := range []func(http.Handler) http.Handler{
		StructuredLogger(log),
		SecurityHeaders,
		Recovery(log),
		RequestContext,
		RequestID,
	} {
		h = mw(h)
	}
	r := httptest.NewRequest(http.MethodGet, "/items", nil)
	r.RemoteAddr = "198.51.100.10:44321"
	benchServe(b, h, r)
}
