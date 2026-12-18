package main

import (
	"context"
	"testing"

	"github.com/kafeiih/vogel/authz"
)

func TestLoadAuthzPolicy(t *testing.T) {
	checker, err := loadAuthzPolicy()
	if err != nil {
		t.Fatalf("loadAuthzPolicy() error = %v", err)
	}
	ctx := context.Background()
	entry := authz.Resource{Kind: "audit:entry", ID: "*"}

	if ok, _ := checker.IsAllowed(ctx, authz.Principal{ID: "u", Roles: []string{"admin"}}, entry, "list"); !ok {
		t.Error("admin must be allowed to list audit entries")
	}
	if ok, _ := checker.IsAllowed(ctx, authz.Principal{ID: "u"}, entry, "list"); ok {
		t.Error("a principal without roles must be denied")
	}
}
