package scaffold

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
)

// ManifestPath is the template manifest location, relative to the
// boilerplate root.
const ManifestPath = ".vogel/template.json"

// Manifest describes how to turn the boilerplate into a new project.
type Manifest struct {
	ModulePath      string        `json:"modulePath"`
	MinVogelVersion string        `json:"minVogelVersion"`
	Components      []Component   `json:"components"`
	AlwaysRemove    []string      `json:"alwaysRemove"`
	Replacements    []Replacement `json:"replacements"`
	// AuthAdapters describes how to turn the default (Zitadel) boilerplate
	// into another auth adapter, keyed by adapter name; see AuthAdapter.
	AuthAdapters map[string]AuthAdapter `json:"authAdapters"`
	// AuthzAdapters is the same for the authorization adapter (the default
	// is Cerbos), keyed by adapter name.
	AuthzAdapters map[string]AuthAdapter `json:"authzAdapters"`
}

// AuthAdapter rewrites the boilerplate for an auth adapter other than the
// default. The default adapter, Zitadel, is the boilerplate itself: its
// `vogel:component zitadel` blocks stay and the adapter's slots are dropped.
// With another adapter those blocks are deleted, every `vogel:slot` line is
// replaced by the snippet file named in Slots, and Replacements run after the
// manifest's own.
//
// AuthzAdapters use the same structure.
type AuthAdapter struct {
	// Slots maps a slot name to a snippet file, relative to the boilerplate
	// root. Snippets are read before .vogel is removed. Slot names are
	// shared by every adapter of the manifest: two adapters may not define
	// the same one.
	Slots map[string]string `json:"slots"`
	// Files maps a path to create in the project to the file, relative to the
	// boilerplate root, that holds its content (markers in it are processed
	// like in any other file). The path must not exist already.
	Files map[string]string `json:"files"`
	// Remove lists paths the adapter deletes from the project. Each must
	// exist.
	Remove       []string      `json:"remove"`
	Replacements []Replacement `json:"replacements"`
}

// Component is an optional part of the boilerplate.
type Component struct {
	Name     string   `json:"name"`
	Prompt   string   `json:"prompt"`
	Default  bool     `json:"default"`
	Requires []string `json:"requires"`
	Paths    []string `json:"paths"`
}

// Replacement is a literal search and replace in a single file. To is a
// text/template rendered with TemplateValues.
type Replacement struct {
	Path string `json:"path"`
	From string `json:"from"`
	To   string `json:"to"`
}

// LoadManifest reads ManifestPath from the boilerplate directory dir.
func LoadManifest(dir string) (*Manifest, error) {
	f, err := os.Open(filepath.Join(dir, filepath.FromSlash(ManifestPath))) //nolint:gosec // dir is the boilerplate copy this package just wrote
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("template manifest %s not found: this vogel version's boilerplate predates create-vogel-app; use a later vogel version (v0.10.0 or newer)", ManifestPath)
	}
	if err != nil {
		return nil, fmt.Errorf("template manifest: %w", err)
	}
	defer func() { _ = f.Close() }()
	return ParseManifest(f)
}

// ParseManifest decodes and validates a manifest. Unknown fields are
// rejected so that drift between the CLI and the template fails loudly.
func ParseManifest(r io.Reader) (*Manifest, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("template manifest: %w", err)
	}
	if dec.More() {
		return nil, errors.New("template manifest: trailing data after the JSON object")
	}
	if err := m.validate(); err != nil {
		return nil, fmt.Errorf("template manifest: %w", err)
	}
	return &m, nil
}

func (m *Manifest) validate() error {
	if m.ModulePath == "" {
		return errors.New("modulePath is required")
	}
	if m.MinVogelVersion != "" {
		if err := ValidateVersion(m.MinVogelVersion); err != nil {
			return fmt.Errorf("minVogelVersion: %w", err)
		}
	}
	seen := make(map[string]bool, len(m.Components))
	for _, c := range m.Components {
		if !componentRe.MatchString(c.Name) {
			return fmt.Errorf("invalid component name %q: want ^[a-z]+$", c.Name)
		}
		if seen[c.Name] {
			return fmt.Errorf("duplicate component %q", c.Name)
		}
		for _, req := range c.Requires {
			if !seen[req] {
				return fmt.Errorf("component %q requires %q, which must be declared before it", c.Name, req)
			}
		}
		seen[c.Name] = true
		for _, p := range c.Paths {
			if err := checkRelPath(p); err != nil {
				return fmt.Errorf("component %q: %w", c.Name, err)
			}
		}
	}
	for _, p := range m.AlwaysRemove {
		if err := checkRelPath(p); err != nil {
			return fmt.Errorf("alwaysRemove: %w", err)
		}
	}
	if err := m.validateAdapters("auth", AuthAdapters, m.AuthAdapters, AuthZitadel, ""); err != nil {
		return err
	}
	if err := m.validateAdapters("authz", AuthzAdapters, m.AuthzAdapters, AuthzCerbos, authzMarkerPrefix); err != nil {
		return err
	}
	for i, r := range m.Replacements {
		if err := checkRelPath(r.Path); err != nil {
			return fmt.Errorf("replacements[%d]: %w", i, err)
		}
		if r.From == "" {
			return fmt.Errorf("replacements[%d]: from must not be empty", i)
		}
		if _, err := parseReplacementTemplate(r.To); err != nil {
			return fmt.Errorf("replacements[%d]: %w", i, err)
		}
	}
	return nil
}

