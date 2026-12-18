package main

import (
	_ "embed"

	"github.com/kafeiih/vogel/authz/local"
)

// authzPolicy is authz-policy.yaml, compiled into the binary: the policy is
// reviewed and versioned with the code, and changing it means a new build.
//
//go:embed authz-policy.yaml
var authzPolicy []byte

// loadAuthzPolicy validates the embedded policy and returns the authz.Checker
// built from it. A malformed policy stops the service at startup.
func loadAuthzPolicy() (*local.Checker, error) {
	return local.Parse(authzPolicy)
}
