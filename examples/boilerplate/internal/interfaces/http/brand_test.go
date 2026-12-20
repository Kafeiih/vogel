package http

import (
	"bytes"
	"net/http"
	"os"
	"testing"
)

func TestNewRouter_ServesTheVimKIconsWithoutAuthentication(t *testing.T) {
	router := newRouterWithConfig(t, RouterConfig{})
	for _, tt := range []struct{ path, file, contentType string }{
		{"/favicon.ico", "brand/favicon.ico", "image/x-icon"},
		{"/icon.svg", "brand/icon.svg", "image/svg+xml"},
	} {
		rec := get(router, tt.path)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want %d", tt.path, rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Content-Type"); got != tt.contentType {
			t.Errorf("GET %s Content-Type = %q, want %q", tt.path, got, tt.contentType)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=86400" {
			t.Errorf("GET %s Cache-Control = %q", tt.path, got)
		}
		want, err := os.ReadFile(tt.file)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(rec.Body.Bytes(), want) {
			t.Errorf("GET %s body differs from %s", tt.path, tt.file)
		}
	}
}
