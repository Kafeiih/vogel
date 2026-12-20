// Command create-vogel-app creates a new standalone service repository from
// vogel's examples/boilerplate:
//
//	go run github.com/kafeiih/vogel/cmd/create-vogel-app@vX.Y.Z <name>
//
// It downloads the boilerplate of the vogel release it was built from (or
// copies it from a local checkout with --from), asks which optional
// components to keep, rewrites module and image names, and creates a local
// git repository. It never performs remote actions.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/kafeiih/vogel/internal/scaffold"
)

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
	// exitInterrupted follows the shell convention for SIGINT (128 + 2).
	exitInterrupted = 130
)

func main() {
	// Ctrl-C cancels ctx: prompts stop waiting and Generate cleans up what it
	// wrote before go.mod was edited.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, stdinIsTerminal())
	stop()
	os.Exit(code)
}

// Terminal writes cannot be recovered from in a CLI, so their errors are
// deliberately ignored in these helpers.
func printf(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }

func writeln(w io.Writer, args ...any) { _, _ = fmt.Fprintln(w, args...) }

func write(w io.Writer, args ...any) { _, _ = fmt.Fprint(w, args...) }

func stdinIsTerminal() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

type listFlag []string

func (l *listFlag) String() string { return strings.Join(*l, ",") }

func (l *listFlag) Set(v string) error {
	*l = append(*l, v)
	return nil
}

type config struct {
	name       string
	owner      string
	module     string
	dir        string
	subdir     string
	version    string
	from       string
	auth       string
	authz      string
	with       listFlag
	without    listFlag
	yes        bool
	noGit      bool
	skipTidy   bool
	skipChecks bool
}

const usageHeader = `Usage: create-vogel-app [flags] <name>

Create ./<name>, a standalone service repository based on vogel's
examples/boilerplate, keeping only the optional components you choose.

  go run github.com/kafeiih/vogel/cmd/create-vogel-app@vX.Y.Z <name>

<name> must match ^[a-z][a-z0-9-]*$ (at most 50 characters); it names the
directory, the GitHub repository, the images and the database.

The boilerplate comes from the vogel release this command was run at
(@vX.Y.Z), downloaded from GitHub. --version picks another release; --from
copies it from a local vogel checkout instead.

The service validates bearer tokens with the Zitadel adapter by default;
--auth oidc wires vogel/auth/oidc instead, for any standard OIDC provider.
Authorization uses a Cerbos PDP by default; --authz local wires vogel/authz/local
instead, an in-process checker with its policy in the repository.

When stdin is a terminal each optional component is asked as a yes/no
question. Otherwise, or with --yes, the template defaults are used, adjusted
with --with and --without.

Nothing is pushed or created remotely: the command ends by printing the
` + "`gh repo create`" + ` command to publish the repository.

To bring the template changes of a newer release into a service generated
before, run create-vogel-app upgrade (see create-vogel-app upgrade --help).

Flags:
`

const usageFooter = `
Exit codes: 0 success, 1 runtime failure, 2 usage error, 130 interrupted
(Ctrl-C).
`

