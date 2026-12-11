package idempotency_test

import (
	"bytes"
	"testing"

	"github.com/kafeiih/vogel/idempotency"
)

// BenchmarkFingerprint measures idempotency.Fingerprint: a SHA-256 over
// length-prefixed parts. The HTTP middleware runs it on every request that
// carries an Idempotency-Key, over the method, path, query and body, so the
// "small" case is a typical JSON call and "4KiB" a larger body.
func BenchmarkFingerprint(b *testing.B) {
	method, path, query := []byte("POST"), []byte("/payments"), []byte("a=1")
	for _, tc := range []struct {
		name string
		body []byte
	}{
		{"small", []byte(`{"amount":1000,"currency":"CLP"}`)},
		{"4KiB", bytes.Repeat([]byte("x"), 4096)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = idempotency.Fingerprint(method, path, query, tc.body)
			}
		})
	}
}
