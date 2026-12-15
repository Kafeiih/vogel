package scaffold

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateSubdir(t *testing.T) {
	tests := []struct {
		name    string
		subdir  string
		wantErr bool
	}{
		{name: "nested path", subdir: "services/api"},
		{name: "single segment", subdir: "api"},
		{name: "dots and dashes", subdir: "services/billing-api.v2"},
		{name: "empty", subdir: "", wantErr: true},
		{name: "current directory", subdir: ".", wantErr: true},
		{name: "absolute", subdir: "/services/api", wantErr: true},
		{name: "parent escape", subdir: "../api", wantErr: true},
		{name: "inner parent", subdir: "services/../api", wantErr: true},
		{name: "trailing slash", subdir: "services/api/", wantErr: true},
		{name: "backslash", subdir: `services\api`, wantErr: true},
		{name: "uppercase", subdir: "Services/api", wantErr: true},
		{name: "space", subdir: "services/my api", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateSubdir(tt.subdir)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateSubdir(%q) error = %v, wantErr %v", tt.subdir, err, tt.wantErr)
			}
		})
	}
}

func TestGenerateSubdirMustMatchDir(t *testing.T) {
	root := fakeVogelRoot(t)
	opts := baseOptions(t, root)
	opts.Subdir = "services/api"
	// opts.Dir ends in billing-api, not services/api.
	_, err := Generate(context.Background(), opts)
	var ue *UsageError
	if !errors.As(err, &ue) {
		t.Fatalf("err = %v, want a UsageError", err)
	}
	if !strings.Contains(err.Error(), "services/api") {
		t.Fatalf("err = %v, want it to name the subdir", err)
	}
}

// realBoilerplateRoot returns this repository's root, skipping the test when
// the boilerplate is not there.
func realBoilerplateRoot(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("scaffolds the real boilerplate")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "examples", "boilerplate", ManifestPath)); err != nil {
		t.Skipf("examples/boilerplate/%s does not exist: %v", ManifestPath, err)
	}
	return root
}

func subdirOptions(t *testing.T, repoRoot string, without ...string) (Options, string) {
	t.Helper()
	monorepo := filepath.Join(t.TempDir(), "acme-system")
	return Options{
		Name:       "billing-api",
		Owner:      "acme",
		Module:     "github.com/acme/billing-api",
		Dir:        filepath.Join(monorepo, "services", "api"),
		Subdir:     "services/api",
		From:       repoRoot,
		Select:     selectWithout(without...),
		SkipTidy:   true,
		SkipChecks: true,
	}, monorepo
}

