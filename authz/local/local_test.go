package local_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/kafeiih/vogel/auth"
	"github.com/kafeiih/vogel/authz"
	"github.com/kafeiih/vogel/authz/local"
	vmw "github.com/kafeiih/vogel/httpx/middleware"
)

const validPolicy = `
version: 1
roles:
  admin:
    "audit:entry": [list, view]
    "bpms:process": [publish, read, start]
  auditor:
    "audit:entry": [view]
  operator:
    "bpms:process": [read, start]
`

var _ authz.Checker = (*local.Checker)(nil)

func mustParse(t *testing.T, doc string) *local.Checker {
	t.Helper()
	c, err := local.Parse([]byte(doc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return c
}

func TestIsAllowed(t *testing.T) {
	c := mustParse(t, validPolicy)
	tests := []struct {
		name   string
		roles  []string
		kind   string
		action string
		want   bool
	}{
		{"admin lists audit entries", []string{"admin"}, "audit:entry", "list", true},
		{"admin views audit entries", []string{"admin"}, "audit:entry", "view", true},
		{"auditor views", []string{"auditor"}, "audit:entry", "view", true},
		{"auditor cannot list", []string{"auditor"}, "audit:entry", "list", false},
		{"operator has no audit access", []string{"operator"}, "audit:entry", "view", false},
		{"operator reads a process", []string{"operator"}, "bpms:process", "read", true},
		{"operator cannot publish", []string{"operator"}, "bpms:process", "publish", false},
		{"roles are unioned", []string{"auditor", "operator"}, "bpms:process", "start", true},
		{"unknown role", []string{"stranger"}, "audit:entry", "view", false},
		{"unknown resource kind", []string{"admin"}, "billing:invoice", "view", false},
		{"unknown action", []string{"admin"}, "audit:entry", "delete", false},
		{"empty action", []string{"admin"}, "audit:entry", "", false},
		{"empty kind", []string{"admin"}, "", "view", false},
		{"no roles", nil, "audit:entry", "view", false},
		{"empty roles", []string{}, "audit:entry", "view", false},
		{"empty role name", []string{""}, "audit:entry", "view", false},
		{"role names are case sensitive", []string{"Admin"}, "audit:entry", "view", false},
		{"kinds are case sensitive", []string{"admin"}, "Audit:Entry", "view", false},
		{"no wildcard action", []string{"admin"}, "audit:entry", "*", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := c.IsAllowed(context.Background(), authz.Principal{ID: "u1", Roles: tt.roles}, authz.Resource{Kind: tt.kind, ID: "*"}, tt.action)
			if err != nil {
				t.Fatalf("IsAllowed returned an error: %v (a local decision is never an infrastructure failure)", err)
			}
			if got != tt.want {
				t.Errorf("IsAllowed = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsAllowedIgnoresAttributesAndDoesNotMutate(t *testing.T) {
	c := mustParse(t, validPolicy)
	roles := []string{"auditor", "admin"}
	p := authz.Principal{ID: "u1", Roles: roles, Attr: map[string]any{"role": "admin"}}
	r := authz.Resource{Kind: "audit:entry", ID: "x", Attr: map[string]any{"owner": "u1"}}
	if ok, _ := c.IsAllowed(context.Background(), p, r, "list"); !ok {
		t.Fatal("admin should list")
	}
	if !slices.Equal(roles, []string{"auditor", "admin"}) {
		t.Errorf("roles were modified: %v", roles)
	}
	p.Roles = nil
	if ok, _ := c.IsAllowed(context.Background(), p, r, "list"); ok {
		t.Error("an attribute named role must not grant anything")
	}
}

func TestIsAllowedWithCancelledContext(t *testing.T) {
	c := mustParse(t, validPolicy)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ok, err := c.IsAllowed(ctx, authz.Principal{Roles: []string{"admin"}}, authz.Resource{Kind: "audit:entry"}, "list")
	if err != nil || !ok {
		t.Fatalf("IsAllowed = %v, %v; an in-process decision does not depend on the context", ok, err)
	}
}

func TestParseRejectsInvalidPolicies(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want string
	}{
		{"empty document", "", "version"},
		{"missing version", "roles:\n  a:\n    k: [x]\n", "version"},
		{"unsupported version", "version: 2\nroles:\n  a:\n    k: [x]\n", "version 2"},
		{"no roles", "version: 1\n", "no roles"},
		{"empty roles map", "version: 1\nroles: {}\n", "no roles"},
		{"unknown top-level key", "version: 1\nrole:\n  a:\n    k: [x]\nroles:\n  a:\n    k: [x]\n", "field role not found"},
		{"empty role name", "version: 1\nroles:\n  \"\":\n    k: [x]\n", "empty role name"},
		{"role without resources", "version: 1\nroles:\n  a: {}\n", `role "a" grants nothing`},
		{"role null", "version: 1\nroles:\n  a:\n", `role "a" grants nothing`},
		{"empty resource kind", "version: 1\nroles:\n  a:\n    \"\": [x]\n", `role "a": empty resource kind`},
		{"resource without actions", "version: 1\nroles:\n  a:\n    k: []\n", `role "a", resource "k": no actions`},
		{"empty action", "version: 1\nroles:\n  a:\n    k: [\"\"]\n", `role "a", resource "k": empty action`},
		{"duplicate action", "version: 1\nroles:\n  a:\n    k: [x, y, x]\n", `role "a", resource "k": duplicate action "x"`},
		{"duplicate role", "version: 1\nroles:\n  a:\n    k: [x]\n  a:\n    k: [y]\n", "already defined"},
		{"duplicate resource in a role", "version: 1\nroles:\n  a:\n    k: [x]\n    k: [y]\n", "already defined"},
		{"actions not a list", "version: 1\nroles:\n  a:\n    k: x\n", "cannot unmarshal"},
		{"resources not a map", "version: 1\nroles:\n  a: [k]\n", "cannot unmarshal"},
		{"second document", validPolicy + "---\nversion: 1\n", "more than one document"},
		{"not yaml", "version: [1\n", "yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := local.Parse([]byte(tt.doc))
			if err == nil {
				t.Fatalf("Parse accepted the policy: %+v", c)
			}
			if !strings.HasPrefix(err.Error(), "authz/local: ") || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %q, want prefix %q and mention %q", err, "authz/local: ", tt.want)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "policy.yaml")
	if err := os.WriteFile(good, []byte(validPolicy), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := local.Load(good)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if ok, _ := c.IsAllowed(context.Background(), authz.Principal{Roles: []string{"admin"}}, authz.Resource{Kind: "audit:entry"}, "list"); !ok {
		t.Error("loaded policy does not allow admin")
	}

	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\nroles:\n  a: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(dir, "missing.yaml"), dir, bad} {
		_, err := local.Load(p)
		if err == nil || !strings.Contains(err.Error(), p) {
			t.Errorf("Load(%s) err = %v, want an error naming the path", p, err)
		}
	}
}

func TestRulesReturnsACopy(t *testing.T) {
	c := mustParse(t, validPolicy)
	rules := c.Rules()
	want := map[string]map[string][]string{
		"audit:entry":  {"list": {"admin"}, "view": {"admin", "auditor"}},
		"bpms:process": {"publish": {"admin"}, "read": {"admin", "operator"}, "start": {"admin", "operator"}},
	}
	if fmt.Sprint(rules) != fmt.Sprint(want) {
		t.Errorf("Rules = %v, want %v", rules, want)
	}
	rules["audit:entry"]["list"][0] = "hacker"
	delete(rules, "bpms:process")
	if ok, _ := c.IsAllowed(context.Background(), authz.Principal{Roles: []string{"admin"}}, authz.Resource{Kind: "audit:entry"}, "list"); !ok {
		t.Error("mutating Rules() changed the checker")
	}
	if ok, _ := c.IsAllowed(context.Background(), authz.Principal{Roles: []string{"hacker"}}, authz.Resource{Kind: "audit:entry"}, "list"); ok {
		t.Error("mutating Rules() granted a role")
	}
}

func TestConcurrentReads(t *testing.T) {
	c := mustParse(t, validPolicy)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				ok, err := c.IsAllowed(context.Background(), authz.Principal{Roles: []string{"auditor"}}, authz.Resource{Kind: "audit:entry"}, "view")
				if err != nil || !ok {
					t.Errorf("IsAllowed = %v, %v", ok, err)
					return
				}
				_ = c.Rules()
			}
		}()
	}
	wg.Wait()
}

// TestMiddlewareMapping pins the status codes RequirePermission produces
// with this checker: a missing role is a plain 403, never a 503.
func TestMiddlewareMapping(t *testing.T) {
	c := mustParse(t, validPolicy)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := vmw.RequirePermission(c, "audit:entry", "list", logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	tests := []struct {
		name string
		p    *auth.Principal
		want int
	}{
		{"admin", &auth.Principal{UserID: "u", Roles: []string{"admin"}}, http.StatusOK},
		{"auditor lacks list", &auth.Principal{UserID: "u", Roles: []string{"auditor"}}, http.StatusForbidden},
		{"no roles", &auth.Principal{UserID: "u"}, http.StatusForbidden},
		{"no principal", nil, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/audit/", nil)
			if tt.p != nil {
				req = req.WithContext(auth.WithPrincipal(req.Context(), tt.p))
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
