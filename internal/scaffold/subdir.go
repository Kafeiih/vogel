package scaffold

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Monorepo mode (Options.Subdir). The boilerplate assumes it is the root of
// its own repository: GitHub reads workflows and dependabot.yml only from
// the root .github directory, and the workflows build from ".". With a
// subdir, the service is written to Options.Dir, which must end in that
// subdir, and its workflows and dependabot.yml move to the enclosing
// repository's root .github directory, rewritten to work from the service's
// directory. The CI helper scripts stay in <service>/.github/workflows: the
// moved workflows run every step from the service's directory, where those
// relative paths still hold.

var subdirSegment = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// ValidateSubdir checks a monorepo subdirectory: a relative, slash-separated
// path of lowercase segments that stays inside the repository.
func ValidateSubdir(subdir string) error {
	if subdir == "" {
		return errors.New("subdir is empty")
	}
	for _, seg := range strings.Split(subdir, "/") {
		if seg == "." || seg == ".." || !subdirSegment.MatchString(seg) {
			return fmt.Errorf("subdir %q must be a relative path of lowercase segments ([a-z0-9._-]), like services/api", subdir)
		}
	}
	return nil
}

// subdirRoot returns the repository root dir sits in: dir without its
// trailing subdir.
func subdirRoot(dir, subdir string) (string, error) {
	suffix := string(filepath.Separator) + filepath.FromSlash(subdir)
	if !strings.HasSuffix(dir, suffix) {
		return "", usageErrorf("--dir %s must end in --subdir %s: the service is written at <repository root>/%s", dir, subdir, subdir)
	}
	return strings.TrimSuffix(dir, suffix), nil
}

// rewrite is one literal edit of a template file. A required edit whose from
// text is missing is template drift and fails; an optional one belongs to a
// component that may have been removed.
type rewrite struct {
	from, to string
	optional bool
}

func applyRewrites(name, content string, rewrites []rewrite) (string, error) {
	for _, r := range rewrites {
		if !strings.Contains(content, r.from) {
			if r.optional {
				continue
			}
			return "", fmt.Errorf("monorepo mode: %s no longer contains %q; update internal/scaffold/subdir.go with the template", name, r.from)
		}
		content = strings.ReplaceAll(content, r.from, r.to)
	}
	return content, nil
}

// subdirWorkflow rewrites one of the boilerplate's workflows to run from
// subdir at the repository root.
func subdirWorkflow(name, content, subdir string) (string, error) {
	base := path.Base(subdir)
	defaults := "\ndefaults:\n  run:\n    working-directory: " + subdir + "\n\njobs:\n"
	var rewrites []rewrite
	switch name {
	case "ci.yaml":
		rewrites = []rewrite{
			{from: "go-version-file: go.mod", to: "go-version-file: " + subdir + "/go.mod"},
			{from: "name: CI\n", to: "name: " + base + " CI\n"},
			{from: "\njobs:\n", to: defaults},
			{from: "hashFiles('**/go.sum')", to: "hashFiles('" + subdir + "/go.sum')"},
			// golangci-lint-action runs outside `run:` steps, so defaults do not reach it.
			{from: "          args: --build-tags=integration", to: "          working-directory: " + subdir + "\n          args: --build-tags=integration"},
			// Only this service's changes count. An empty list from a diff that
			// succeeded means the pull request changes nothing here; a diff that
			// fails still fails the job, and the heavy jobs then run.
			{
				from: `          code="$(git diff --no-renames --name-only "$BASE_SHA...$HEAD_SHA" | .github/workflows/code-changed.sh)"`,
				to: `          # Only this service's paths, relative to its directory. Its own
          # workflows and dependabot.yml live at the repository root, so a
          # change to them (an action bump, say) counts as code too.
          changed="$(git diff --no-renames --relative --name-only "$BASE_SHA...$HEAD_SHA")"
          ci="$(git diff --no-renames --name-only "$BASE_SHA...$HEAD_SHA" -- ':(top).github/workflows/` + base + `-*' ':(top).github/dependabot.yml')"
          if [ -n "$ci" ]; then
            code=true
          elif [ -z "$changed" ]; then
            code=false
          else
            code="$(printf '%s\n' "$changed" | .github/workflows/code-changed.sh)"
          fi`,
			},
		}
	case "release.yaml":
		rewrites = []rewrite{
			{from: "name: Release\n", to: "name: " + base + " Release\n"},
			{from: `tags: ["v*"]`, to: `tags: ["` + base + `-v*"]`},
			// image-ref.sh strips TAG_PREFIX before reading the version.
			{from: "\njobs:\n", to: "\nenv:\n  TAG_PREFIX: " + base + "-\n" + defaults},
			{from: "          context: .\n          file: Dockerfile", to: "          context: " + subdir + "\n          file: " + subdir + "/Dockerfile"},
			{from: "          context: cerbos\n", to: "          context: " + subdir + "/cerbos\n", optional: true},
		}
	default:
		return "", fmt.Errorf("monorepo mode: unknown workflow .github/workflows/%s; teach internal/scaffold/subdir.go how to move it", name)
	}
	return applyRewrites(".github/workflows/"+name, content, rewrites)
}

