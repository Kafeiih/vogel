package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kafeiih/vogel/internal/scaffold"
)

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeHelp(t *testing.T) {
	r := runCLI(t, "", false, "upgrade", "--help")
	if r.code != exitOK {
		t.Fatalf("exit = %d, stderr:\n%s", r.code, r.stderr)
	}
	for _, want := range []string{"Usage: create-vogel-app upgrade", "vogel.json", "--dir", "--version", "--json", "vogel.upgrade/v1", "never commits"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("upgrade --help lacks %q:\n%s", want, r.stdout)
		}
	}
}

func TestUpgradeUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"upgrade", "extra"},
		{"upgrade", "--bogus"},
		{"upgrade", "--version", "latest"},
	} {
		if r := runCLI(t, "", false, args...); r.code != exitUsage {
			t.Errorf("%v: exit = %d, want %d; stderr:\n%s", args, r.code, exitUsage, r.stderr)
		}
	}
}

func TestUpgradeIsNotAProjectName(t *testing.T) {
	r := runCLI(t, "", false, "--owner", "acme", "--yes", "--no-git", "--dir", t.TempDir()+"/x", "--", "upgrade")
	if r.code != exitUsage || !strings.Contains(r.stderr, "upgrade") {
		t.Fatalf("exit = %d, stderr:\n%s", r.code, r.stderr)
	}
}

func TestUpgradeWithoutRecordNamesTheVersionFromTheFirstCommit(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/acme/billing-api\n\ngo 1.26\n\nrequire github.com/kafeiih/vogel v0.25.0\n")
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "chore: scaffold billing-api from vogel v0.20.0")

	r := runCLI(t, "", false, "upgrade", "--dir", dir, "--version", "v0.34.0")
	if r.code != exitUsage {
		t.Fatalf("exit = %d, want %d; stderr:\n%s", r.code, exitUsage, r.stderr)
	}
	for _, want := range []string{"has no vogel.json", `"version": "v0.20.0"`, `"module": "github.com/acme/billing-api"`, `"name": "billing-api"`, "components"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.stderr)
		}
	}
}

func TestUpgradeWithoutRecordInAMonorepoReadsTheFirstGoMod(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "services", "api")
	writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/acme/shop/services/api\n\ngo 1.26\n\nrequire github.com/kafeiih/vogel v0.18.0\n")
	gitRun(t, root, "init", "-q")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "chore: init")
	// A later bump of the library must not hide the template's release.
	writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/acme/shop/services/api\n\ngo 1.26\n\nrequire github.com/kafeiih/vogel v0.30.0\n")
	gitRun(t, root, "commit", "-q", "-am", "chore: bump vogel")

	r := runCLI(t, "", false, "upgrade", "--dir", dir, "--version", "v0.34.0")
	if r.code != exitUsage {
		t.Fatalf("exit = %d; stderr:\n%s", r.code, r.stderr)
	}
	for _, want := range []string{`"version": "v0.18.0"`, `"subdir": "services/api"`} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.stderr)
		}
	}
}

func TestUpgradeWithoutRecordOrHistory(t *testing.T) {
	r := runCLI(t, "", false, "upgrade", "--dir", t.TempDir(), "--version", "v0.34.0")
	if r.code != exitUsage || !strings.Contains(r.stderr, `"version": "vX.Y.Z"`) {
		t.Fatalf("exit = %d; stderr:\n%s", r.code, r.stderr)
	}
}