func newFlagSet(cfg *config, output io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("create-vogel-app", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.StringVar(&cfg.owner, "owner", "", "GitHub `owner` (user or organization) of the new repository; asked when missing in interactive mode, required otherwise")
	fs.StringVar(&cfg.module, "module", "", "Go module `path` (default github.com/<lowercase owner>/<name>)")
	fs.StringVar(&cfg.dir, "dir", "", "target `directory` (default ./<name>); must not exist or be empty")
	fs.StringVar(&cfg.subdir, "subdir", "", "generate the service at this `path` of a monorepo (like services/api): its workflows and dependabot.yml go to the repository root's .github, its release tags become <last segment>-vX.Y.Z, and git is left to the repository (default --dir ./<name>/<path>)")
	fs.StringVar(&cfg.version, "version", "", "vogel release `vX.Y.Z` to scaffold from and require (default: the version this command was run at)")
	fs.StringVar(&cfg.from, "from", "", "copy the boilerplate from this local vogel checkout `dir` (its root); go.mod keeps a replace to it")
	fs.StringVar(&cfg.auth, "auth", "", "auth `adapter` of the new project: zitadel (default) or oidc, which validates tokens of any standard OIDC provider (Google, Auth0, Keycloak, ...) through vogel/auth/oidc and replaces every ZITADEL_* variable with OIDC_ISSUER, OIDC_AUDIENCE and the optional OIDC_ROLES_CLAIM and OIDC_HTTP_TIMEOUT")
	fs.StringVar(&cfg.authz, "authz", "", "authorization `adapter` of the new project: cerbos (default) or local, an in-process checker whose roles-to-permissions policy is a file in the repository (policy.yaml, embedded in the binary), with no Cerbos service, image, environment variables or CI jobs; it removes the cerbos component and cannot be combined with --with cerbos")
	fs.Var(&cfg.with, "with", "keep `component` (repeatable)")
	fs.Var(&cfg.without, "without", "remove `component` (repeatable)")
	fs.BoolVar(&cfg.yes, "yes", false, "do not ask; use the template defaults plus --with/--without")
	fs.BoolVar(&cfg.noGit, "no-git", false, "do not run git init and the initial commit")
	fs.BoolVar(&cfg.skipTidy, "skip-tidy", false, "do not run go mod tidy (offline use; run it yourself later)")
	fs.BoolVar(&cfg.skipChecks, "skip-checks", false, "do not check that the generated Go code is gofmt-formatted")
	fs.Usage = func() {
		write(fs.Output(), banner, "\n\n", usageHeader)
		printFlags(fs)
		write(fs.Output(), usageFooter)
	}
	return fs
}

// printFlags lists the flags in the --name form users type.
func printFlags(fs *flag.FlagSet) {
	fs.VisitAll(func(f *flag.Flag) {
		name, usage := flag.UnquoteUsage(f)
		if name != "" {
			name = " " + name
		}
		printf(fs.Output(), "  --%s%s\n        %s\n", f.Name, name, usage)
	})
}

// parseArgs parses flags and the single positional name; flags may appear
// before or after the name.
func parseArgs(args []string) (*config, error) {
	cfg := &config{}
	// The flag package's own messages are discarded; run reports errors and
	// prints the help itself.
	fs := newFlagSet(cfg, io.Discard)
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
	switch len(positional) {
	case 0:
		return nil, errors.New("missing <name>")
	case 1:
		cfg.name = positional[0]
	default:
		return nil, fmt.Errorf("expected exactly one <name>, got %q", positional)
	}
	if err := scaffold.ValidateName(cfg.name); err != nil {
		return nil, err
	}
	if cfg.name == upgradeCommand {
		return nil, errors.New(`"upgrade" is a subcommand, not a project name: choose another <name>`)
	}
	if err := scaffold.ValidateAuth(cfg.auth); err != nil {
		return nil, fmt.Errorf("--auth: %w", err)
	}
	if err := scaffold.ValidateAuthz(cfg.authz); err != nil {
		return nil, fmt.Errorf("--authz: %w", err)
	}
	if cfg.authz == scaffold.AuthzLocal {
		if slices.Contains(cfg.with, "cerbos") {
			return nil, errors.New("--authz local cannot be combined with --with cerbos: the local adapter replaces the Cerbos PDP")
		}
		if !slices.Contains(cfg.without, "cerbos") {
			cfg.without = append(cfg.without, "cerbos")
		}
	}
	// --with/--without conflicts are checked by scaffold.Select once the
	// manifest is known.
	return cfg, nil
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, interactive bool) int {
	if len(args) > 0 && args[0] == upgradeCommand {
		return runUpgrade(ctx, args[1:], stdout, stderr)
	}
	cfg, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		newFlagSet(&config{}, stdout).Usage()
		return exitOK
	}
	if err != nil {
		printf(stderr, "create-vogel-app: %v\nRun 'create-vogel-app --help' for usage.\n", err)
		return exitUsage
	}
	ask := interactive && !cfg.yes
	if ask {
		// Blank lines around it, apart from the shell and the prompts.
		write(stdout, "\n", banner, "\n\n")
	}
	in := newLineReader(stdin)

	if cfg.version == "" && cfg.from == "" {
		v, err := scaffold.BuildVersion(debug.ReadBuildInfo)
		if err != nil {
			printf(stderr, "create-vogel-app: %v\n", err)
			return exitUsage
		}
		cfg.version = v
	}
	if cfg.owner == "" {
		if !ask {
			writeln(stderr, "create-vogel-app: --owner is required with --yes or when stdin is not a terminal")
			return exitUsage
		}
		if cfg.owner, err = askOwner(ctx, in, stdout); err != nil {
			if ctx.Err() != nil {
				return interrupted(stderr, "") // nothing generated yet
			}
			printf(stderr, "create-vogel-app: %v\n", err)
			return exitUsage
		}
	}
	if cfg.module == "" {
		// Lowercase by convention: Go module paths are case-sensitive and the
		// proxy escapes capitals (github.com/!acme/...), while GitHub owners
		// are not. --module keeps an explicit mixed-case path as given.
		cfg.module = "github.com/" + strings.ToLower(cfg.owner) + "/" + cfg.name
	}
	if cfg.dir == "" {
		cfg.dir = "./" + cfg.name
		if cfg.subdir != "" {
			cfg.dir += "/" + cfg.subdir
		}
	}

	var manifest *scaffold.Manifest
	opts := scaffold.Options{
		Name:       cfg.name,
		Owner:      cfg.owner,
		Module:     cfg.module,
		Dir:        cfg.dir,
		Subdir:     cfg.subdir,
		Version:    cfg.version,
		From:       cfg.from,
		Auth:       cfg.auth,
		Authz:      cfg.authz,
		SkipTidy:   cfg.skipTidy,
		SkipChecks: cfg.skipChecks,
		NoGit:      cfg.noGit,
		Log:        stdout,
		Select: func(m *scaffold.Manifest) (scaffold.Selection, error) {
			manifest = m
			var askFn scaffold.AskFunc
			if ask {
				askFn = func(c scaffold.Component) (bool, error) { return askYesNo(ctx, in, stdout, c) }
			}
			return scaffold.Select(m, cfg.with, cfg.without, askFn)
		},
	}

	res, err := scaffold.Generate(ctx, opts)
	if err != nil {
		if ctx.Err() != nil {
			return interrupted(stderr, cfg.dir)
		}
		printf(stderr, "create-vogel-app: %v\n", err)
		var ue *scaffold.UsageError
		if errors.As(err, &ue) {
			return exitUsage
		}
		return exitFailure
	}
	printSummary(stdout, stderr, cfg, manifest, res)
	return exitOK
}

