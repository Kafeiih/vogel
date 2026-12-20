package scaffold

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleChangelog = `# Changelog

Intro.

## [Unreleased]

- Not out yet.

## [0.12.0] — 2026-12-20

### Added

- Twelve.

## [0.11.0] — 2026-12-19

- Eleven.

## [0.10.0] — 2026-12-18

- Ten.
`

func TestChangelogBetween(t *testing.T) {
	got := ChangelogBetween([]byte(sampleChangelog), "v0.10.0", "v0.12.0")
	want := "## [0.12.0] — 2026-12-20\n\n### Added\n\n- Twelve.\n\n## [0.11.0] — 2026-12-19\n\n- Eleven."
	if got != want {
		t.Errorf("ChangelogBetween = %q, want %q", got, want)
	}
	if got := ChangelogBetween([]byte(sampleChangelog), "v0.11.0", "v0.11.0"); got != "" {
		t.Errorf("same release = %q, want empty", got)
	}
	if got := ChangelogBetween(nil, "v0.10.0", "v0.12.0"); got != "" {
		t.Errorf("no changelog = %q", got)
	}
}

func TestUpgradeReadsTheNewReleasesChangelog(t *testing.T) {
	changelog := func(body string) func(string) {
		return func(bp string) {
			_ = os.WriteFile(filepath.Join(bp, "..", "..", "CHANGELOG.md"), []byte(body), 0o644)
		}
	}
	f := releaseServer(t, map[string]func(string){
		"v0.10.0": changelog("## [0.10.0] — 2026-12-18\n\n- Ten.\n"),
		"v0.11.0": func(bp string) {
			changelog("## [Unreleased]\n\n## [0.11.0] — 2026-12-19\n\n- Upgraded the README.\n\n## [0.10.0] — 2026-12-18\n\n- Ten.\n")(bp)
			v0_11_0(bp)
		},
	})
	_, dir := generateService(t, f, "")
	res, err := Upgrade(context.Background(), UpgradeOptions{Dir: dir, Version: "v0.11.0", Fetcher: f, SkipTidy: true})
	if err != nil {
		t.Fatalf("Upgrade: %v", err)
	}
	if want := "## [0.11.0] — 2026-12-19\n\n- Upgraded the README."; res.Changelog != want {
		t.Errorf("Changelog = %q, want %q", res.Changelog, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "CHANGELOG.md")); err == nil {
		t.Error("the release's CHANGELOG.md was written into the service")
	}
	if strings.Contains(strings.Join(res.Added, " "), "CHANGELOG") {
		t.Errorf("CHANGELOG reported as added: %v", res.Added)
	}
}
