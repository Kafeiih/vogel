package scaffold

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratedServiceHasAnAgentGuide(t *testing.T) {
	repo := realBoilerplateRoot(t)
	dir := filepath.Join(t.TempDir(), "billing-api")
	_, err := Generate(context.Background(), Options{
		Name: "billing-api", Owner: "acme", Module: "github.com/acme/billing-api", Dir: dir,
		From: repo, Select: selectWithout("worker", "notification"), SkipTidy: true, SkipChecks: true, NoGit: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	agents := readFile(t, filepath.Join(dir, "AGENTS.md"))
	for _, want := range []string{"vogel.json", "create-vogel-app", "upgrade --json", "go mod tidy", "make test", "internal/interfaces/http", "create-bluprint-app upgrade"} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md lacks %q", want)
		}
	}
	for _, gone := range []string{"cmd/worker", "vogel:", "plantilla que copia"} {
		if strings.Contains(agents, gone) {
			t.Errorf("AGENTS.md still has %q", gone)
		}
	}
	if got := readFile(t, filepath.Join(dir, "CLAUDE.md")); got != "@AGENTS.md\n" {
		t.Errorf("CLAUDE.md = %q", got)
	}
	skill := readFile(t, filepath.Join(dir, ".claude", "skills", "vogel-upgrade", "SKILL.md"))
	for _, want := range []string{"---\nname: vogel-upgrade\ndescription: ", "git status --porcelain", "upgrade --json", "changelog", "<<<<<<< actual", "go mod tidy", "go test ./...", "git diff", "commit"} {
		if !strings.Contains(skill, want) {
			t.Errorf("SKILL.md lacks %q", want)
		}
	}
}

func TestMonorepoServiceHasNoUpgradeSkill(t *testing.T) {
	repo := realBoilerplateRoot(t)
	opts, monorepo := subdirOptions(t, repo)
	if _, err := Generate(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, filepath.Join(opts.Dir, "AGENTS.md")), "upgrade --json") {
		t.Error("the service's AGENTS.md lacks the upgrade procedure")
	}
	for _, p := range []string{filepath.Join(opts.Dir, ".claude"), filepath.Join(monorepo, ".claude")} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s exists in monorepo mode: %v", p, err)
		}
	}
}