// interrupted reports a Ctrl-C. dir is the target when the interrupt hit
// scaffold.Generate, which keeps a partial project after go.mod editing (see
// its doc): a non-empty dir is then named for the user to inspect or delete.
// Before Generate starts, callers pass "" because nothing was written.
func interrupted(stderr io.Writer, dir string) int {
	writeln(stderr, "\ncreate-vogel-app: interrupted")
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		printf(stderr, "create-vogel-app: a partial project was left in %s; delete it before retrying\n", dir)
	}
	return exitInterrupted
}

// lineReader reads answers from stdin without ignoring cancellation: a
// blocking read cannot be interrupted, so it runs in a goroutine and readLine
// returns as soon as ctx is done.
type lineReader struct {
	in      *bufio.Reader
	pending chan lineResult // the read in flight, if any
}

type lineResult struct {
	line string
	err  error
}

func newLineReader(r io.Reader) *lineReader { return &lineReader{in: bufio.NewReader(r)} }

// readLine returns the next line like bufio.Reader.ReadString('\n'), or
// ctx.Err() once ctx is done. A read abandoned by cancellation is kept and
// returned by the next call.
func (r *lineReader) readLine(ctx context.Context) (string, error) {
	if r.pending == nil {
		ch := make(chan lineResult, 1)
		r.pending = ch
		go func() {
			line, err := r.in.ReadString('\n')
			ch <- lineResult{line, err}
		}()
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case res := <-r.pending:
		r.pending = nil
		return res.line, res.err
	}
}

