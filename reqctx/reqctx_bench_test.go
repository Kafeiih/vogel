package reqctx

import (
	"context"
	"testing"
)

// BenchmarkReqctx measures the context writers and readers every request
// touches: building the chain (request ID, user slot, request info) and
// reading values back through it. They are hot because RequestContext writes
// them once per request and every logger, audit entry and handler reads them.
func BenchmarkReqctx(b *testing.B) {
	b.Run("write_chain", func(b *testing.B) {
		base := context.Background()
		b.ReportAllocs()
		for b.Loop() {
			ctx := WithRequestID(base, "0123456789abcdef0123456789abcdef")
			ctx = WithUserSlot(ctx)
			ctx = WithRequestInfo(ctx, RequestInfo{IP: "198.51.100.10", UserAgent: "bench-agent/1.0"})
			SetUserID(ctx, "user-42")
		}
	})
	b.Run("read", func(b *testing.B) {
		ctx := WithRequestID(context.Background(), "0123456789abcdef0123456789abcdef")
		ctx = WithUserSlot(ctx)
		ctx = WithRequestInfo(ctx, RequestInfo{IP: "198.51.100.10", UserAgent: "bench-agent/1.0"})
		SetUserID(ctx, "user-42")
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = RequestIDFromContext(ctx)
			_ = UserIDFromContext(ctx)
			_, _ = RequestInfoFromContext(ctx)
		}
	})
}
