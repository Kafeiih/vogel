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

// Authz adapters the boilerplate can be wired to.
const (
	// AuthzCerbos is the default: the boilerplate as written.
	AuthzCerbos = "cerbos"
	// AuthzLocal wires authz/local, an in-process checker with a policy file
	// in the repository, and drops the Cerbos PDP altogether.
	AuthzLocal = "local"
)

// AuthAdapters lists the auth adapter names, the default first.
var AuthAdapters = []string{AuthZitadel, AuthOIDC}

// AuthzAdapters lists the authz adapter names, the default first.
var AuthzAdapters = []string{AuthzCerbos, AuthzLocal}

// authzMarkerPrefix prefixes an authz adapter name to make its pseudo
// component name in markers (`vogel:component authzlocal`): the plain names
// would clash with the "cerbos" component, which is the bundled PDP and
// follows --with/--without, not --authz.
const authzMarkerPrefix = "authz"

// ValidateAuth checks an auth adapter name; empty means the default.
func ValidateAuth(name string) error { return validateAdapterName("auth", name, AuthAdapters) }

// ValidateAuthz checks an authz adapter name; empty means the default.
func ValidateAuthz(name string) error { return validateAdapterName("authz", name, AuthzAdapters) }

func validateAdapterName(kind, name string, known []string) error {
	if name == "" || slices.Contains(known, name) {
		return nil
	}
	return fmt.Errorf("unknown %s adapter %q (known: %s)", kind, name, strings.Join(slices.Sorted(slices.Values(known)), ", "))
}

// adapterPlan is what the chosen adapters add to the generic rewrite.
type adapterPlan struct {
	auth, authz string // resolved names, defaults filled in

	// slots maps every slot name any adapter of the manifest defines to the
	// chosen adapters' snippet, or to "" when none of them fills it.
	slots        map[string]string
	replacements []Replacement
	files        map[string][]byte // destination -> content
	remove       []string
}

// loadAdapters reads the chosen adapters' snippets and files from the
// boilerplate copy in dir. It must run before removePaths deletes .vogel.
func loadAdapters(dir string, m *Manifest, auth, authz string) (adapterPlan, error) {
	plan := adapterPlan{auth: orDefault(auth, AuthZitadel), authz: orDefault(authz, AuthzCerbos)}
	plan.slots = map[string]string{}
	owner := map[string]string{} // slot -> "auth adapter oidc", to report clashes
	for _, group := range []struct {
		kind, chosen, def string
		adapters          map[string]AuthAdapter
	}{
		{"auth", plan.auth, AuthZitadel, m.AuthAdapters},
		{"authz", plan.authz, AuthzCerbos, m.AuthzAdapters},
	} {
		for _, name := range slices.Sorted(mapsKeys(group.adapters)) {
			for slot := range group.adapters[name].Slots {
				if prev, dup := owner[slot]; dup && prev != group.kind+" adapter "+name {
					return plan, fmt.Errorf("slot %q is defined by both the %s and the %s adapter", slot, prev, group.kind+" adapter "+name)
				}
				owner[slot] = group.kind + " adapter " + name
				plan.slots[slot] = ""
			}
		}
		if group.chosen == group.def {
			continue
		}
		adapter, ok := group.adapters[group.chosen]
		if !ok {
			return plan, usageErrorf("this vogel version's boilerplate does not provide the %q %s adapter; use a later vogel version", group.chosen, group.kind)
		}
		label := fmt.Sprintf("%s adapter %q", group.kind, group.chosen)
		for slot, rel := range adapter.Slots {
			content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))) //nolint:gosec // rel is a validated relative path inside the boilerplate copy
			if err != nil {
				return plan, fmt.Errorf("%s: slot %q: %w", label, slot, err)
			}
			plan.slots[slot] = string(content)
		}
		plan.replacements = append(plan.replacements, adapter.Replacements...)
		if len(adapter.Files) > 0 {
			if plan.files == nil {
				plan.files = map[string][]byte{}
			}
			for dest, rel := range adapter.Files {
				content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))) //nolint:gosec // rel is a validated relative path inside the boilerplate copy
				if err != nil {
					return plan, fmt.Errorf("%s: file %q: %w", label, dest, err)
				}
				plan.files[dest] = content
			}
		}
		plan.remove = append(plan.remove, adapter.Remove...)
	}
	return plan, nil
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// removeFiles deletes the paths the adapters drop. Like removePaths it fails
// when one is missing, so template drift is loud.
func (p adapterPlan) removeFiles(dir string) ([]string, error) {
	for _, rel := range p.remove {
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if _, err := os.Lstat(target); err != nil {
			return nil, fmt.Errorf("template manifest lists %s for removal, which is not in the boilerplate: %w", rel, err)
		}
		if err := os.RemoveAll(target); err != nil {
			return nil, err
		}
	}
	return p.remove, nil
}

// writeFiles creates the files the adapters add. A destination that already
// exists is an error: an adapter adds files, it never overwrites the
// template's own.
func (p adapterPlan) writeFiles(dir string) error {
	for _, dest := range slices.Sorted(mapsKeys(p.files)) {
		target := filepath.Join(dir, filepath.FromSlash(dest))
		if _, err := os.Lstat(target); err == nil {
			return fmt.Errorf("auth/authz adapter file %s already exists in the boilerplate", dest)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(target, p.files[dest], 0o644); err != nil { //nolint:gosec // generated project files are world-readable like the rest
			return err
		}
	}
	return nil
}

// markerSelection returns the component selection plus the adapters as
// pseudo-components, so `vogel:component zitadel`, `oidc`, `authzcerbos` and
// `authzlocal` blocks follow the chosen adapters. They are not manifest
// components: they are never asked about or reported.
func (p adapterPlan) markerSelection(sel Selection) map[string]bool {
	out := make(map[string]bool, len(sel.Selected)+len(AuthAdapters)+len(AuthzAdapters))
	for k, v := range sel.Selected {
		out[k] = v
	}
	for _, a := range AuthAdapters {
		out[a] = a == p.auth
	}
	for _, a := range AuthzAdapters {
		out[authzMarkerPrefix+a] = a == p.authz
	}
	return out
}

func mapsKeys[V any](m map[string]V) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
