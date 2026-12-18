package scaffold

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Auth adapters the boilerplate can be wired to.
const (
	// AuthZitadel is the default: the boilerplate as written.
	AuthZitadel = "zitadel"
	// AuthOIDC wires auth/oidc, for any standards-compliant OIDC provider.
	AuthOIDC = "oidc"
)

// AuthAdapters lists the adapter names, the default first.
var AuthAdapters = []string{AuthZitadel, AuthOIDC}

// ValidateAuth checks an auth adapter name; empty means the default.
func ValidateAuth(name string) error {
	if name == "" || slices.Contains(AuthAdapters, name) {
		return nil
	}
	known := slices.Sorted(slices.Values(AuthAdapters))
	return fmt.Errorf("unknown auth adapter %q (known: %s)", name, strings.Join(known, ", "))
}

// authPlan is what the chosen adapter adds to the generic rewrite.
type authPlan struct {
	name         string
	slots        map[string]string // nil for the default adapter
	replacements []Replacement
}

// loadAuthAdapter reads the adapter's snippets from the boilerplate copy in
// dir. It must run before removePaths deletes .vogel.
func loadAuthAdapter(dir string, m *Manifest, name string) (authPlan, error) {
	if name == "" {
		name = AuthZitadel
	}
	plan := authPlan{name: name}
	if name == AuthZitadel {
		return plan, nil
	}
	adapter, ok := m.AuthAdapters[name]
	if !ok {
		return plan, usageErrorf("this vogel version's boilerplate does not provide the %q auth adapter; use a later vogel version", name)
	}
	plan.replacements = adapter.Replacements
	plan.slots = make(map[string]string, len(adapter.Slots))
	for slot, rel := range adapter.Slots {
		content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))) //nolint:gosec // rel is a validated relative path inside the boilerplate copy
		if err != nil {
			return plan, fmt.Errorf("auth adapter %q: slot %q: %w", name, slot, err)
		}
		plan.slots[slot] = string(content)
	}
	return plan, nil
}

// markerSelection returns the component selection plus the two auth
// adapters as pseudo-components, so `vogel:component zitadel` and
// `vogel:component oidc` blocks follow the chosen adapter. They are not
// manifest components: they are never asked about or reported.
func (p authPlan) markerSelection(sel Selection) map[string]bool {
	out := make(map[string]bool, len(sel.Selected)+len(AuthAdapters))
	for k, v := range sel.Selected {
		out[k] = v
	}
	for _, a := range AuthAdapters {
		out[a] = a == p.name
	}
	return out
}
