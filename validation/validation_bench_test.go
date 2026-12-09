package validation_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kafeiih/vogel/validation"
)

type benchAddress struct {
	City string `json:"city" validate:"required"`
	Zip  string `json:"zip" validate:"required,len=5"`
}

type benchUser struct {
	Name    string       `json:"name" validate:"required,min=2,max=50"`
	Email   string       `json:"email" validate:"required,email"`
	Age     int          `json:"age" validate:"gte=18,lte=120"`
	Address benchAddress `json:"address"`
}

// benchWriter discards the body and keeps one header map across iterations.
type benchWriter struct{ h http.Header }

func (w *benchWriter) Header() http.Header         { return w.h }
func (w *benchWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *benchWriter) WriteHeader(int)             {}

var (
	benchValid   = benchUser{Name: "Ada Lovelace", Email: "ada@example.com", Age: 36, Address: benchAddress{City: "London", Zip: "12345"}}
	benchInvalid = benchUser{Name: "A", Email: "not-an-email", Age: 7, Address: benchAddress{Zip: "1"}}
)

// BenchmarkValidatorStruct measures Struct on a valid and an invalid nested
// struct. The valid case is the cost every accepted payload pays; the invalid
// case adds JSON key mapping and message building for each failing field.
func BenchmarkValidatorStruct(b *testing.B) {
	v := validation.New()
	b.Run("valid", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := v.Struct(benchValid); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("invalid", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := v.Struct(benchInvalid); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkValidatorWrite measures Write on an invalid struct: validation
// plus the 400 validation-error response. It is hot because it is the one
// call a handler makes to reject a bad payload.
func BenchmarkValidatorWrite(b *testing.B) {
	// Write logs a validation-failure event to slog.Default(); discard it so
	// the benchmark neither prints nor measures terminal I/O.
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	b.Cleanup(func() { slog.SetDefault(prev) })

	v := validation.New()
	r := httptest.NewRequest(http.MethodPost, "/users", nil)
	w := &benchWriter{h: make(http.Header)}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if v.Write(w, r, benchInvalid) {
			b.Fatal("expected invalid")
		}
	}
}
