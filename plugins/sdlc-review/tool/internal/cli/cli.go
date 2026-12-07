// Package cli parses the command line and dispatches to the commands.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"sdlc/internal/collect"
	"sdlc/internal/envelope"
	"sdlc/internal/findings"
	"sdlc/internal/gitx"
	"sdlc/internal/packet"
	"sdlc/internal/review"
	"sdlc/internal/scaffold"
	"sdlc/internal/verify"
)

const usage = `Usage: sdlc [--repo <dir>] <command> [options]

Commands:
  version                 Print the plugin version
  init                    Scaffold the review platform's footprint in a project
  collect <name>          Print one collector's facts as JSON
  collect all             Print every collector's facts as one JSON document
  review prepare          Write the bundle for a review run and print its manifest
  review show             Print the manifest of a prepared run
  findings validate       Check the findings documents of a review run
  verify prepare          Write the verifier's input for a validated run
  verify validate         Check the verifier's verdicts for a run
  packet render           Write the review packet of a validated run and print it
  packet comment          Print the pull request comment for a run's packet
  packet check [<commit>] Exit 0 when the commit (default HEAD) has a packet

Collectors: diff, protected-paths, deps, checks, openspec

Options for collect:
  --repo <dir>            Project directory (default: current directory)
  --base <ref>            Compare against this ref (default: the default branch)
  --head <ref>            Revision to inspect (default: the working tree)
                          --base and --head apply to diff, protected-paths and
                          deps; checks and openspec always inspect the working tree
  --change <id>           OpenSpec change ID (default: resolved from the branch)
  --skip <names>          With "all": comma-separated collectors to leave out

Reviewers: decision-detector, conformance, correctness, security

Options for review prepare:
  --repo <dir>            Project directory (default: current directory)
  --base <ref>            Compare against this ref (default: the default branch)
  --reviewers <names>     Comma-separated reviewers to run (default: all)
  --skip-checks           Do not run the project's build, test and lint commands
  --full                  Run every reviewer, and mark the run as one whose packet
                          is verified and proposes a tier; not with --reviewers
  --after <run>           Make this the next round after an earlier, validated
                          run (its ID or directory); refused after round 3

Options for review show, findings validate, verify prepare and verify validate:
  --run <dir>             The run directory that review prepare created

Options for packet render:
  --run <dir>             The run directory, after findings validate (and, for
                          a full run with important findings, verify validate)

Options for packet comment (exactly one of --run, --failure, --nothing-to-review):
  --run <dir>             The run directory, after packet render
  --failure <step>        Say that no packet was produced, naming the step
  --nothing-to-review     Say that the commit has no differences from the base
  --head <commit>         With --failure or --nothing-to-review: the commit
  --reason <text>         With --failure: why the step failed
  --plugin-commit <sha>   The platform commit the plugin was run from
  --cost <usd>            What the review session reported it cost
  --duration-ms <n>       How long the review session ran

Options for packet check:
  --repo <dir>            Project directory (default: current directory)

Options for init:
  --repo <dir>            Project directory (default: current directory)
  --dry-run               Report what would change without writing anything
  --scope <scope>         Settings file to write: project or local (default:
                          local with --marketplace-dir, otherwise project)
  --marketplace-dir <dir> Record a local directory as the marketplace source
  --marketplace-repo <owner/repo>
                          Record a GitHub repository as the marketplace source
  --ref <ref>             With --marketplace-repo: branch, tag or commit to pin
  --pre-push-hook         Also install a git pre-push hook that refuses a push
                          whose branch tip has no review packet
  --ci-workflow           Also write .github/workflows/sdlc-packet.yml, which
                          calls the platform's packet workflow on pull requests;
                          needs --marketplace-repo and --ref, and is never
                          written over an existing file

Exit codes: 0 success (including skipped collectors), 1 error (including
nothing to review, an invalid run, a refused round and a commit with no
packet), 2 usage error.
`