func TestGenerateSubdirMovesCIToTheRepositoryRoot(t *testing.T) {
	repo := realBoilerplateRoot(t)
	opts, monorepo := subdirOptions(t, repo)

	res, err := Generate(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Committed || !strings.Contains(res.GitNote, "enclosing repository") {
		t.Fatalf("git: committed=%v note=%q, want git left to the enclosing repository", res.Committed, res.GitNote)
	}
	if _, err := os.Stat(filepath.Join(monorepo, ".git")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a git repository was created at the root: %v", err)
	}

	ci := readFile(t, filepath.Join(monorepo, ".github", "workflows", "api-ci.yaml"))
	for _, want := range []string{
		"name: api CI\n",
		"defaults:\n  run:\n    working-directory: services/api\n",
		"go-version-file: services/api/go.mod",
		"hashFiles('services/api/go.sum')",
		"          working-directory: services/api\n          args: --build-tags=integration",
		`changed="$(git diff --no-renames --relative --name-only "$BASE_SHA...$HEAD_SHA")"`,
		`ci="$(git diff --no-renames --name-only "$BASE_SHA...$HEAD_SHA" -- ':(top).github/workflows/api-*' ':(top).github/dependabot.yml')"`,
	} {
		if !strings.Contains(ci, want) {
			t.Errorf("api-ci.yaml lacks %q", want)
		}
	}
	for _, stale := range []string{"go-version-file: go.mod", "hashFiles('**/go.sum')", "name: CI\n"} {
		if strings.Contains(ci, stale) {
			t.Errorf("api-ci.yaml still has %q", stale)
		}
	}

	release := readFile(t, filepath.Join(monorepo, ".github", "workflows", "api-release.yaml"))
	for _, want := range []string{
		"name: api Release\n",
		`tags: ["api-v*"]`,
		"env:\n  TAG_PREFIX: api-\n",
		"working-directory: services/api",
		"context: services/api\n          file: services/api/Dockerfile",
		"context: services/api/cerbos",
	} {
		if !strings.Contains(release, want) {
			t.Errorf("api-release.yaml lacks %q", want)
		}
	}
	if strings.Contains(release, `tags: ["v*"]`) || strings.Contains(release, "context: .\n") {
		t.Error("api-release.yaml still builds from the repository root or on v* tags")
	}

	dependabot := readFile(t, filepath.Join(monorepo, ".github", "dependabot.yml"))
	for _, want := range []string{
		"package-ecosystem: github-actions\n    directory: /\n",
		"package-ecosystem: gomod\n    directory: /services/api\n",
		"      - /services/api\n",
		"      - /services/api/cerbos\n",
		"directory: /services/api/deploy\n",
	} {
		if !strings.Contains(dependabot, want) {
			t.Errorf("dependabot.yml lacks %q", want)
		}
	}

	svcGitHub := filepath.Join(opts.Dir, ".github")
	if _, err := os.Stat(filepath.Join(svcGitHub, "dependabot.yml")); !errors.Is(err, os.ErrNotExist) {
		t.Error("the service kept its own dependabot.yml")
	}
	yamls, _ := filepath.Glob(filepath.Join(svcGitHub, "workflows", "*.yaml"))
	if len(yamls) != 0 {
		t.Errorf("the service kept workflows GitHub would ignore: %v", yamls)
	}
	// The helper scripts stay with the service: the moved workflows run
	// them from its directory.
	for _, script := range []string{"code-changed.sh", "image-ref.sh", "sign-image.sh"} {
		assertExecutable(t, filepath.Join(svcGitHub, "workflows", script))
	}
}

func TestGenerateSubdirWithoutCerbos(t *testing.T) {
	repo := realBoilerplateRoot(t)
	opts, monorepo := subdirOptions(t, repo, "cerbos")

	if _, err := Generate(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	release := readFile(t, filepath.Join(monorepo, ".github", "workflows", "api-release.yaml"))
	if strings.Contains(release, "cerbos") {
		t.Error("api-release.yaml mentions cerbos after it was deselected")
	}
	dependabot := readFile(t, filepath.Join(monorepo, ".github", "dependabot.yml"))
	if strings.Contains(dependabot, "cerbos") {
		t.Error("dependabot.yml mentions cerbos after it was deselected")
	}
}

func TestGenerateSubdirRefusesToOverwriteRootFiles(t *testing.T) {
	repo := realBoilerplateRoot(t)
	opts, monorepo := subdirOptions(t, repo)
	existing := filepath.Join(monorepo, ".github", "dependabot.yml")
	mustWrite(t, existing, "version: 2\n", 0o644)

	_, err := Generate(context.Background(), opts)
	if err == nil || !strings.Contains(err.Error(), "dependabot.yml") {
		t.Fatalf("err = %v, want a refusal naming dependabot.yml", err)
	}
	if got := readFile(t, existing); got != "version: 2\n" {
		t.Fatalf("existing dependabot.yml was changed: %q", got)
	}
	if entries, _ := os.ReadDir(opts.Dir); len(entries) != 0 {
		t.Fatalf("the service directory was not cleaned up: %d entries left", len(entries))
	}
	if _, err := os.Stat(filepath.Join(monorepo, ".github", "workflows")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("workflows were written before the refusal")
	}
}

func TestRelocateCIDetectsTemplateDrift(t *testing.T) {
	_, err := subdirWorkflow("ci.yaml", "name: CI\n\njobs: {}\n", "services/api")
	if err == nil || !strings.Contains(err.Error(), "ci.yaml") {
		t.Fatalf("err = %v, want template drift naming ci.yaml", err)
	}
	if _, err := subdirWorkflow("deploy.yaml", "name: Deploy\n", "services/api"); err == nil {
		t.Fatal("an unknown workflow was accepted")
	}
}
