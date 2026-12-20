package scaffold

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// releaseServer serves a fixture tarball per version; each version's
// boilerplate is the fixture template changed by its function.
func releaseServer(t *testing.T, releases map[string]func(bp string)) *Fetcher {
	t.Helper()
	tarballs := map[string][]byte{}
	for version, change := range releases {
		root := fakeVogelRoot(t)
		if change != nil {
			change(filepath.Join(root, "examples", "boilerplate"))
		}
		tarballs[version] = treeTarball(t, root, "vogel-"+strings.TrimPrefix(version, "v"))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok := tarballs[strings.TrimPrefix(r.URL.Path, "/kafeiih/vogel/tar.gz/refs/tags/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return &Fetcher{BaseURL: srv.URL, Client: srv.Client()}
}

func edit(t *testing.T, path, old, neu string) {
	t.Helper()
	s := readFile(t, path)
	if !strings.Contains(s, old) {
		t.Fatalf("%s does not contain %q", path, old)
	}
	mustWrite(t, path, strings.Replace(s, old, neu, 1), 0o644)
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func commitAll(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "change")
}

// generateService generates billing-api from v0.10.0 into a fresh git
// repository and commits it; subdir places it inside a monorepo.
func generateService(t *testing.T, f *Fetcher, subdir string) (root, dir string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "repo")
	dir = filepath.Join(root, filepath.FromSlash(subdir))
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Generate(context.Background(), Options{
		Name: "billing-api", Owner: "Acme", Module: "github.com/acme/billing-api",
		Dir: dir, Subdir: subdir, Version: "v0.10.0", Fetcher: f,
		Select: selectWithout(), SkipTidy: true, NoGit: true,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	git(t, root, "init", "-q")
	commitAll(t, root)
	return root, dir
}

// v0_10_0 adds to the fixture a file the next release drops.
func v0_10_0(bp string) {
	_ = os.MkdirAll(filepath.Join(bp, "notes"), 0o755)
	_ = os.WriteFile(filepath.Join(bp, "notes/kept.md"), []byte("kept\n"), 0o644)
}

// withCI adds the real boilerplate's .github, which monorepo mode moves.
func withCI(change func(string)) func(string) {
	return func(bp string) {
		if err := os.CopyFS(filepath.Join(bp, ".github"), os.DirFS("../../examples/boilerplate/.github")); err != nil {
			panic(err)
		}
		if change != nil {
			change(bp)
		}
	}
}

// v0_11_0 is the next release of the fixture: one change of each kind.
func v0_11_0(bp string) {
	edit := func(name, old, neu string) {
		p := filepath.Join(bp, name)
		data, _ := os.ReadFile(p)
		_ = os.WriteFile(p, []byte(strings.Replace(string(data), old, neu, 1)), 0o644)
	}
	edit("README.md", "# Boilerplate\n", "# Boilerplate\n\nUpgraded.\n")
	edit("Makefile", "DB ?= boilerplate_db", "DB ?= boilerplate_db\nPORT ?= 8080")
	edit("cmd/api/main.go", "package main", "package main // v0.11.0")
	edit("migrations/001_init.sql", "CREATE TABLE things (id int);", "CREATE TABLE things (id bigint);")
	edit("scripts/run.sh", "", "# v0.11.0\n")
	_ = os.Remove(filepath.Join(bp, "internal/app/legacy.txt"))
	_ = os.WriteFile(filepath.Join(bp, "assets/logo.bin"), []byte("\x00\x02new"), 0o644)
	_ = os.MkdirAll(filepath.Join(bp, "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(bp, "docs/upgrade.md"), []byte("new doc\n"), 0o644)
	_ = os.WriteFile(filepath.Join(bp, "scripts/check.sh"), []byte("#!/bin/sh\n"), 0o755)
}

func TestUpgradeAppliesEachKindOfTemplateChange(t *testing.T) {
	f := releaseServer(t, map[string]func(string){"v0.10.0": v0_10_0, "v0.11.0": v0_11_0})
	root, dir := generateService(t, f, "")

	// The service's own changes since it was generated.
	edit(t, filepath.Join(dir, "Makefile"), "dev:\n", "dev:\n\techo local\n")
	edit(t, filepath.Join(dir, "cmd/api/main.go"), "package main", "package main // local")
	edit(t, filepath.Join(dir, "notes/kept.md"), "kept", "kept, edited")
	mustWrite(t, filepath.Join(dir, "assets/logo.bin"), "\x00\x03mine", 0o644)
	mustWrite(t, filepath.Join(dir, "service.txt"), "mine\n", 0o644)
	if err := os.Remove(filepath.Join(dir, "migrations/001_init.sql")); err != nil {
		t.Fatal(err)
	}
	commitAll(t, root)

	res, err := Upgrade(context.Background(), UpgradeOptions{Dir: dir, Version: "v0.11.0", Fetcher: f, SkipTidy: true})
	if err != nil {
		t.Fatalf("Upgrade: %v", err)
	}

	want := map[string][]string{
		"Updated":        {"README.md", "go.mod", "scripts/run.sh", "vogel.json"},
		"Merged":         {"Makefile"},
		"Added":          {"docs/upgrade.md", "scripts/check.sh"},
		"Removed":        {"internal/app/legacy.txt"},
		"Conflicts":      {"assets/logo.bin", "cmd/api/main.go"},
		"Kept":           {"notes/kept.md"},
		"DeletedLocally": {"migrations/001_init.sql"},
	}
	got := map[string][]string{
		"Updated": res.Updated, "Merged": res.Merged, "Added": res.Added, "Removed": res.Removed,
		"Conflicts": res.Conflicts, "Kept": res.Kept, "DeletedLocally": res.DeletedLocally,
	}
	for k, w := range want {
		g := slices.Sorted(slices.Values(got[k]))
		if !slices.Equal(g, w) {
			t.Errorf("%s = %v, want %v", k, g, w)
		}
	}
	if res.From != "v0.10.0" || res.To != "v0.11.0" {
		t.Errorf("From, To = %s, %s", res.From, res.To)
	}

	if s := readFile(t, filepath.Join(dir, "README.md")); !strings.Contains(s, "Upgraded.") {
		t.Errorf("README.md not updated:\n%s", s)
	}
	if s := readFile(t, filepath.Join(dir, "go.mod")); !strings.Contains(s, VogelModule+" v0.11.0") {
		t.Errorf("go.mod does not require v0.11.0:\n%s", s)
	}
	if s := readFile(t, filepath.Join(dir, "Makefile")); !strings.Contains(s, "PORT ?= 8080") || !strings.Contains(s, "echo local") {
		t.Errorf("Makefile lost a side of the merge:\n%s", s)
	}
	main := readFile(t, filepath.Join(dir, "cmd/api/main.go"))
	for _, marker := range []string{"<<<<<<< actual", "// local", "// v0.11.0", ">>>>>>> v0.11.0"} {
		if !strings.Contains(main, marker) {
			t.Errorf("cmd/api/main.go lacks %q:\n%s", marker, main)
		}
	}
	if s := readFile(t, filepath.Join(dir, "assets/logo.bin")); s != "\x00\x03mine" {
		t.Errorf("binary conflict overwritten: %q", s)
	}
	if s := readFile(t, filepath.Join(dir, "notes/kept.md")); s != "kept, edited\n" {
		t.Errorf("a file the template dropped but the service changed was not kept: %q", s)
	}
	if s := readFile(t, filepath.Join(dir, "service.txt")); s != "mine\n" {
		t.Errorf("service-only file changed: %q", s)
	}
	for _, gone := range []string{"internal/app/legacy.txt", "migrations/001_init.sql"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s exists after the upgrade", gone)
		}
	}
	assertExecutable(t, filepath.Join(dir, "scripts/check.sh"))
	assertExecutable(t, filepath.Join(dir, "scripts/run.sh"))

	var rec Record
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dir, RecordPath))), &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Version != "v0.11.0" || !slices.Equal(rec.Components, []string{"worker", "notification", "cerbos"}) {
		t.Errorf("record after upgrade = %+v", rec)
	}
}

func TestUpgradeKeepsTheRecordedComponentsAndDefaultsNewOnes(t *testing.T) {
	f := releaseServer(t, map[string]func(string){
		"v0.10.0": nil,
		"v0.11.0": func(bp string) {
			p := filepath.Join(bp, ".vogel/template.json")
			var m map[string]any
			data, _ := os.ReadFile(p)
			_ = json.Unmarshal(data, &m)
			m["components"] = append(m["components"].([]any),
				map[string]any{"name": "cache", "prompt": "Keep the cache?", "default": true, "requires": []any{}, "paths": []any{"cache"}},
				map[string]any{"name": "search", "prompt": "Keep search?", "default": false, "requires": []any{}, "paths": []any{}})
			data, _ = json.Marshal(m)
			_ = os.WriteFile(p, data, 0o644)
			_ = os.MkdirAll(filepath.Join(bp, "cache"), 0o755)
			_ = os.WriteFile(filepath.Join(bp, "cache/cache.go"), []byte("package cache\n"), 0o644)
		},
	})
	root := filepath.Join(t.TempDir(), "repo")
	if _, err := Generate(context.Background(), Options{
		Name: "billing-api", Owner: "Acme", Module: "github.com/acme/billing-api",
		Dir: root, Version: "v0.10.0", Fetcher: f, Select: selectWithout("cerbos"), SkipTidy: true, NoGit: true,
	}); err != nil {
		t.Fatal(err)
	}
	git(t, root, "init", "-q")
	commitAll(t, root)

	res, err := Upgrade(context.Background(), UpgradeOptions{Dir: root, Version: "v0.11.0", Fetcher: f, SkipTidy: true})
	if err != nil {
		t.Fatalf("Upgrade: %v", err)
	}
	if !slices.Equal(res.NewComponents, []string{"cache"}) {
		t.Errorf("NewComponents = %v, want [cache]", res.NewComponents)
	}
	if !slices.Contains(res.Added, "cache/cache.go") || slices.ContainsFunc(res.Added, func(p string) bool { return strings.HasPrefix(p, "cerbos/") }) {
		t.Errorf("Added = %v: want the new default component, not the deselected cerbos", res.Added)
	}
	var rec Record
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(root, RecordPath))), &rec); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rec.Components, []string{"worker", "notification", "cache"}) {
		t.Errorf("record components = %v", rec.Components)
	}
}

