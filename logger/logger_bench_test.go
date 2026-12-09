package logger

import (
	"context"
	"io"
	"testing"

	"github.com/kafeiih/vogel/reqctx"
)

// benchContext carries a request ID and an authenticated user ID, as a
// request does after RequestID, RequestContext and Authenticate ran.
func benchContext() context.Context {
	ctx := reqctx.WithRequestID(context.Background(), "0123456789abcdef0123456789abcdef")
	ctx = reqctx.WithUserSlot(ctx)
	reqctx.SetUserID(ctx, "user-42")
	return ctx
}

// BenchmarkLoggerWithContext measures binding a request's reqctx values to a
// logger: WithContext(ctx) and one Info line written as JSON to io.Discard.
// It is hot because handlers and the audit path do it per request, and the
// redaction ReplaceAttr runs on every attribute of every line. Cases vary the
// attributes: plain fields, a "password" attribute that is redacted, and a
// custom redacted-key list.
func BenchmarkLoggerWithContext(b *testing.B) {
	ctx := benchContext()
	cases := []struct {
		name string
		l    *Logger
		args []any
	}{
		{"plain_attrs", New("production", io.Discard), []any{"order_id", "o-1", "items", 3}},
		{"password_redacted", New("production", io.Discard), []any{"order_id", "o-1", "password", "hunter2"}},
		{"extra_redacted_keys", New("production", io.Discard, WithRedactedKeys("card_number", "ssn")), []any{"order_id", "o-1", "card_number", "4111111111111111"}},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				c.l.WithContext(ctx).Info("order placed", c.args...)
			}
		})
	}
}