func askOwner(ctx context.Context, in *lineReader, out io.Writer) (string, error) {
	for {
		write(out, "GitHub owner (user or organization): ")
		line, err := in.readLine(ctx)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		owner := strings.TrimSpace(line)
		if owner != "" {
			if verr := scaffold.ValidateOwner(owner); verr != nil {
				writeln(out, verr)
				if err != nil {
					return "", verr
				}
				continue
			}
			return owner, nil
		}
		if err != nil {
			return "", fmt.Errorf("reading the owner: %w", err)
		}
	}
}

func askYesNo(ctx context.Context, in *lineReader, out io.Writer, c scaffold.Component) (bool, error) {
	prompt := c.Prompt
	if prompt == "" {
		prompt = fmt.Sprintf("Keep %s?", c.Name)
	}
	hint := "[y/N]"
	if c.Default {
		hint = "[Y/n]"
	}
	for {
		printf(out, "%s %s ", prompt, hint)
		line, err := in.readLine(ctx)
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "":
			if err != nil {
				return false, fmt.Errorf("reading the answer for %s: %w (pass --yes to use the defaults without asking)", c.Name, err)
			}
			return c.Default, nil
		// The manifest prompts are in Spanish, so Spanish yes answers count too.
		case "y", "yes", "s", "si", "sí":
			return true, nil
		case "n", "no":
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("reading the answer for %s: %w", c.Name, err)
		}
		writeln(out, "Please answer y or n (s/si also mean yes).")
	}
}

func printSummary(stdout, stderr io.Writer, cfg *config, m *scaffold.Manifest, res *scaffold.Result) {
	list := func(names []string) string {
		if len(names) == 0 {
			return "(none)"
		}
		return strings.Join(names, ", ")
	}
	printf(stdout, "\nCreated %s in %s\n", cfg.name, res.Dir)
	printf(stdout, "  module:  %s\n", res.Module)
	printf(stdout, "  vogel:   %s\n", res.Version)
	printf(stdout, "  kept:    %s\n", list(res.Kept))
	printf(stdout, "  removed: %s\n", list(res.Removed))
	if cfg.auth != "" && cfg.auth != scaffold.AuthZitadel {
		printf(stdout, "  auth:    %s\n", cfg.auth)
	}
	if cfg.authz != "" && cfg.authz != scaffold.AuthzCerbos {
		printf(stdout, "  authz:   %s\n", cfg.authz)
	}
	for _, name := range res.Cascaded {
		printf(stdout, "  %s was removed because it requires %s\n", name, requirementsOf(m, name))
	}
	if res.LocalReplace != "" {
		printf(stderr, "warning: this project builds against the local vogel checkout %s through a replace in go.mod;\n"+
			"         docker build cannot see that path: drop it with `go mod edit -dropreplace=%s`\n"+
			"         and run `go mod tidy` before building images or publishing.\n",
			res.LocalReplace, scaffold.VogelModule)
	}
	if cfg.skipTidy {
		writeln(stdout, "  go mod tidy was skipped; run it before building.")
	}
	switch {
	case res.Committed:
		writeln(stdout, "  git:     initial commit on main")
	case res.GitNote != "":
		printf(stdout, "  git:     %s\n", res.GitNote)
	}

	printf(stdout, "\nNext steps:\n")
	cd := cfg.dir
	if cfg.subdir != "" {
		cd = filepath.ToSlash(filepath.Clean(cd))
	}
	printf(stdout, "  cd %s\n", cd)
	printf(stdout, "  cp deploy/env.example deploy/.env   # then fill it in\n")
	printf(stdout, "  make dev-infra\n")
	if cfg.subdir == "" {
		printf(stdout, "  gh repo create %s/%s --private --source=. --remote=origin --push\n", cfg.owner, cfg.name)
		printf(stdout, "\nPushing a vX.Y.Z tag publishes the images through .github/workflows/release.yaml.\n")
		return
	}
	prefix := path.Base(cfg.subdir)
	printf(stdout, "\nPushing an %s-vX.Y.Z tag publishes the images through .github/workflows/%s-release.yaml.\n", prefix, prefix)
}

func requirementsOf(m *scaffold.Manifest, name string) string {
	if m != nil {
		for _, c := range m.Components {
			if c.Name == name {
				return strings.Join(c.Requires, ", ")
			}
		}
	}
	return "a component that was not kept"
}
