package request_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/kafeiih/vogel/request"
)

// benchWriter discards the body and keeps one header map across iterations.
type benchWriter struct{ h http.Header }

func (w *benchWriter) Header() http.Header         { return w.h }
func (w *benchWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *benchWriter) WriteHeader(int)             {}

// rewindBody is a request body that can be re-read: the loop resets it and
// reassigns it, so no per-iteration request or reader is allocated.
type rewindBody struct{ *bytes.Reader }

func (rewindBody) Close() error { return nil }

type benchPayload struct {
	Name  string   `json:"name"`
	Email string   `json:"email"`
	Tags  []string `json:"tags"`
}

// benchJSONBody builds a JSON object of roughly n bytes by padding the tags
// array.
func benchJSONBody(n int) []byte {
	var sb strings.Builder
	sb.WriteString(`{"name":"Ada Lovelace","email":"ada@example.com","tags":[`)
	for i := 0; sb.Len() < n-2; i++ {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(`"tag-value-0123"`)
	}
	sb.WriteString(`]}`)
	return []byte(sb.String())
}

// BenchmarkDecoderJSON measures Decoder.JSON: content-type check, body limit,
// strict decode (unknown fields rejected) and the single-value check. It is
// hot because every mutating endpoint decodes its body here. The request and
// body are built once; the body is rewound each iteration. The invalid case
// includes writing the 400 response.
func BenchmarkDecoderJSON(b *testing.B) {
	cases := []struct {
		name string
		body []byte
	}{
		{"small_100B", benchJSONBody(100)},
		{"large_4KB", benchJSONBody(4096)},
		{"invalid_json", []byte(`{"name": "Ada", "email": `)},
	}
	// The failure path logs a security event; send it to a discard handler so
	// the benchmark neither prints nor measures terminal I/O.
	d := request.New(request.WithLogger(slog.New(slog.DiscardHandler)))
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			body := rewindBody{bytes.NewReader(c.body)}
			r := httptest.NewRequest(http.MethodPost, "/items", nil)
			r.Header.Set("Content-Type", "application/json")
			w := &benchWriter{h: make(http.Header)}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				body.Reset(c.body)
				r.Body = body
				var p benchPayload
				_ = d.JSON(w, r, &p)
			}
		})
	}
}

// BenchmarkValidatorParsers measures a Validator parsing the path and query
// values a typical handler reads: UUIDParam, IntQuery and Enum, each valid
// and (for UUIDParam) invalid. It is hot because list and get endpoints run
// them on every call; a Validator is created per iteration, as handlers do.
func BenchmarkValidatorParsers(b *testing.B) {
	const validID = "0b6f3a3e-5f0c-4c52-9f0e-2b6d1d2a7c11"
	newReq := func(id string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/items/x?limit=25&status=active", nil)
		rc := chi.NewRouteContext()
		rc.URLParams.Add("id", id)
		return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc))
	}
	statuses := []string{"active", "archived", "deleted"}

	b.Run("uuid_param_valid", func(b *testing.B) {
		r := newReq(validID)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			v := request.NewValidator()
			_ = v.UUIDParam(r, "id")
		}
	})
	b.Run("uuid_param_invalid", func(b *testing.B) {
		r := newReq("not-a-uuid")
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			v := request.NewValidator()
			_ = v.UUIDParam(r, "id")
		}
	})
	b.Run("int_query", func(b *testing.B) {
		r := newReq(validID)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			v := request.NewValidator()
			_ = v.IntQuery(r, "limit", 50)
		}
	})
	b.Run("enum", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			v := request.NewValidator()
			_ = v.Enum("status", "active", statuses)
		}
	})
	b.Run("typical_list_handler", func(b *testing.B) {
		r := newReq(validID)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			v := request.NewValidator()
			_ = v.UUIDParam(r, "id")
			_ = v.IntQuery(r, "limit", 50)
			_ = v.Enum("status", r.URL.Query().Get("status"), statuses)
			if v.HasErrors() {
				b.Fatal("unexpected validation errors")
			}
		}
	})
}