// subdirDependabot points the boilerplate's ecosystems at subdir. GitHub
// Actions stays at "/": the workflows live in the root .github directory.
func subdirDependabot(content, subdir string) (string, error) {
	return applyRewrites(".github/dependabot.yml", content, []rewrite{
		{from: "  - package-ecosystem: gomod\n    directory: /\n", to: "  - package-ecosystem: gomod\n    directory: /" + subdir + "\n"},
		{from: "    directories:\n      - /\n", to: "    directories:\n      - /" + subdir + "\n"},
		{from: "      - /cerbos\n", to: "      - /" + subdir + "/cerbos\n", optional: true},
		{from: "    directory: /deploy\n", to: "    directory: /" + subdir + "/deploy\n"},
	})
}

// relocateCI moves the service's workflows and dependabot.yml to root's
// .github directory. Every file is rewritten in memory and every target is
// checked before anything is written, so a refusal leaves root untouched.
func relocateCI(dir, root, subdir string) error {
	type move struct{ src, dst, content string }
	var moves []move

	workflows := filepath.Join(dir, ".github", "workflows")
	entries, err := os.ReadDir(workflows)
	if err != nil {
		return fmt.Errorf("monorepo mode: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".yaml" {
			continue
		}
		src := filepath.Join(workflows, e.Name())
		data, err := os.ReadFile(src) //nolint:gosec // src comes from listing the generated project's .github/workflows
		if err != nil {
			return err
		}
		content, err := subdirWorkflow(e.Name(), string(data), subdir)
		if err != nil {
			return err
		}
		dst := filepath.Join(root, ".github", "workflows", path.Base(subdir)+"-"+e.Name())
		moves = append(moves, move{src, dst, content})
	}

	src := filepath.Join(dir, ".github", "dependabot.yml")
	data, err := os.ReadFile(src) //nolint:gosec // fixed path inside the generated project
	if err != nil {
		return fmt.Errorf("monorepo mode: %w", err)
	}
	content, err := subdirDependabot(string(data), subdir)
	if err != nil {
		return err
	}
	moves = append(moves, move{src, filepath.Join(root, ".github", "dependabot.yml"), content})

	for _, m := range moves {
		if _, err := os.Stat(m.dst); err == nil {
			return usageErrorf("monorepo mode: %s already exists; merge it by hand or remove it first", m.dst)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	var written []string
	for _, m := range moves {
		err := os.MkdirAll(filepath.Dir(m.dst), 0o750)
		if err == nil {
			err = os.WriteFile(m.dst, []byte(m.content), 0o644) //nolint:gosec // CI config, not secret
		}
		if err != nil {
			for _, w := range written {
				_ = os.Remove(w)
			}
			return err
		}
		written = append(written, m.dst)
	}
	for _, m := range moves {
		if err := os.Remove(m.src); err != nil {
			return err
		}
	}
	return nil
}