func (m *Manifest) validateAdapters(kind string, known []string, adapters map[string]AuthAdapter, def, markerPrefix string) error {
	for _, c := range m.Components {
		for _, name := range known {
			if c.Name == markerPrefix+name {
				return fmt.Errorf("component name %q is reserved for an %s adapter", c.Name, kind)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(adapters)) {
		a := adapters[name]
		if !componentRe.MatchString(name) {
			return fmt.Errorf("invalid %s adapter name %q: want ^[a-z]+$", kind, name)
		}
		if name == def {
			return fmt.Errorf("%s adapter %q: %q is the default adapter and is the boilerplate itself", kind, name, def)
		}
		for _, slot := range slices.Sorted(maps.Keys(a.Slots)) {
			if !slotNameRe.MatchString(slot) {
				return fmt.Errorf("%s adapter %q: invalid slot name %q: want ^[a-z][a-z0-9-]*$", kind, name, slot)
			}
			if err := checkRelPath(a.Slots[slot]); err != nil {
				return fmt.Errorf("%s adapter %q: slot %q: %w", kind, name, slot, err)
			}
		}
		for _, dest := range slices.Sorted(maps.Keys(a.Files)) {
			if err := checkRelPath(dest); err != nil {
				return fmt.Errorf("%s adapter %q: file: %w", kind, name, err)
			}
			if err := checkRelPath(a.Files[dest]); err != nil {
				return fmt.Errorf("%s adapter %q: file %q: %w", kind, name, dest, err)
			}
		}
		for _, p := range a.Remove {
			if err := checkRelPath(p); err != nil {
				return fmt.Errorf("%s adapter %q: remove: %w", kind, name, err)
			}
		}
		for i, r := range a.Replacements {
			if err := r.validate(); err != nil {
				return fmt.Errorf("%s adapter %q: replacements[%d]: %w", kind, name, i, err)
			}
		}
	}
	return nil
}

func (r Replacement) validate() error {
	if err := checkRelPath(r.Path); err != nil {
		return err
	}
	if r.From == "" {
		return errors.New("from must not be empty")
	}
	if _, err := parseReplacementTemplate(r.To); err != nil {
		return err
	}
	return nil
}

func parseReplacementTemplate(to string) (*template.Template, error) {
	t, err := template.New("to").Option("missingkey=error").Parse(to)
	if err != nil {
		return nil, fmt.Errorf("invalid template: %w", err)
	}
	return t, nil
}

// checkRelPath accepts clean, relative, forward-slash paths that stay inside
// the project.
func checkRelPath(p string) error {
	if p == "" || strings.Contains(p, `\`) || path.IsAbs(p) || path.Clean(p) != p || p == "." ||
		p == ".." || strings.HasPrefix(p, "../") || filepath.IsAbs(p) {
		return fmt.Errorf("invalid path %q: want a clean relative path with forward slashes", p)
	}
	return nil
}

// UsageError marks an error caused by the user's input (flags, names).
type UsageError struct {
	Err error
}

func (e *UsageError) Error() string { return e.Err.Error() }

func (e *UsageError) Unwrap() error { return e.Err }

func usageErrorf(format string, args ...any) error {
	return &UsageError{Err: fmt.Errorf(format, args...)}
}

// Selection is the outcome of choosing components.
type Selection struct {
	// Selected maps every manifest component to whether it is kept.
	Selected map[string]bool
	// Cascaded lists components deselected because a requirement was not
	// selected.
	Cascaded []string

	order []string
}

// Kept returns the selected components in manifest order.
func (s Selection) Kept() []string { return s.filter(true) }

// Removed returns the deselected components in manifest order.
func (s Selection) Removed() []string { return s.filter(false) }

func (s Selection) filter(keep bool) []string {
	var out []string
	for _, name := range s.order {
		if s.Selected[name] == keep {
			out = append(out, name)
		}
	}
	return out
}

// AskFunc asks the user whether to keep a component.
type AskFunc func(c Component) (bool, error)

// Select chooses components in manifest order. Names in with and without are
// forced on or off; the rest come from ask, or from their defaults when ask
// is nil. A component whose requirement is not selected is deselected without
// asking and reported in Selection.Cascaded.
func Select(m *Manifest, with, without []string, ask AskFunc) (Selection, error) {
	forced := make(map[string]bool, len(with)+len(without))
	for _, n := range with {
		if !m.hasComponent(n) {
			return Selection{}, usageErrorf("--with: unknown component %q (known: %s)", n, strings.Join(m.componentNames(), ", "))
		}
		forced[n] = true
	}
	for _, n := range without {
		if !m.hasComponent(n) {
			return Selection{}, usageErrorf("--without: unknown component %q (known: %s)", n, strings.Join(m.componentNames(), ", "))
		}
		if forced[n] {
			return Selection{}, usageErrorf("component %q is given to both --with and --without", n)
		}
		forced[n] = false
	}

	sel := Selection{Selected: make(map[string]bool, len(m.Components)), order: m.componentNames()}
	for _, c := range m.Components {
		missing := ""
		for _, req := range c.Requires {
			if !sel.Selected[req] {
				missing = req
				break
			}
		}
		if missing != "" {
			if forced[c.Name] {
				return Selection{}, usageErrorf("--with %s requires %s, which is not selected", c.Name, missing)
			}
			sel.Selected[c.Name] = false
			sel.Cascaded = append(sel.Cascaded, c.Name)
			continue
		}
		keep, isForced := forced[c.Name]
		switch {
		case isForced:
		case ask != nil:
			var err error
			if keep, err = ask(c); err != nil {
				return Selection{}, err
			}
		default:
			keep = c.Default
		}
		sel.Selected[c.Name] = keep
	}
	return sel, nil
}

func (m *Manifest) hasComponent(name string) bool {
	for _, c := range m.Components {
		if c.Name == name {
			return true
		}
	}
	return false
}

func (m *Manifest) componentNames() []string {
	names := make([]string, 0, len(m.Components))
	for _, c := range m.Components {
		names = append(names, c.Name)
	}
	return names
}
