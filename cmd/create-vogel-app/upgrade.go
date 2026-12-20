package main

import (
	"context"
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

Flags:
`

const upgradeUsageFooter = `
Exit codes: 0 upgraded, 1 upgraded with conflicts to resolve or runtime
failure, 2 usage error, 130 interrupted (Ctrl-C).
`

func newUpgradeFlagSet(dir, version *string, output io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("create-vogel-app upgrade", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.StringVar(dir, "dir", ".", "the service `directory`: the one holding vogel.json")
	fs.StringVar(version, "version", "", "vogel release `vX.Y.Z` to upgrade to (default: the version this command was run at)")
	fs.Usage = func() {
		write(fs.Output(), banner, "\n\n", upgradeUsageHeader)
		printFlags(fs)
		write(fs.Output(), upgradeUsageFooter)
	}
	return fs
}

func runUpgrade(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var dir, version string
	fs := newUpgradeFlagSet(&dir, &version, io.Discard)
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		newUpgradeFlagSet(new(string), new(string), stdout).Usage()
		return exitOK
	}
	if err == nil && fs.NArg() > 0 {
		err = fmt.Errorf("upgrade takes no arguments, got %q", fs.Args())
	}
	if err == nil && version != "" {
		err = scaffold.ValidateVersion(version)
	}
	if err != nil {
		printf(stderr, "create-vogel-app: %v\nRun 'create-vogel-app upgrade --help' for usage.\n", err)
		return exitUsage
	}
	if version == "" {
		if version, err = scaffold.BuildVersion(debug.ReadBuildInfo); err != nil {
			printf(stderr, "create-vogel-app: %v\n", err)
			return exitUsage
		}
	}

	res, err := scaffold.Upgrade(ctx, scaffold.UpgradeOptions{Dir: dir, Version: version, Log: stdout})
	switch {
	case err == nil:
	case ctx.Err() != nil:
		writeln(stderr, "\ncreate-vogel-app: interrupted; review `git status` before retrying")
		return exitInterrupted
	case errors.Is(err, scaffold.ErrNoRecord):
		printNoRecord(ctx, stderr, dir)
		return exitUsage
	default:
		printf(stderr, "create-vogel-app: %v\n", err)
		var ue *scaffold.UsageError
		if errors.As(err, &ue) {
			return exitUsage
		}
		writeln(stderr, "create-vogel-app: the upgrade may have stopped partway; `git status` shows the files it wrote and `git restore .` undoes them")
		return exitFailure
	}
	subdir := ""
	if rec, err := scaffold.ReadRecord(dir); err == nil {
		subdir = rec.Subdir
	}
	return printUpgrade(stdout, res, subdir)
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

// printNoRecord explains how to write vogel.json for a service generated
// before create-vogel-app recorded it, filled with what the repository
// tells: the module, and the template release from its first commit.
func printNoRecord(ctx context.Context, w io.Writer, dir string) {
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
	found := "the vogel release it was generated from"
	if version == "" {
		version = "vX.Y.Z"
	} else {
		found = "found in the git history; check it"
	}

	printf(w, "create-vogel-app: %s has no vogel.json: the service was generated before\n", dir)
	writeln(w, "create-vogel-app recorded its options (v0.32.0), or not by create-vogel-app.")
	writeln(w, "Write vogel.json there with the options it was generated with, then run upgrade again:")
	writeln(w)
	writeln(w, "{")
	printf(w, "  %q: %q,    <- %s\n", "version", version, found)
	printf(w, "  %q: %q,\n", "name", name)
	printf(w, "  %q: %q,\n", "owner", owner)
	printf(w, "  %q: %q,\n", "module", module)
	if subdir != "" {
		printf(w, "  %q: %q,    <- the service's path in the monorepo\n", "subdir", subdir)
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
