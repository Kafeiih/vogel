package action_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/kafeiih/vogel/action"
)

// benchRegistry returns a Registry with one exact effect ("notify") and
// prefixes registered as "family000:" ... "familyNNN:". HasEffect never
// touches the queue, so it is nil.
func benchRegistry(b *testing.B, prefixes int) *action.Registry {
	b.Helper()
	h := action.HandlerFunc(func(context.Context, action.Run) error { return nil })
	r := action.NewRegistry(nil)
	if err := r.Register("notify", h); err != nil {
		b.Fatal(err)
	}
	for i := range prefixes {
		if err := r.RegisterPrefix(fmt.Sprintf("family%03d:", i), h); err != nil {
			b.Fatal(err)
		}
	}
	return r
}

// BenchmarkHasEffect measures Registry.HasEffect, the lookup the workflow
// engine runs for every effect a transition names when it dispatches. An exact
// name is a map hit; a prefix hit or a miss scans every registered prefix
// (under a read lock), so the prefix cases show how the cost grows with the
// number of registered families.
func BenchmarkHasEffect(b *testing.B) {
	b.Run("exact", func(b *testing.B) {
		r := benchRegistry(b, 10)
		b.ReportAllocs()
		for b.Loop() {
			if !r.HasEffect("notify") {
				b.Fatal("exact effect not found")
			}
		}
	})
	for _, n := range []int{1, 10, 100} {
		b.Run(fmt.Sprintf("prefix/registered=%d", n), func(b *testing.B) {
			r := benchRegistry(b, n)
			name := fmt.Sprintf("family%03d:comprobante", n-1)
			b.ReportAllocs()
			for b.Loop() {
				if !r.HasEffect(name) {
					b.Fatal("prefix effect not found")
				}
			}
		})
	}
	b.Run("miss/registered=100", func(b *testing.B) {
		r := benchRegistry(b, 100)
		b.ReportAllocs()
		for b.Loop() {
			if r.HasEffect("unknown:effect") {
				b.Fatal("unexpected effect")
			}
		}
	})
}