// Run executes the command line and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	global := flag.NewFlagSet("sdlc", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	repo := global.String("repo", "", "")
	help := global.Bool("help", false, "")
	global.BoolVar(help, "h", false, "")
	if err := global.Parse(args); err != nil {
		return usageError(stderr, err.Error())
	}
	rest := global.Args()
	if *help || (len(rest) > 0 && rest[0] == "help") {
		fmt.Fprint(stdout, usage)
		return envelope.ExitOK
	}
	if len(rest) == 0 {
		return usageError(stderr, "no command given")
	}
	switch rest[0] {
	case "version":
		return runVersion(stdout, stderr)
	case "init":
		return runInit(*repo, rest[1:], stdout, stderr)
	case "collect":
		return runCollect(*repo, rest[1:], stdout, stderr)
	case "review":
		return runReview(*repo, rest[1:], stdout, stderr)
	case "findings":
		return runFindings(rest[1:], stdout, stderr)
	case "verify":
		return runVerify(rest[1:], stdout, stderr)
	case "packet":
		return runPacket(*repo, rest[1:], stdout, stderr)
	}
	return usageError(stderr, fmt.Sprintf("unknown command %q", rest[0]))
}

func usageError(stderr io.Writer, msg string) int {
	fmt.Fprintf(stderr, "sdlc: %s\n\n%s", msg, usage)
	return envelope.ExitUsage
}

// PluginRoot locates the plugin directory: the launcher's SDLC_PLUGIN_ROOT,
// or else the parent of the working directory, which is where "go -C tool
// run" leaves the process.
func PluginRoot() (string, error) {
	candidates := []string{os.Getenv("SDLC_PLUGIN_ROOT")}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Dir(wd), wd)
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(c, ".claude-plugin", "plugin.json")); err == nil {
			return c, nil
		}
	}
	return "", errors.New("cannot find the plugin directory; run the tool through scripts/sdlc or set SDLC_PLUGIN_ROOT")
}

// pluginVersion reads the version from the plugin's manifest.
func pluginVersion() (string, error) {
	root, err := PluginRoot()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(root, ".claude-plugin", "plugin.json"))
	if err != nil {
		return "", err
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.Version == "" {
		return "", errors.New("plugin manifest has no readable version")
	}
	return manifest.Version, nil
}

func runVersion(stdout, stderr io.Writer) int {
	v, err := pluginVersion()
	if err != nil {
		fmt.Fprintf(stderr, "sdlc: %v\n", err)
		return envelope.ExitError
	}
	fmt.Fprintln(stdout, v)
	return envelope.ExitOK
}

// projectDir resolves the project directory to an absolute path.
func projectDir(repo string) (string, error) {
	if repo == "" {
		repo = "."
	}
	return absFromCaller(repo)
}

// absFromCaller resolves a path against the directory the launcher was
// called from, which differs from the working directory under "go -C".
func absFromCaller(p string) (string, error) {
	if filepath.IsAbs(p) {
		return filepath.Clean(p), nil
	}
	if caller := os.Getenv("SDLC_CALLER_DIR"); caller != "" {
		return filepath.Join(caller, p), nil
	}
	return filepath.Abs(p)
}

