package http

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/kafeiih/vogel/authz/local"
)

// TestLocalPolicyMatchesMatrix fails when cmd/api/authz-policy.yaml grants
// something the role matrix does not expect, or the other way around, so the
// policy the service loads cannot drift from the table the route tests use.
func TestLocalPolicyMatchesMatrix(t *testing.T) {
	checker, err := local.Load(filepath.Join("..", "..", "..", "cmd", "api", "authz-policy.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := checker.Rules()

	for kind, actions := range matrixPolicy {
		for action, roles := range actions {
			want := slices.Sorted(slices.Values(roles))
			if !slices.Equal(got[kind][action], want) {
				t.Errorf("%s %s: policy roles = %v, matrix roles = %v", kind, action, got[kind][action], want)
			}
		}
	}
	for kind, actions := range got {
		for action := range actions {
			if _, ok := matrixPolicy[kind][action]; !ok {
				t.Errorf("policy grants %s %s, which the matrix does not list", kind, action)
			}
		}
	}
}
