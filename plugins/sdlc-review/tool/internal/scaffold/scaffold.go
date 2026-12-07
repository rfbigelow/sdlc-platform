// Package scaffold writes the review platform's footprint into a project.
// Every write is deterministic and idempotent; nothing an owner already
// wrote is replaced.
package scaffold

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"sdlc/internal/config"
	"sdlc/internal/gitx"
)

const (
	Marketplace = "sdlc-platform"
	Plugin      = "sdlc-review"
	PluginID    = Plugin + "@" + Marketplace
	ignoreEntry = ".review/"

	projectSettings = ".claude/settings.json"
	localSettings   = ".claude/settings.local.json"
)

// Options controls one scaffolding run.
type Options struct {
	Repo        string // project directory
	TemplateDir string // the plugin's templates directory
	DryRun      bool
	Scope       string // "project" or "local"

	// Exactly one marketplace source is set.
	MarketplaceDir  string // absolute path to a local marketplace
	MarketplaceRepo string // GitHub owner/repo
	Ref             string // optional pin for MarketplaceRepo

	// PrePushHook asks for the git pre-push hook. It changes how the
	// owner's own pushes behave, so it is never installed by default.
	PrePushHook bool

	// CIWorkflow asks for the workflow that calls the platform's packet
	// workflow on pull requests. Workflow files run with the repository's
	// secrets, so it is never written by default.
	CIWorkflow bool
}

// Action is what happened, or would happen, to one footprint file.
type Action string

const (
	Created   Action = "created"
	Updated   Action = "updated"
	Unchanged Action = "unchanged"
	Skipped   Action = "skipped"
)

// FileReport is one footprint file's outcome.
type FileReport struct {
	Path   string `json:"path"`
	Action Action `json:"action"`
	Reason string `json:"reason,omitempty"`
}

// Report is the JSON document "sdlc init" prints.
type Report struct {
	Repo     string       `json:"repo"`
	DryRun   bool         `json:"dryRun"`
	Scope    string       `json:"scope"`
	Files    []FileReport `json:"files"`
	OpenSpec struct {
		Present bool   `json:"present"`
		Note    string `json:"note,omitempty"`
	} `json:"openspec"`
	// Notes are things the owner still has to do by hand.
	Notes []string `json:"notes"`
	// InstallCommands register the marketplace and install the plugin.
	// Enabling a plugin in settings does not install it, so these are
	// needed wherever it is not installed yet; InstallNote says where
	// that is for the chosen scope.
	InstallCommands []string `json:"installCommands"`
	InstallNote     string   `json:"installNote"`
}

// Failed reports whether any file was skipped, which only happens when
// something is wrong with an existing file.
func (r Report) Failed() bool {
	for _, f := range r.Files {
		if f.Action == Skipped {
			return true
		}
	}
	return false
}

// Init scaffolds the project. It returns an error, having written nothing,
// when the directory is not inside a git repository.
func Init(o Options) (Report, error) {
	top, err := gitx.TopLevel(o.Repo)
	if err != nil {
		return Report{}, fmt.Errorf("%v; nothing was written", err)
	}
	o.Repo = top
	r := Report{Repo: top, DryRun: o.DryRun, Scope: o.Scope, Notes: []string{}}

	r.Files = append(r.Files, o.settings())
	cfgReport, cfgNotes := o.config()
	r.Files = append(r.Files, cfgReport)
	r.Notes = append(r.Notes, cfgNotes...)
	r.Files = append(r.Files, o.copyTemplate("REVIEW.md", "REVIEW.md"))
	r.Files = append(r.Files, o.gitignore())
	rule := o.doneRule()
	r.Files = append(r.Files, rule)
	if rule.Action == Created || rule.Action == Updated {
		r.Notes = append(r.Notes, "CLAUDE.md now tells a session to run /sdlc-review:packet before reporting a change complete. A session asks before it runs the skill; to let it run without asking, add \"Skill("+Plugin+":packet)\" to permissions.allow in your Claude Code settings.")
	}
	if o.PrePushHook {
		r.Files = append(r.Files, o.prePushHook())
	}
	if o.CIWorkflow {
		wf := o.ciWorkflow()
		r.Files = append(r.Files, wf)
		if wf.Action == Created {
			r.Notes = append(r.Notes, "The workflow needs the Actions secret "+TokenSecret+" in this repository. Create a token with `claude setup-token` and store it with `gh secret set "+TokenSecret+"`. Review "+ciWorkflowFile+" before committing it: it runs on every pull request push.")
		}
	}

	if st, err := os.Stat(filepath.Join(top, "openspec")); err == nil && st.IsDir() {
		r.OpenSpec.Present = true
	} else {
		r.OpenSpec.Note = "This project has no openspec/ directory. Run `openspec init` if you want review packets to check changes against specs; it was not created for you."
		r.Notes = append(r.Notes, r.OpenSpec.Note)
	}

	source := o.MarketplaceDir
	if o.MarketplaceRepo != "" {
		source = o.MarketplaceRepo
		if o.Ref != "" {
			source += "#" + o.Ref
		}
	}
	r.InstallCommands = []string{
		fmt.Sprintf("claude plugin marketplace add %s --scope %s", shellQuote(source), o.Scope),
		fmt.Sprintf("claude plugin install %s --scope %s", PluginID, o.Scope),
	}
	if o.Scope == "local" {
		r.InstallNote = "Local settings apply to this checkout on this machine only. If the plugin is already installed for this project, as it is when this ran from the plugin's own init-project command, nothing more is needed. Otherwise run installCommands here once."
	} else {
		r.InstallNote = "These settings are committed, so they enable the plugin for every clone of the project, but they do not install it. Each other machine or clone needs installCommands once. Nothing more is needed where the plugin is already installed."
	}
	return r, nil
}

