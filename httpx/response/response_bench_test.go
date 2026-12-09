package response_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/kafeiih/vogel/httpx/response"
)

// benchWriter discards the body and keeps one header map across iterations,
// so the loop measures the writer under test and not a ResponseRecorder.
type benchWriter struct{ h http.Header }

func (w *benchWriter) Header() http.Header         { return w.h }
func (w *benchWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *benchWriter) WriteHeader(int)             {}

type benchItem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func benchItems(n int) []benchItem {
	items := make([]benchItem, n)
	for i := range items {
		items[i] = benchItem{ID: "item-" + strconv.Itoa(i), Name: "Widget", Count: i}
	}
	return items
}

// BenchmarkJSON measures the success envelope with a small object: header
// set and one json.Encoder pass. It is hot because every successful handler
// ends here.
func BenchmarkJSON(b *testing.B) {
	w := &benchWriter{h: make(http.Header)}
	data := benchItem{ID: "item-1", Name: "Widget", Count: 3}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		response.JSON(w, http.StatusOK, data)
	}
}

// BenchmarkJSONList measures the list envelope with 10 and 100 items. It is
// hot because every list endpoint ends here and encode cost grows with the
// page size.
func BenchmarkJSONList(b *testing.B) {
	for _, n := range []int{10, 100} {
		b.Run("items="+strconv.Itoa(n), func(b *testing.B) {
			w := &benchWriter{h: make(http.Header)}
			items := benchItems(n)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				response.JSONList(w, http.StatusOK, items, n, n, 0)
			}
		})
	}
}

// BenchmarkError measures the error envelope for a request that carries a
// request ID (read through chi's RequestIDKey, the key vogel's RequestID
// middleware sets). It is hot because every failed request ends here.
func BenchmarkError(b *testing.B) {
	r := httptest.NewRequest(http.MethodGet, "/items/1", nil)
	r = r.WithContext(context.WithValue(r.Context(), chimw.RequestIDKey, "0123456789abcdef0123456789abcdef"))
	w := &benchWriter{h: make(http.Header)}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		response.Error(w, r, http.StatusNotFound, response.CodeNotFound, "Item not found")
	}
}

// BenchmarkValidationError measures the 400 validation envelope with three
// field errors. It is hot because every rejected payload ends here and the
// field map is encoded in full.
func BenchmarkValidationError(b *testing.B) {
	r := httptest.NewRequest(http.MethodPost, "/items", nil)
	r = r.WithContext(context.WithValue(r.Context(), chimw.RequestIDKey, "0123456789abcdef0123456789abcdef"))
	fields := map[string]string{
		"name":  "name is required",
		"email": "email must be a valid email",
		"age":   "age must be at least 18",
	}
	w := &benchWriter{h: make(http.Header)}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		response.ValidationError(w, r, fields)
	}
}