func TestUpgradeInAMonorepoMergesAtTheRepositoryRoot(t *testing.T) {
	f := releaseServer(t, map[string]func(string){"v0.10.0": withCI(v0_10_0), "v0.11.0": withCI(v0_11_0)})
	root, dir := generateService(t, f, "services/api")
	mustWrite(t, filepath.Join(root, "web.txt"), "front\n", 0o644)
	commitAll(t, root)

	res, err := Upgrade(context.Background(), UpgradeOptions{Dir: dir, Version: "v0.11.0", Fetcher: f, SkipTidy: true})
	if err != nil {
		t.Fatalf("Upgrade: %v", err)
	}
	if res.Root != root {
		t.Errorf("Root = %s, want %s", res.Root, root)
	}
	for _, p := range []string{"services/api/README.md", "services/api/vogel.json"} {
		if !slices.Contains(res.Updated, p) {
			t.Errorf("Updated = %v, want it to hold %s", res.Updated, p)
		}
	}
	if s := readFile(t, filepath.Join(dir, "README.md")); !strings.Contains(s, "Upgraded.") {
		t.Errorf("services/api/README.md not updated")
	}
	if s := readFile(t, filepath.Join(root, "web.txt")); s != "front\n" {
		t.Errorf("a file outside the service changed: %q", s)
	}
}