func runCollect(globalRepo string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return usageError(stderr, "collect needs a collector name or \"all\"")
	}
	name := args[0]
	if name != "all" && !collect.Known(name) {
		return usageError(stderr, fmt.Sprintf("unknown collector %q", name))
	}
	fs := flag.NewFlagSet("collect", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", globalRepo, "")
	base := fs.String("base", "", "")
	head := fs.String("head", "", "")
	change := fs.String("change", "", "")
	skip := fs.String("skip", "", "")
	if err := fs.Parse(args[1:]); err != nil {
		return usageError(stderr, err.Error())
	}
	if fs.NArg() > 0 {
		return usageError(stderr, fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	if name != "all" && !collect.Ranged(name) && (*base != "" || *head != "") {
		return usageError(stderr, fmt.Sprintf("--base and --head do not apply to %q, which always inspects the working tree", name))
	}
	skipSet := map[string]bool{}
	if *skip != "" {
		if name != "all" {
			return usageError(stderr, "--skip only applies to \"collect all\"")
		}
		for _, s := range strings.Split(*skip, ",") {
			s = strings.TrimSpace(s)
			if !collect.Known(s) {
				return usageError(stderr, fmt.Sprintf("--skip: unknown collector %q", s))
			}
			skipSet[s] = true
		}
	}

	dir, err := projectDir(*repo)
	if err == nil {
		dir, err = gitx.TopLevel(dir)
	}
	if err != nil {
		// Not being able to find the repository is a collector error, not
		// a usage error: report it in the same shape as any other.
		if name == "all" {
			all := collect.All{SchemaVersion: 1, Notes: []string{}, Collectors: map[string]envelope.Envelope{}}
			for _, n := range collect.Names {
				all.Collectors[n] = envelope.Fail(n, err.Error())
			}
			envelope.Write(stdout, all)
			return envelope.ExitError
		}
		envelope.Write(stdout, envelope.Fail(name, err.Error()))
		return envelope.ExitError
	}
	opts := collect.Options{Repo: dir, Base: *base, Head: *head, Change: *change}

	if name == "all" {
		all := collect.RunAll(opts, skipSet)
		envelope.Write(stdout, all)
		return all.ExitCode()
	}
	env := collect.Run(name, opts)
	envelope.Write(stdout, env)
	return env.ExitCode()
}

func runInit(globalRepo string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", globalRepo, "")
	dryRun := fs.Bool("dry-run", false, "")
	scope := fs.String("scope", "", "")
	mdir := fs.String("marketplace-dir", "", "")
	mrepo := fs.String("marketplace-repo", "", "")
	ref := fs.String("ref", "", "")
	hook := fs.Bool("pre-push-hook", false, "")
	ciWorkflow := fs.Bool("ci-workflow", false, "")
	if err := fs.Parse(args); err != nil {
		return usageError(stderr, err.Error())
	}
	if fs.NArg() > 0 {
		return usageError(stderr, fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	if (*mdir == "") == (*mrepo == "") {
		return usageError(stderr, "give exactly one of --marketplace-dir or --marketplace-repo")
	}
	// A directory source is a path on this machine, so it belongs in the
	// git-ignored local settings and must never reach the committed file.
	if *scope == "" {
		*scope = "project"
		if *mdir != "" {
			*scope = "local"
		}
	}
	if *scope != "project" && *scope != "local" {
		return usageError(stderr, "--scope must be project or local")
	}
	if *mdir != "" && *scope == "project" {
		return usageError(stderr, "--marketplace-dir records a path on this machine and cannot be written at project scope; use --scope local, or --marketplace-repo for settings that are committed")
	}
	if *ref != "" && *mrepo == "" {
		return usageError(stderr, "--ref only applies with --marketplace-repo")
	}
	dir, err := projectDir(*repo)
	if err != nil {
		fmt.Fprintf(stderr, "sdlc: %v\n", err)
		return envelope.ExitError
	}
	root, err := PluginRoot()
	if err != nil {
		fmt.Fprintf(stderr, "sdlc: %v\n", err)
		return envelope.ExitError
	}
	opts := scaffold.Options{
		Repo: dir, TemplateDir: filepath.Join(root, "templates"), DryRun: *dryRun, Scope: *scope,
		MarketplaceRepo: *mrepo, Ref: *ref, PrePushHook: *hook, CIWorkflow: *ciWorkflow,
	}
	if *mdir != "" {
		abs, err := absFromCaller(*mdir)
		if err != nil {
			fmt.Fprintf(stderr, "sdlc: %v\n", err)
			return envelope.ExitError
		}
		opts.MarketplaceDir = abs
	}
	report, err := scaffold.Init(opts)
	if err != nil {
		fmt.Fprintf(stderr, "sdlc: %v\n", err)
		return envelope.ExitError
	}
	envelope.Write(stdout, report)
	if report.Failed() {
		return envelope.ExitError
	}
	return envelope.ExitOK
}

func runReview(globalRepo string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "show" {
		return runReviewShow(args[1:], stdout, stderr)
	}
	if len(args) == 0 || args[0] != "prepare" {
		return usageError(stderr, "review needs the subcommand \"prepare\" or \"show\"")
	}
	fs := flag.NewFlagSet("review prepare", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", globalRepo, "")
	base := fs.String("base", "", "")
	reviewers := fs.String("reviewers", "", "")
	skipChecks := fs.Bool("skip-checks", false, "")
	full := fs.Bool("full", false, "")
	after := fs.String("after", "", "")
	if err := fs.Parse(args[1:]); err != nil {
		return usageError(stderr, err.Error())
	}
	if fs.NArg() > 0 {
		return usageError(stderr, fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	if *full && *reviewers != "" {
		return usageError(stderr, review.ErrFullWithReviewers.Error())
	}
	var names []string
	if *reviewers != "" {
		chosen := map[string]bool{}
		for _, n := range strings.Split(*reviewers, ",") {
			n = strings.TrimSpace(n)
			if !findings.Known(n) {
				return usageError(stderr, fmt.Sprintf("--reviewers: unknown reviewer %q", n))
			}
			chosen[n] = true
		}
		// Keep the fixed order whatever order they were named in.
		for _, n := range findings.Reviewers {
			if chosen[n] {
				names = append(names, n)
			}
		}
	}
	dir, err := projectDir(*repo)
	if err == nil {
		dir, err = gitx.TopLevel(dir)
	}
	var root string
	if err == nil {
		root, err = PluginRoot()
	}
	if err != nil {
		fmt.Fprintf(stderr, "sdlc: %v\n", err)
		return envelope.ExitError
	}
	afterDir := ""
	if *after != "" {
		// A bare run ID names a run of this project; anything else is a path.
		afterDir = filepath.Join(dir, review.Dir, "runs", *after)
		if strings.ContainsAny(*after, `/\`) || !isDir(afterDir) {
			if afterDir, err = absFromCaller(*after); err != nil {
				fmt.Fprintf(stderr, "sdlc: %v\n", err)
				return envelope.ExitError
			}
		}
	}
	m, err := review.Prepare(review.PrepareOptions{
		Repo: dir, PluginRoot: root, Base: *base, Reviewers: names, Full: *full, SkipChecks: *skipChecks, After: afterDir,
	})
	if err != nil {
		fmt.Fprintf(stderr, "sdlc: %v\n", err)
		return envelope.ExitError
	}
	envelope.Write(stdout, m)
	return envelope.ExitOK
}

// runReviewShow prints the manifest of a prepared run.
func runReviewShow(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("review show", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.String("repo", "", "") // accepted for symmetry; the run records its repository
	run := fs.String("run", "", "")
	if err := fs.Parse(args); err != nil {
		return usageError(stderr, err.Error())
	}
	if fs.NArg() > 0 {
		return usageError(stderr, fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	if *run == "" {
		return usageError(stderr, "review show needs --run <dir>")
	}
	dir, err := absFromCaller(*run)
	if err == nil {
		var m *review.Manifest
		if m, err = review.LoadManifest(dir); err == nil {
			envelope.Write(stdout, m)
			return envelope.ExitOK
		}
	}
	fmt.Fprintf(stderr, "sdlc: %v\n", err)
	return envelope.ExitError
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func runFindings(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "validate" {
		return usageError(stderr, "findings needs the subcommand \"validate\"")
	}
	fs := flag.NewFlagSet("findings validate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.String("repo", "", "") // accepted for symmetry; the run records its repository
	run := fs.String("run", "", "")
	if err := fs.Parse(args[1:]); err != nil {
		return usageError(stderr, err.Error())
	}
	if fs.NArg() > 0 {
		return usageError(stderr, fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	if *run == "" {
		return usageError(stderr, "findings validate needs --run <dir>")
	}
	dir, err := absFromCaller(*run)
	if err != nil {
		fmt.Fprintf(stderr, "sdlc: %v\n", err)
		return envelope.ExitError
	}
	rep, err := review.Validate(dir)
	if err != nil {
		fmt.Fprintf(stderr, "sdlc: %v\n", err)
		return envelope.ExitError
	}
	envelope.Write(stdout, rep)
	if !rep.Valid {
		return envelope.ExitError
	}
	return envelope.ExitOK
}

// runVerify handles "verify prepare" and "verify validate".
func runVerify(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (args[0] != "prepare" && args[0] != "validate") {
		return usageError(stderr, "verify needs the subcommand \"prepare\" or \"validate\"")
	}
	fs := flag.NewFlagSet("verify "+args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.String("repo", "", "") // accepted for symmetry; the run records its repository
	run := fs.String("run", "", "")
	if err := fs.Parse(args[1:]); err != nil {
		return usageError(stderr, err.Error())
	}
	if fs.NArg() > 0 {
		return usageError(stderr, fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	if *run == "" {
		return usageError(stderr, "verify "+args[0]+" needs --run <dir>")
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "sdlc: %v\n", err)
		return envelope.ExitError
	}
	dir, err := absFromCaller(*run)
	if err != nil {
		return fail(err)
	}
	if args[0] == "prepare" {
		in, err := verify.Prepare(dir)
		if err != nil {
			return fail(err)
		}
		// The summary, not the input: the verifier reads the file.
		out := struct {
			RunID          string `json:"runId"`
			Input          string `json:"input"`
			Output         string `json:"output"`
			Findings       int    `json:"findings"`
			VerifierNeeded bool   `json:"verifierNeeded"`
			Note           string `json:"note"`
		}{in.RunID, filepath.Join(dir, filepath.FromSlash(verify.InputFile)), in.Output, len(in.Findings), len(in.Findings) > 0,
			"Start the verifier with the input path."}
		if len(in.Findings) == 0 {
			out.Note = "There is no important finding; the verifier need not run."
		}
		envelope.Write(stdout, out)
		return envelope.ExitOK
	}
	rep, err := verify.Validate(dir)
	if err != nil {
		return fail(err)
	}
	envelope.Write(stdout, rep)
	if !rep.OK() {
		return envelope.ExitError
	}
	return envelope.ExitOK
}

// runPacketComment prints the body of the pull request comment for a
// run, or for a commit that has no packet.
func runPacketComment(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("packet comment", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.String("repo", "", "") // accepted for symmetry; the run records its repository
	run := fs.String("run", "", "")
	commit := fs.String("plugin-commit", "", "")
	cost := fs.String("cost", "", "")
	duration := fs.String("duration-ms", "", "")
	failure := fs.String("failure", "", "")
	nothing := fs.Bool("nothing-to-review", false, "")
	head := fs.String("head", "", "")
	reason := fs.String("reason", "", "")
	if err := fs.Parse(args); err != nil {
		return usageError(stderr, err.Error())
	}
	if fs.NArg() > 0 {
		return usageError(stderr, fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	modes := 0
	for _, on := range []bool{*run != "", *failure != "", *nothing} {
		if on {
			modes++
		}
	}
	switch {
	case modes != 1:
		return usageError(stderr, "packet comment needs exactly one of --run <dir>, --failure <step> and --nothing-to-review")
	case *run == "" && *head == "":
		return usageError(stderr, "--failure and --nothing-to-review need --head <commit>")
	case *run != "" && (*head != "" || *reason != ""):
		return usageError(stderr, "--head and --reason do not apply with --run")
	case *reason != "" && *failure == "":
		return usageError(stderr, "--reason applies only with --failure")
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "sdlc: %v\n", err)
		return envelope.ExitError
	}
	meta := packet.Meta{PluginCommit: *commit}
	// An empty value means the caller could not tell, and is left out.
	if *cost != "" {
		v, err := strconv.ParseFloat(*cost, 64)
		if err != nil || v < 0 {
			return usageError(stderr, fmt.Sprintf("--cost: %q is not an amount", *cost))
		}
		meta.Cost = &v
	}
	if *duration != "" {
		v, err := strconv.ParseInt(*duration, 10, 64)
		if err != nil || v < 0 {
			return usageError(stderr, fmt.Sprintf("--duration-ms: %q is not a number of milliseconds", *duration))
		}
		meta.DurationMS = &v
	}
	var err error
	if meta.PluginVersion, err = pluginVersion(); err != nil {
		return fail(err)
	}
	var body string
	switch {
	case *failure != "":
		body, err = packet.FailureComment(*head, *failure, *reason, meta)
	case *nothing:
		body, err = packet.NothingComment(*head, meta)
	default:
		var dir string
		if dir, err = absFromCaller(*run); err == nil {
			body, err = packet.Comment(dir, meta)
		}
	}
	if err != nil {
		return fail(err)
	}
	fmt.Fprint(stdout, body)
	return envelope.ExitOK
}

func runPacket(globalRepo string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "comment" {
		return runPacketComment(args[1:], stdout, stderr)
	}
	if len(args) == 0 || (args[0] != "render" && args[0] != "check") {
		return usageError(stderr, "packet needs the subcommand \"render\", \"comment\" or \"check\"")
	}
	fs := flag.NewFlagSet("packet "+args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", globalRepo, "")
	run := fs.String("run", "", "")
	if err := fs.Parse(args[1:]); err != nil {
		return usageError(stderr, err.Error())
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "sdlc: %v\n", err)
		return envelope.ExitError
	}

	if args[0] == "render" {
		if fs.NArg() > 0 {
			return usageError(stderr, fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
		}
		if *run == "" {
			return usageError(stderr, "packet render needs --run <dir>")
		}
		dir, err := absFromCaller(*run)
		if err != nil {
			return fail(err)
		}
		_, md, err := packet.Write(dir)
		if err != nil {
			return fail(fmt.Errorf("no packet was written: %w", err))
		}
		fmt.Fprint(stdout, md)
		return envelope.ExitOK
	}

	if *run != "" {
		return usageError(stderr, "--run does not apply to packet check")
	}
	if fs.NArg() > 1 {
		return usageError(stderr, fmt.Sprintf("unexpected argument %q", fs.Arg(1)))
	}
	commit := "HEAD"
	if fs.NArg() == 1 {
		commit = fs.Arg(0)
	}
	dir, err := projectDir(*repo)
	if err == nil {
		dir, err = gitx.TopLevel(dir)
	}
	if err != nil {
		return fail(err)
	}
	match, tree, skipped, err := packet.ForCommit(dir, commit)
	if err != nil {
		return fail(err)
	}
	for _, s := range skipped {
		fmt.Fprintf(stderr, "warning: cannot read %s: %v\n", s.Path, s.Err)
	}
	name := commit
	if out, err := gitx.Run(dir, "rev-parse", "--short", commit+"^{commit}"); err == nil {
		name = strings.TrimSpace(out)
	}
	if match == nil {
		return fail(fmt.Errorf("commit %s has no packet: no packet under %s/ was rendered for its tree (%.7s). Run /sdlc-review:packet on that state and commit it unchanged", name, review.Dir, tree))
	}
	fmt.Fprintf(stdout, "commit %s has a packet: %s (round %d, %s)\n", name, match.Path, match.Round, match.Outcome)
	return envelope.ExitOK
}
