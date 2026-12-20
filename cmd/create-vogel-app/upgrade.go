package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/kafeiih/vogel/internal/scaffold"
)

const upgradeCommand = "upgrade"

const upgradeUsageHeader = `Usage: create-vogel-app upgrade [flags]

Bring the template changes of a newer vogel release into a service generated
by create-vogel-app.

  go run github.com/kafeiih/vogel/cmd/create-vogel-app@vX.Y.Z upgrade

The service's vogel.json says which release it was generated from and with
which options. Both releases are generated again with those options in a
temporary directory, and each file of the template is merged three ways:
a file the service did not change is replaced, a file both changed is merged
and its conflicts are left marked between <<<<<<< actual and >>>>>>> vX.Y.Z.
Files that exist only in the service are not touched. In a monorepo the
workflows and dependabot.yml of the repository root are upgraded too.

The git worktree must have no uncommitted changes, so the upgrade can be
reviewed and undone as a diff. The command never commits.

With --json it prints one JSON object on stdout ("schema": "vogel.upgrade/v1"),
for agents and scripts: the files of each kind, the template changelog
between the two releases, the next steps as commands, and the exit code; a
refusal or failure is an object with "error" (code, message and, without
vogel.json, the suggested record). Progress goes to stderr.

Flags:
`

const upgradeUsageFooter = `
Exit codes: 0 upgraded, 1 upgraded with conflicts to resolve or runtime
failure, 2 usage error, 130 interrupted (Ctrl-C).
`

func newUpgradeFlagSet(dir, version *string, jsonOut *bool, output io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("create-vogel-app upgrade", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.StringVar(dir, "dir", ".", "the service `directory`: the one holding vogel.json")
	fs.StringVar(version, "version", "", "vogel release `vX.Y.Z` to upgrade to (default: the version this command was run at)")
	fs.BoolVar(jsonOut, "json", false, "print the result as one JSON object on stdout, for agents and scripts")
	fs.Usage = func() {
		write(fs.Output(), banner, "\n\n", upgradeUsageHeader)
		printFlags(fs)
		write(fs.Output(), upgradeUsageFooter)
	}
	return fs
}

func runUpgrade(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var dir, version string
	var jsonOut bool
	fs := newUpgradeFlagSet(&dir, &version, &jsonOut, io.Discard)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		newUpgradeFlagSet(new(string), new(string), new(bool), stdout).Usage()
		return exitOK
	}
	jsonOut = jsonOut || slices.ContainsFunc(args, func(a string) bool { return a == "--json" || a == "-json" })
	if err == nil && fs.NArg() > 0 {
		err = fmt.Errorf("upgrade takes no arguments, got %q", fs.Args())
	}
	if err == nil && version != "" {
		err = scaffold.ValidateVersion(version)
	}
	if err != nil {
		if jsonOut {
			return writeUpgradeError(stdout, "usage", err.Error(), exitUsage, nil)
		}
		printf(stderr, "create-vogel-app: %v\nRun 'create-vogel-app upgrade --help' for usage.\n", err)
		return exitUsage
	}
	if version == "" {
		if version, err = scaffold.BuildVersion(debug.ReadBuildInfo); err != nil {
			if jsonOut {
				return writeUpgradeError(stdout, "usage", err.Error(), exitUsage, nil)
			}
			printf(stderr, "create-vogel-app: %v\n", err)
			return exitUsage
		}
	}

	log := stdout
	if jsonOut {
		log = stderr
	}
	res, err := scaffold.Upgrade(ctx, scaffold.UpgradeOptions{Dir: dir, Version: version, Log: log})
	switch {
	case err == nil:
	case ctx.Err() != nil:
		if jsonOut {
			return writeUpgradeError(stdout, "interrupted", "interrupted; review `git status` before retrying", exitInterrupted, nil)
		}
		writeln(stderr, "\ncreate-vogel-app: interrupted; review `git status` before retrying")
		return exitInterrupted
	case errors.Is(err, scaffold.ErrNoRecord):
		rec := suggestRecord(ctx, dir)
		if jsonOut {
			return writeUpgradeError(stdout, "no-record", fmt.Sprintf("%s has no vogel.json: write it with the options the service was generated with (the suggested record; check every field), then run upgrade again", dir), exitUsage, &rec)
		}
		printNoRecord(stderr, dir, rec)
		return exitUsage
	default:
		var ue *scaffold.UsageError
		usage := errors.As(err, &ue)
		if jsonOut {
			if usage {
				return writeUpgradeError(stdout, "usage", err.Error(), exitUsage, nil)
			}
			return writeUpgradeError(stdout, "failed", err.Error()+"; the upgrade may have stopped partway: `git status` shows the files it wrote and `git restore .` undoes them", exitFailure, nil)
		}
		printf(stderr, "create-vogel-app: %v\n", err)
		if usage {
			return exitUsage
		}
		writeln(stderr, "create-vogel-app: the upgrade may have stopped partway; `git status` shows the files it wrote and `git restore .` undoes them")
		return exitFailure
	}
	subdir := ""
	if rec, err := scaffold.ReadRecord(dir); err == nil {
		subdir = rec.Subdir
	}
	if jsonOut {
		return writeUpgradeJSON(stdout, res, subdir)
	}
	return printUpgrade(stdout, res, subdir)
}