func TestPrintUpgrade(t *testing.T) {
	res := &scaffold.UpgradeResult{
		From: "v0.33.0", To: "v0.34.0", Root: "/work/shop",
		Updated: []string{"README.md"}, Merged: []string{"Makefile"}, Added: []string{"docs/new.md"},
		Removed: []string{"old.txt"}, Conflicts: []string{"cmd/api/main.go"}, Kept: []string{"notes.md"},
		DeletedLocally: []string{"scripts/run.sh"}, NewComponents: []string{"cache"},
	}
	var out bytes.Buffer
	code := printUpgrade(&out, res, "services/api")
	s := out.String()
	if code != exitFailure {
		t.Errorf("exit with conflicts = %d, want %d", code, exitFailure)
	}
	for _, want := range []string{
		"from vogel v0.33.0 to v0.34.0",
		"updated   README.md", "merged    Makefile", "added     docs/new.md", "removed   old.txt",
		"conflict  cmd/api/main.go", "kept      notes.md", "deleted   scripts/run.sh",
		"cache", "<<<<<<< actual", "a symlink", "go mod tidy", "git diff", "Nothing was committed",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("output lacks %q:\n%s", want, s)
		}
	}

	res.Conflicts = nil
	out.Reset()
	if code := printUpgrade(&out, res, ""); code != exitOK {
		t.Errorf("exit without conflicts = %d", code)
	}
	if strings.Contains(out.String(), "<<<<<<<") {
		t.Errorf("conflict instructions without conflicts:\n%s", out.String())
	}
}

func TestPrintUpgradeShowsTheChangelog(t *testing.T) {
	res := &scaffold.UpgradeResult{From: "v0.33.0", To: "v0.34.0", Root: "/w", Changelog: "## [0.34.0] — 2026-12-20\n\n- Banner."}
	var out bytes.Buffer
	printUpgrade(&out, res, "")
	for _, want := range []string{"Template changes from v0.33.0 to v0.34.0 (vogel's CHANGELOG):", "## [0.34.0] — 2026-12-20", "- Banner."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestUpgradeReportJSON(t *testing.T) {
	res := &scaffold.UpgradeResult{
		From: "v0.33.0", To: "v0.34.0", Root: "/work/shop",
		Updated: []string{"README.md"}, Conflicts: []string{"services/api/cmd/api/main.go"},
		Changelog: "## [0.34.0]\n\n- Banner.",
	}
	var out bytes.Buffer
	code := writeUpgradeJSON(&out, res, "services/api")
	if code != exitFailure {
		t.Errorf("exit = %d, want %d", code, exitFailure)
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("not one JSON object: %v\n%s", err, out.String())
	}
	files := got["files"].(map[string]any)
	if got["schema"] != "vogel.upgrade/v1" || got["root"] != "/work/shop" || got["subdir"] != "services/api" ||
		got["from"] != "v0.33.0" || got["to"] != "v0.34.0" || got["changelog"] != "## [0.34.0]\n\n- Banner." ||
		got["exitCode"] != float64(exitFailure) {
		t.Errorf("report = %v", got)
	}
	if fmt.Sprint(files["updated"]) != "[README.md]" || fmt.Sprint(files["conflicts"]) != "[services/api/cmd/api/main.go]" || fmt.Sprint(files["merged"]) != "[]" {
		t.Errorf("files = %v", files)
	}
	next := fmt.Sprint(got["next"])
	for _, want := range []string{"resolve-conflicts", "go mod tidy", "services/api", "go test ./...", "git diff"} {
		if !strings.Contains(next, want) {
			t.Errorf("next lacks %q: %s", want, next)
		}
	}
}

func TestUpgradeJSONErrors(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/acme/billing-api\n\ngo 1.26\n")
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "chore: scaffold billing-api from vogel v0.20.0")

	r := runCLI(t, "", false, "upgrade", "--json", "--dir", dir, "--version", "v0.34.0")
	if r.code != exitUsage {
		t.Fatalf("exit = %d; stdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
	}
	var got struct {
		Schema   string `json:"schema"`
		ExitCode int    `json:"exitCode"`
		Error    struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Record  map[string]any `json:"record"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", err, r.stdout)
	}
	if got.Schema != "vogel.upgrade/v1" || got.ExitCode != exitUsage || got.Error.Code != "no-record" ||
		!strings.Contains(got.Error.Message, "vogel.json") || got.Error.Record["version"] != "v0.20.0" ||
		got.Error.Record["module"] != "github.com/acme/billing-api" || got.Error.Record["name"] != "billing-api" {
		t.Errorf("error report = %+v", got)
	}

	r = runCLI(t, "", false, "upgrade", "--json", "--version", "latest")
	if r.code != exitUsage || !strings.Contains(r.stdout, `"code": "usage"`) {
		t.Errorf("usage error: exit = %d, stdout:\n%s", r.code, r.stdout)
	}
}