func TestUpgradeRefuses(t *testing.T) {
	f := releaseServer(t, map[string]func(string){"v0.10.0": v0_10_0, "v0.11.0": v0_11_0})

	t.Run("uncommitted changes", func(t *testing.T) {
		_, dir := generateService(t, f, "")
		mustWrite(t, filepath.Join(dir, "wip.txt"), "wip\n", 0o644)
		_, err := Upgrade(context.Background(), UpgradeOptions{Dir: dir, Version: "v0.11.0", Fetcher: f, SkipTidy: true})
		var ue *UsageError
		if !errors.As(err, &ue) || !strings.Contains(err.Error(), "uncommitted changes") {
			t.Fatalf("err = %v, want a usage error about uncommitted changes", err)
		}
		if s := readFile(t, filepath.Join(dir, "README.md")); strings.Contains(s, "Upgraded.") {
			t.Fatal("the service changed despite the refusal")
		}
	})
	t.Run("target not newer", func(t *testing.T) {
		_, dir := generateService(t, f, "")
		for _, v := range []string{"v0.10.0", "v0.9.0"} {
			_, err := Upgrade(context.Background(), UpgradeOptions{Dir: dir, Version: v, Fetcher: f, SkipTidy: true})
			if err == nil || !strings.Contains(err.Error(), "is not newer") {
				t.Errorf("Upgrade to %s: err = %v", v, err)
			}
		}
	})
	t.Run("no record", func(t *testing.T) {
		dir := t.TempDir()
		_, err := Upgrade(context.Background(), UpgradeOptions{Dir: dir, Version: "v0.11.0", Fetcher: f})
		if !errors.Is(err, ErrNoRecord) {
			t.Fatalf("err = %v, want ErrNoRecord", err)
		}
	})
	t.Run("invalid record", func(t *testing.T) {
		dir := t.TempDir()
		mustWrite(t, filepath.Join(dir, RecordPath), `{"version":"v0.10.0","name":"Bad Name"}`, 0o644)
		_, err := Upgrade(context.Background(), UpgradeOptions{Dir: dir, Version: "v0.11.0", Fetcher: f})
		var ue *UsageError
		if !errors.As(err, &ue) || !strings.Contains(err.Error(), "vogel.json: name") {
			t.Fatalf("err = %v, want a usage error naming the field", err)
		}
	})
	t.Run("not a git repository", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "svc")
		if _, err := Generate(context.Background(), Options{
			Name: "billing-api", Owner: "Acme", Module: "github.com/acme/billing-api",
			Dir: dir, Version: "v0.10.0", Fetcher: f, Select: selectWithout(), SkipTidy: true, NoGit: true,
		}); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
		_, err := Upgrade(context.Background(), UpgradeOptions{Dir: dir, Version: "v0.11.0", Fetcher: f, SkipTidy: true})
		if err == nil || !strings.Contains(err.Error(), "not in a git repository") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestUpgradeNeverWritesThroughSymlinksOrOverDirectories(t *testing.T) {
	f := releaseServer(t, map[string]func(string){"v0.10.0": v0_10_0, "v0.11.0": v0_11_0})
	root, dir := generateService(t, f, "")
	outside := t.TempDir()

	// README.md (changed by the template) is a symlink to a file outside
	// the repository; docs/ (where the template adds a file) is a symlink
	// to a directory outside; cmd/api/main.go became a directory.
	mustWrite(t, filepath.Join(outside, "README.md"), "outside\n", 0o644)
	if err := os.Remove(filepath.Join(dir, "README.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "README.md"), filepath.Join(dir, "README.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "docs")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "cmd/api/main.go")); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, "cmd/api/main.go/keep.txt"), "dir\n", 0o644)
	commitAll(t, root)

	res, err := Upgrade(context.Background(), UpgradeOptions{Dir: dir, Version: "v0.11.0", Fetcher: f, SkipTidy: true})
	if err != nil {
		t.Fatalf("Upgrade: %v", err)
	}
	for _, p := range []string{"README.md", "cmd/api/main.go", "docs/upgrade.md"} {
		if !slices.Contains(res.Conflicts, p) {
			t.Errorf("Conflicts = %v, want it to hold %s", res.Conflicts, p)
		}
	}
	if s := readFile(t, filepath.Join(outside, "README.md")); s != "outside\n" {
		t.Errorf("a file outside the repository was written: %q", s)
	}
	if _, err := os.Stat(filepath.Join(outside, "upgrade.md")); !errors.Is(err, os.ErrNotExist) {
		t.Error("a file was added outside the repository")
	}
	if s := readFile(t, filepath.Join(dir, "cmd/api/main.go/keep.txt")); s != "dir\n" {
		t.Errorf("the directory in place of a template file changed: %q", s)
	}
	if !slices.Contains(res.Updated, "go.mod") {
		t.Errorf("the rest of the upgrade did not run: Updated = %v", res.Updated)
	}
}
