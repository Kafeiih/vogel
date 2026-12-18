// Package local is an in-process authz.Checker that needs no external policy
// service: the policy is a small YAML document that maps roles to the
// resource kinds and actions they may use, loaded and validated once at
// startup. It is meant for services that do not warrant running a PDP such as
// Cerbos; authz/cerbos remains the choice when policies need conditions,
// derived roles or hot reload.
//
// # Policy file
//
//	version: 1
//	roles:
//	  admin:
//	    "audit:entry": [list, view]
//	    "bpms:process": [publish, read, start]
//	  auditor:
//	    "audit:entry": [view]
//
// version must be 1. Under roles, each role lists the resource kinds it may
// touch (the Kind that httpx/middleware.RequirePermission is given) and, for
// each kind, the allowed actions. Matching is exact and case-sensitive; there
// are no wildcards, groups or conditions.
//
// # Semantics
//
// Access is denied by default: an action is allowed only when one of the
// principal's roles lists it for the resource's kind. A principal without
// roles, an unknown role, kind or action, and an empty kind or action are all
// plain denials. Principal.ID, Principal.Attr, Resource.ID and Resource.Attr
// are not consulted: this checker decides on roles alone, so per-instance
// rules belong in the service (see access.Guard).
//
// IsAllowed never returns an error: the decision is made from memory, so there
// is no infrastructure failure to report and httpx/middleware answers 403 for a
// denial, never 503.
//
// The policy is validated strictly when it is loaded, and a Checker never
// changes afterwards, so it is safe for concurrent use. Changing the policy
// means restarting the service, which makes the file a reviewed, versioned
// part of the repository rather than runtime configuration.
package local

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"

	"go.yaml.in/yaml/v3"

	"github.com/kafeiih/vogel/authz"
)

// PolicyVersion is the only policy format version this package reads.
const PolicyVersion = 1

type document struct {
	Version int                            `yaml:"version"`
	Roles   map[string]map[string][]string `yaml:"roles"`
}

// Checker implements authz.Checker from an immutable policy.
type Checker struct {
	// allowed maps resource kind -> action -> set of roles.
	allowed map[string]map[string]map[string]struct{}
}

// Load reads and validates the policy file at path.
func Load(path string) (*Checker, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the path is the service's own configuration
	if err != nil {
		return nil, fmt.Errorf("authz/local: reading policy %s: %w", path, err)
	}
	c, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%w (file %s)", err, path)
	}
	return c, nil
}

// Parse validates a policy document and builds its Checker. Unknown keys,
// duplicate roles, resources or actions, and empty roles, resources or
// actions are errors.
func Parse(data []byte) (*Checker, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var doc document
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("authz/local: empty policy: version is required")
		}
		return nil, fmt.Errorf("authz/local: %w", err)
	}
	var extra document
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("authz/local: more than one document in the policy")
	}
	return build(doc)
}

func build(doc document) (*Checker, error) {
	switch doc.Version {
	case 0:
		return nil, errors.New("authz/local: version is required (want version: 1)")
	case PolicyVersion:
	default:
		return nil, fmt.Errorf("authz/local: unsupported policy version %d (want %d)", doc.Version, PolicyVersion)
	}
	if len(doc.Roles) == 0 {
		return nil, errors.New("authz/local: the policy defines no roles")
	}

	c := &Checker{allowed: map[string]map[string]map[string]struct{}{}}
	for _, role := range sortedKeys(doc.Roles) {
		if role == "" {
			return nil, errors.New("authz/local: empty role name")
		}
		resources := doc.Roles[role]
		if len(resources) == 0 {
			return nil, fmt.Errorf("authz/local: role %q grants nothing", role)
		}
		for _, kind := range sortedKeys(resources) {
			if kind == "" {
				return nil, fmt.Errorf("authz/local: role %q: empty resource kind", role)
			}
			actions := resources[kind]
			if len(actions) == 0 {
				return nil, fmt.Errorf("authz/local: role %q, resource %q: no actions", role, kind)
			}
			seen := make(map[string]bool, len(actions))
			for _, action := range actions {
				switch {
				case action == "":
					return nil, fmt.Errorf("authz/local: role %q, resource %q: empty action", role, kind)
				case seen[action]:
					return nil, fmt.Errorf("authz/local: role %q, resource %q: duplicate action %q", role, kind, action)
				}
				seen[action] = true
				c.grant(kind, action, role)
			}
		}
	}
	return c, nil
}

func (c *Checker) grant(kind, action, role string) {
	if c.allowed[kind] == nil {
		c.allowed[kind] = map[string]map[string]struct{}{}
	}
	if c.allowed[kind][action] == nil {
		c.allowed[kind][action] = map[string]struct{}{}
	}
	c.allowed[kind][action][role] = struct{}{}
}

// IsAllowed implements authz.Checker. It reports whether any of the
// principal's roles lists action for the resource's kind, and never returns an
// error.
func (c *Checker) IsAllowed(_ context.Context, p authz.Principal, res authz.Resource, action string) (bool, error) {
	roles := c.allowed[res.Kind][action]
	if len(roles) == 0 {
		return false, nil
	}
	for _, role := range p.Roles {
		if _, ok := roles[role]; ok {
			return true, nil
		}
	}
	return false, nil
}

// Rules returns the policy as resource kind -> action -> sorted roles, in a
// fresh structure the caller may modify. It lets a service test assert that
// its policy file says what its route table expects.
func (c *Checker) Rules() map[string]map[string][]string {
	out := make(map[string]map[string][]string, len(c.allowed))
	for kind, actions := range c.allowed {
		out[kind] = make(map[string][]string, len(actions))
		for action, roles := range actions {
			out[kind][action] = sortedKeys(roles)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return slices.Clip(keys)
}