func shellQuote(s string) string {
	if !strings.ContainsAny(s, " \t'\"$&;()<>|*?[]{}~`\\") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func (o Options) write(rel string, data []byte) error {
	if o.DryRun {
		return nil
	}
	full := filepath.Join(o.Repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o644)
}

// read returns a project file's contents; exists is false when it is absent.
func (o Options) read(rel string) (data []byte, exists bool, err error) {
	data, err = os.ReadFile(filepath.Join(o.Repo, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	return data, err == nil, err
}

func skipped(rel string, err error) FileReport {
	return FileReport{Path: rel, Action: Skipped, Reason: err.Error()}
}

// settings adds the marketplace and plugin enablement entries to the
// settings file for the chosen scope, leaving everything else as it was.
func (o Options) settings() FileReport {
	rel := projectSettings
	if o.Scope == "local" {
		rel = localSettings
	}
	data, exists, err := o.read(rel)
	if err != nil {
		return skipped(rel, err)
	}
	root := newObject()
	if exists && len(bytes.TrimSpace(data)) > 0 {
		if root, err = parseObject(data); err != nil {
			return skipped(rel, fmt.Errorf("not valid JSON, left untouched: %v", err))
		}
	}

	var source map[string]string
	if o.MarketplaceDir != "" {
		source = map[string]string{"source": "directory", "path": o.MarketplaceDir}
	} else {
		source = map[string]string{"source": "github", "repo": o.MarketplaceRepo}
		if o.Ref != "" {
			source["ref"] = o.Ref
		}
	}
	markets, err := root.child("extraKnownMarketplaces")
	if err != nil {
		return skipped(rel, fmt.Errorf("left untouched: %v", err))
	}
	plugins, err := root.child("enabledPlugins")
	if err != nil {
		return skipped(rel, fmt.Errorf("left untouched: %v", err))
	}
	// Keep any other fields the owner set on the marketplace entry.
	entry, err := markets.child(Marketplace)
	if err != nil {
		entry = newObject()
	}
	c1, _ := entry.set("source", orderedSource(source))
	c2, _ := markets.set(Marketplace, entry)
	c3, _ := plugins.set(PluginID, true)
	if exists && !c1 && !c2 && !c3 {
		return FileReport{Path: rel, Action: Unchanged}
	}
	root.set("extraKnownMarketplaces", markets)
	root.set("enabledPlugins", plugins)
	out, err := root.indent()
	if err != nil {
		return skipped(rel, err)
	}
	if err := o.write(rel, out); err != nil {
		return skipped(rel, err)
	}
	if exists {
		return FileReport{Path: rel, Action: Updated, Reason: "added the " + Marketplace + " marketplace and enabled " + PluginID}
	}
	return FileReport{Path: rel, Action: Created}
}

// orderedSource renders a marketplace source with "source" first.
func orderedSource(m map[string]string) *object {
	o := newObject()
	for _, k := range []string{"source", "repo", "path", "ref"} {
		if v, ok := m[k]; ok {
			o.set(k, v)
		}
	}
	return o
}

// config writes .sdlc/config.json from the template, filling in check
// commands and test patterns inferred from the project.
func (o Options) config() (FileReport, []string) {
	rel := config.RelPath
	if _, exists, err := o.read(rel); err != nil {
		return skipped(rel, err), nil
	} else if exists {
		return FileReport{Path: rel, Action: Unchanged, Reason: "already present; never overwritten"}, nil
	}
	tmpl, err := os.ReadFile(filepath.Join(o.TemplateDir, "config.json"))
	if err != nil {
		return skipped(rel, fmt.Errorf("template: %v", err)), nil
	}
	cfg, err := config.Parse(tmpl)
	if err != nil {
		return skipped(rel, fmt.Errorf("template: %v", err)), nil
	}
	var notes []string
	cfg.Checks, cfg.TestPatterns = o.infer()
	if cfg.TestPatterns == nil {
		cfg.TestPatterns = []string{}
	}
	var missing []string
	for name, cmd := range map[string]string{"build": cfg.Checks.Build, "test": cfg.Checks.Test, "lint": cfg.Checks.Lint} {
		if cmd == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sortStrings(missing)
		notes = append(notes, fmt.Sprintf("No %s command was detected. Fill in checks in %s.", strings.Join(missing, ", "), rel))
	}
	if len(cfg.TestPatterns) == 0 {
		notes = append(notes, fmt.Sprintf("No test-file convention was detected. Fill in testPatterns in %s.", rel))
	}
	notes = append(notes, fmt.Sprintf("Review protectedPaths in %s: it starts with secrets and CI workflow patterns only.", rel))

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cfg); err != nil {
		return skipped(rel, err), nil
	}
	if err := o.write(rel, buf.Bytes()); err != nil {
		return skipped(rel, err), nil
	}
	return FileReport{Path: rel, Action: Created}, notes
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

var makeTarget = regexp.MustCompile(`(?m)^(build|test|lint)\s*:([^=]|$)`)

// infer detects check commands and test patterns from project conventions:
// Makefile targets first, then Go modules, then package.json scripts.
func (o Options) infer() (config.Checks, []string) {
	var c config.Checks
	var patterns []string
	set := func(dst *string, v string) {
		if *dst == "" {
			*dst = v
		}
	}
	if data, ok, _ := o.read("Makefile"); ok {
		for _, m := range makeTarget.FindAllSubmatch(data, -1) {
			switch string(m[1]) {
			case "build":
				set(&c.Build, "make build")
			case "test":
				set(&c.Test, "make test")
			case "lint":
				set(&c.Lint, "make lint")
			}
		}
	}
	if _, ok, _ := o.read("go.mod"); ok {
		set(&c.Build, "go build ./...")
		set(&c.Test, "go test ./...")
		patterns = append(patterns, "**/*_test.go")
	}
	if data, ok, _ := o.read("package.json"); ok {
		var pkg struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(data, &pkg) == nil {
			for _, s := range []struct {
				name string
				dst  *string
			}{{"build", &c.Build}, {"test", &c.Test}, {"lint", &c.Lint}} {
				if _, ok := pkg.Scripts[s.name]; ok {
					set(s.dst, "npm run "+s.name)
				}
			}
		}
		patterns = append(patterns, "**/*.test.*", "**/*.spec.*", "**/__tests__/**")
	}
	return c, patterns
}

// copyTemplate creates a project file from a template unless it exists.
func (o Options) copyTemplate(template, rel string) FileReport {
	if _, exists, err := o.read(rel); err != nil {
		return skipped(rel, err)
	} else if exists {
		return FileReport{Path: rel, Action: Unchanged, Reason: "already present; never overwritten"}
	}
	data, err := os.ReadFile(filepath.Join(o.TemplateDir, template))
	if err != nil {
		return skipped(rel, fmt.Errorf("template: %v", err))
	}
	if err := o.write(rel, data); err != nil {
		return skipped(rel, err)
	}
	return FileReport{Path: rel, Action: Created}
}

// ignored reports whether git already ignores a path, by any ignore file.
func (o Options) ignored(rel string) bool {
	_, err := gitx.Run(o.Repo, "check-ignore", "-q", rel)
	return err == nil
}

// gitignore makes sure local review output, and at local scope the local
// settings file, are ignored.
func (o Options) gitignore() FileReport {
	const rel = ".gitignore"
	data, exists, err := o.read(rel)
	if err != nil {
		return skipped(rel, err)
	}
	var add, added []string
	hasReview := false
	for _, line := range strings.Split(string(data), "\n") {
		switch strings.TrimSpace(line) {
		case ".review", ".review/", "/.review", "/.review/":
			hasReview = true
		}
	}
	if !hasReview {
		add = append(add, "# Local review packets (sdlc-review)", ignoreEntry)
		added = append(added, ignoreEntry)
	}
	// Local settings hold this machine's marketplace path. If nothing
	// ignores the file yet, it would be committed by the next "git add".
	if o.Scope == "local" && !o.ignored(localSettings) {
		add = append(add, "# Machine-local Claude Code settings", localSettings)
		added = append(added, localSettings)
	}
	if len(add) == 0 {
		return FileReport{Path: rel, Action: Unchanged}
	}
	var out []byte
	out = append(out, data...)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	if len(out) > 0 {
		out = append(out, '\n')
	}
	out = append(out, strings.Join(add, "\n")+"\n"...)
	if err := o.write(rel, out); err != nil {
		return skipped(rel, err)
	}
	if exists {
		return FileReport{Path: rel, Action: Updated, Reason: "added " + strings.Join(added, " and ")}
	}
	return FileReport{Path: rel, Action: Created}
}

const (
	claudeFile = "CLAUDE.md"
	// The "done" rule lives between these markers. Everything outside
	// them belongs to the owner and is never changed.
	ruleStart = "<!-- sdlc-review:done-rule:start -->"
	ruleEnd   = "<!-- sdlc-review:done-rule:end -->"
)

// doneRule adds the marked "done" section to CLAUDE.md, or replaces the
// text between its markers when that differs from the template.
func (o Options) doneRule() FileReport {
	tmpl, err := os.ReadFile(filepath.Join(o.TemplateDir, "done-rule.md"))
	if err != nil {
		return skipped(claudeFile, fmt.Errorf("template: %v", err))
	}
	section := ruleStart + "\n" + strings.TrimSpace(string(tmpl)) + "\n" + ruleEnd
	data, exists, err := o.read(claudeFile)
	if err != nil {
		return skipped(claudeFile, err)
	}
	if !exists {
		if err := o.write(claudeFile, []byte(section+"\n")); err != nil {
			return skipped(claudeFile, err)
		}
		return FileReport{Path: claudeFile, Action: Created, Reason: "holds only the sdlc-review \"done\" section"}
	}
	text := string(data)
	starts, ends := strings.Count(text, ruleStart), strings.Count(text, ruleEnd)
	i, j := strings.Index(text, ruleStart), strings.Index(text, ruleEnd)
	var out string
	var reason string
	switch {
	case starts == 0 && ends == 0:
		out = text
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		if out != "" {
			out += "\n"
		}
		out += section + "\n"
		reason = "appended the sdlc-review \"done\" section; nothing else was changed"
	case starts == 1 && ends == 1 && i < j:
		if text[i:j+len(ruleEnd)] == section {
			return FileReport{Path: claudeFile, Action: Unchanged}
		}
		out = text[:i] + section + text[j+len(ruleEnd):]
		reason = "replaced the outdated sdlc-review \"done\" section; nothing else was changed"
	default:
		// A lone or repeated marker means the section was edited by
		// hand; guessing where it ends could delete the owner's text.
		return skipped(claudeFile, fmt.Errorf("the sdlc-review markers are not one start followed by one end (found %d start, %d end); fix or remove them by hand, left untouched", starts, ends))
	}
	if err := o.write(claudeFile, []byte(out)); err != nil {
		return skipped(claudeFile, err)
	}
	return FileReport{Path: claudeFile, Action: Updated, Reason: reason}
}

// TokenSecret is the Actions secret the packet workflow authenticates
// Claude Code with.
const TokenSecret = "CLAUDE_CODE_OAUTH_TOKEN"

const ciWorkflowFile = ".github/workflows/sdlc-packet.yml"

// What may be written into the workflow file as a repository and a ref.
var (
	repoName = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	refName  = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$`)
)

// ciWorkflow writes the workflow that calls the platform's packet
// workflow at the given ref. An existing file is never replaced, whatever
// it holds: a workflow is the owner's to edit.
func (o Options) ciWorkflow() FileReport {
	switch {
	case o.MarketplaceRepo == "" || o.Ref == "":
		return skipped(ciWorkflowFile, errors.New("not written: the workflow calls the platform at a fixed version, so it needs --marketplace-repo <owner/repo> and --ref <tag>"))
	case !repoName.MatchString(o.MarketplaceRepo):
		return skipped(ciWorkflowFile, fmt.Errorf("not written: %q is not an owner/repo name", o.MarketplaceRepo))
	case !refName.MatchString(o.Ref):
		return skipped(ciWorkflowFile, fmt.Errorf("not written: %q cannot be used as a ref in a workflow file", o.Ref))
	}
	full := filepath.Join(o.Repo, filepath.FromSlash(ciWorkflowFile))
	if _, err := os.Lstat(full); err == nil {
		return FileReport{Path: ciWorkflowFile, Action: Unchanged, Reason: "already present; left as it is. To call a different version, edit the ref in it by hand"}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return skipped(ciWorkflowFile, err)
	}
	tmpl, err := os.ReadFile(filepath.Join(o.TemplateDir, "sdlc-packet.yml"))
	if err != nil {
		return skipped(ciWorkflowFile, fmt.Errorf("template: %v", err))
	}
	out := strings.ReplaceAll(string(tmpl), "{{REPO}}", o.MarketplaceRepo)
	out = strings.ReplaceAll(out, "{{REF}}", o.Ref)
	// What is left in double braces must be a GitHub expression.
	if strings.Contains(strings.ReplaceAll(out, "${{", ""), "{{") {
		return skipped(ciWorkflowFile, errors.New("template: the workflow template has a placeholder this version does not fill"))
	}
	if err := o.write(ciWorkflowFile, []byte(out)); err != nil {
		return skipped(ciWorkflowFile, err)
	}
	return FileReport{Path: ciWorkflowFile, Action: Created, Reason: fmt.Sprintf("calls %s/.github/workflows/packet.yml@%s on every pull request push", o.MarketplaceRepo, o.Ref)}
}

// hookMarker is the line that marks a pre-push hook as written by this
// tool. Only a hook that carries it is ever replaced.
const hookMarker = "# sdlc-review:pre-push"

// prePushHook installs the pre-push hook where git reads hooks from.
func (o Options) prePushHook() FileReport {
	rel := ".git/hooks/pre-push"
	out, err := gitx.Run(o.Repo, "rev-parse", "--git-path", "hooks")
	if err != nil {
		return skipped(rel, err)
	}
	// Relative to the repository unless core.hooksPath or a worktree
	// puts the hooks elsewhere.
	rel = filepath.ToSlash(filepath.Join(strings.TrimSpace(out), "pre-push"))
	full := rel
	if !filepath.IsAbs(full) {
		full = filepath.Join(o.Repo, filepath.FromSlash(rel))
	}
	tmpl, err := os.ReadFile(filepath.Join(o.TemplateDir, "pre-push"))
	if err != nil {
		return skipped(rel, fmt.Errorf("template: %v", err))
	}
	if !bytes.Contains(tmpl, []byte(hookMarker)) {
		return skipped(rel, errors.New("template: the hook template has lost its marker line"))
	}
	action := Created
	existing, err := os.ReadFile(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return skipped(rel, err)
	case !bytes.Contains(existing, []byte(hookMarker)):
		return skipped(rel, errors.New("not installed: a pre-push hook that sdlc-review did not write is already there, and it was left untouched. To have both, call the check from that hook yourself; the script is templates/pre-push in the plugin"))
	case bytes.Equal(existing, tmpl):
		// The content is right; make sure git can run it.
		if info, err := os.Stat(full); err == nil && info.Mode()&0o111 != 0 {
			return FileReport{Path: rel, Action: Unchanged}
		}
		action = Updated
	default:
		action = Updated
	}
	if !o.DryRun {
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return skipped(rel, err)
		}
		if err := os.WriteFile(full, tmpl, 0o755); err != nil {
			return skipped(rel, err)
		}
		if err := os.Chmod(full, 0o755); err != nil {
			return skipped(rel, err)
		}
	}
	reason := "git pre-push hook: refuses a push whose branch tip has no review packet (bypass with git push --no-verify)"
	if action == Updated {
		reason = "replaced an older sdlc-review pre-push hook"
	}
	return FileReport{Path: rel, Action: action, Reason: reason}
}