// upgradeSchema names the JSON report of upgrade --json.
const upgradeSchema = "vogel.upgrade/v1"

type upgradeFiles struct {
	Updated        []string `json:"updated"`
	Merged         []string `json:"merged"`
	Added          []string `json:"added"`
	Removed        []string `json:"removed"`
	Conflicts      []string `json:"conflicts"`
	Kept           []string `json:"kept"`
	DeletedLocally []string `json:"deletedLocally"`
}

type upgradeStep struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	Run         string   `json:"run,omitempty"`
	Dir         string   `json:"dir,omitempty"`
	Files       []string `json:"files,omitempty"`
}

type upgradeError struct {
	Code    string           `json:"code"`
	Message string           `json:"message"`
	Record  *suggestedRecord `json:"record,omitempty"`
}

type upgradeReport struct {
	Schema        string        `json:"schema"`
	Root          string        `json:"root,omitempty"`
	Subdir        string        `json:"subdir,omitempty"`
	From          string        `json:"from,omitempty"`
	To            string        `json:"to,omitempty"`
	Files         *upgradeFiles `json:"files,omitempty"`
	NewComponents []string      `json:"newComponents,omitempty"`
	Changelog     string        `json:"changelog,omitempty"`
	Next          []upgradeStep `json:"next,omitempty"`
	ExitCode      int           `json:"exitCode"`
	Error         *upgradeError `json:"error,omitempty"`
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// writeUpgradeJSON is printUpgrade for agents and scripts: one JSON object.
func writeUpgradeJSON(w io.Writer, res *scaffold.UpgradeResult, subdir string) int {
	service := "."
	if subdir != "" {
		service = subdir
	}
	code := exitOK
	var next []upgradeStep
	if len(res.Conflicts) > 0 {
		code = exitFailure
		next = append(next, upgradeStep{
			ID:          "resolve-conflicts",
			Description: "Resolve each conflict, keeping both the service's change and the template's (see changelog): text files hold markers between <<<<<<< actual and >>>>>>> " + res.To + "; a binary file, a symlink or a directory where the template has a file was left as it was.",
			Files:       res.Conflicts,
		})
	}
	next = append(next,
		upgradeStep{ID: "go-mod-tidy", Description: "Update go.sum for the new go.mod.", Run: "go mod tidy", Dir: service},
		upgradeStep{ID: "verify", Description: "Build and test the service.", Run: "go build ./... && go test ./...", Dir: service},
		upgradeStep{ID: "review", Description: "Review the whole change; nothing was committed.", Run: "git status && git diff"},
	)
	return writeReport(w, upgradeReport{
		Schema: upgradeSchema, Root: res.Root, Subdir: subdir, From: res.From, To: res.To,
		Files: &upgradeFiles{
			Updated: nonNil(res.Updated), Merged: nonNil(res.Merged), Added: nonNil(res.Added),
			Removed: nonNil(res.Removed), Conflicts: nonNil(res.Conflicts), Kept: nonNil(res.Kept),
			DeletedLocally: nonNil(res.DeletedLocally),
		},
		NewComponents: res.NewComponents, Changelog: res.Changelog, Next: next, ExitCode: code,
	})
}

func writeUpgradeError(w io.Writer, code, message string, exit int, rec *suggestedRecord) int {
	return writeReport(w, upgradeReport{Schema: upgradeSchema, ExitCode: exit, Error: &upgradeError{Code: code, Message: message, Record: rec}})
}

func writeReport(w io.Writer, r upgradeReport) int {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(r); err != nil {
		return exitFailure
	}
	return r.ExitCode
}

// printUpgrade reports what Upgrade did and the next steps; it returns
// exitFailure while conflicts remain.
func printUpgrade(w io.Writer, res *scaffold.UpgradeResult, subdir string) int {
	printf(w, "\nUpgraded %s from vogel %s to %s:\n", res.Root, res.From, res.To)
	groups := []struct {
		label string
		paths []string
	}{
		{"updated", res.Updated},
		{"merged", res.Merged},
		{"added", res.Added},
		{"removed", res.Removed},
		{"conflict", res.Conflicts},
		{"kept", res.Kept},
		{"deleted", res.DeletedLocally},
	}
	for _, g := range groups {
		for _, p := range g.paths {
			printf(w, "  %-9s %s\n", g.label, p)
		}
	}
	if len(res.Kept) > 0 {
		writeln(w, "\nkept: the new template no longer has these files; they were changed here, so they stay.")
	}
	if len(res.DeletedLocally) > 0 {
		writeln(w, "deleted: the template changed these files, which were deleted here; they stay deleted.")
	}
	if len(res.NewComponents) > 0 {
		printf(w, "\nNew components, kept at their template default: %s. Delete their files to drop them.\n", strings.Join(res.NewComponents, ", "))
	}
	if res.Changelog != "" {
		printf(w, "\nTemplate changes from %s to %s (vogel's CHANGELOG):\n\n%s\n", res.From, res.To, res.Changelog)
	}

	service := "."
	if subdir != "" {
		service = subdir
	}
	writeln(w, "\nNext steps:")
	step := 1
	if len(res.Conflicts) > 0 {
		printf(w, "  %d. Resolve the conflicts: search for <<<<<<< actual. A binary file, a symlink\n     or a directory where the template has a file was left as it was; take the\n     template's from vogel %s if you want it.\n", step, res.To)
		step++
	}
	printf(w, "  %d. Run `go mod tidy` in %s, then build and test.\n", step, service)
	printf(w, "  %d. Review everything with `git status` and `git diff`. Nothing was committed.\n", step+1)
	if len(res.Conflicts) > 0 {
		return exitFailure
	}
	return exitOK
}

var (
	scaffoldSubject = regexp.MustCompile(`from vogel (v\d+\.\d+\.\d+\S*)`)
	vogelRequire    = regexp.MustCompile(`(?m)^\s*(?:require\s+)?` + regexp.QuoteMeta(scaffold.VogelModule) + `\s+(v\S+)`)
	moduleLine      = regexp.MustCompile(`(?m)^module\s+(\S+)`)
)

// suggestedRecord is the vogel.json to write for a service generated
// before create-vogel-app recorded it.
type suggestedRecord struct {
	Version    string   `json:"version"`
	Name       string   `json:"name"`
	Owner      string   `json:"owner"`
	Module     string   `json:"module"`
	Subdir     string   `json:"subdir,omitempty"`
	Auth       string   `json:"auth"`
	Authz      string   `json:"authz"`
	Components []string `json:"components"`
	// versionFound says Version came from the git history.
	versionFound bool
}

// suggestRecord fills the record with what the repository tells: the
// module, and the template release from its first commit.
func suggestRecord(ctx context.Context, dir string) suggestedRecord {
	version, subdir := historyVersion(ctx, dir)
	module := "github.com/<owner>/<name>"
	if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil { //nolint:gosec // the service directory the user pointed the command at
		if m := moduleLine.FindSubmatch(data); m != nil {
			module = string(m[1])
		}
	}
	name, owner := path.Base(module), "<owner>"
	if parts := strings.Split(module, "/"); len(parts) >= 3 && parts[0] == "github.com" {
		owner = parts[1]
		if subdir != "" {
			name = parts[2]
		}
	}
	found := version != ""
	if !found {
		version = "vX.Y.Z"
	}
	return suggestedRecord{
		Version: version, Name: name, Owner: owner, Module: module, Subdir: subdir,
		Auth: scaffold.AuthZitadel, Authz: scaffold.AuthzCerbos,
		Components:   []string{"worker", "notification", "cerbos", "storage", "tracing"},
		versionFound: found,
	}
}

// printNoRecord explains how to write vogel.json for a service generated
// before create-vogel-app recorded it.
func printNoRecord(w io.Writer, dir string, rec suggestedRecord) {
	found := "the vogel release it was generated from"
	if rec.versionFound {
		found = "found in the git history; check it"
	}

	printf(w, "create-vogel-app: %s has no vogel.json: the service was generated before\n", dir)
	writeln(w, "create-vogel-app recorded its options (v0.32.0), or not by create-vogel-app.")
	writeln(w, "Write vogel.json there with the options it was generated with, then run upgrade again:")
	writeln(w)
	writeln(w, "{")
	printf(w, "  %q: %q,    <- %s\n", "version", rec.Version, found)
	printf(w, "  %q: %q,\n", "name", rec.Name)
	printf(w, "  %q: %q,\n", "owner", rec.Owner)
	printf(w, "  %q: %q,\n", "module", rec.Module)
	if rec.Subdir != "" {
		printf(w, "  %q: %q,    <- the service's path in the monorepo\n", "subdir", rec.Subdir)
	}
	printf(w, "  %q: %q,    <- or %q\n", "auth", scaffold.AuthZitadel, scaffold.AuthOIDC)
	printf(w, "  %q: %q,    <- or %q\n", "authz", scaffold.AuthzCerbos, scaffold.AuthzLocal)
	writeln(w, `  "components": ["worker", "notification", "cerbos", "storage", "tracing"]    <- the ones it kept`)
	writeln(w, "}")
	writeln(w, "\nSee \"Con qué se generó: vogel.json\" in vogel's README.")
}

// historyVersion finds the template release of a service without vogel.json
// in its git history: the subject of the repository's first commit, as
// create-vogel-app writes it, or else the vogel require of go.mod in that
// commit (a monorepo, where create-vogel-app does not commit). subdir is the
// service's path in the repository.
func historyVersion(ctx context.Context, dir string) (version, subdir string) {
	gitOut := func(args ...string) string {
		cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // fixed git subcommands; the only variable is a commit id git printed
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	subdir = strings.TrimSuffix(gitOut("rev-parse", "--show-prefix"), "/")
	roots := strings.Fields(gitOut("rev-list", "--max-parents=0", "HEAD"))
	if len(roots) == 0 {
		return "", subdir
	}
	first := roots[len(roots)-1]
	if m := scaffoldSubject.FindStringSubmatch(gitOut("log", "-1", "--format=%s", first)); m != nil {
		return m[1], subdir
	}
	gomod := "go.mod"
	if subdir != "" {
		gomod = subdir + "/go.mod"
	}
	if m := vogelRequire.FindStringSubmatch(gitOut("show", first+":"+gomod)); m != nil {
		return m[1], subdir
	}
	return "", subdir
}
