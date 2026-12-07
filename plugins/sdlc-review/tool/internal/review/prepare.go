package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"sdlc/internal/collect"
	"sdlc/internal/config"
	"sdlc/internal/envelope"
	"sdlc/internal/findings"
	"sdlc/internal/gitx"
	"sdlc/internal/glob"
)

// ErrNothingToReview means the working tree does not differ from the base.
var ErrNothingToReview = errors.New("nothing to review: the working tree has no differences from the base")

// ErrFullWithReviewers means a full run was asked for with a reviewer
// list; a full run always has every core reviewer.
var ErrFullWithReviewers = errors.New("--full runs every reviewer and cannot be combined with --reviewers")

// PrepareOptions are the inputs to Prepare.
type PrepareOptions struct {
	Repo       string   // repository root
	PluginRoot string   // where the reference documents are copied from
	Base       string   // "" means the default branch
	Reviewers  []string // empty means all
	// Full prepares a full run: all reviewers, and a packet that is
	// verified and carries a tier. It excludes Reviewers.
	Full       bool
	SkipChecks bool
	// After is the directory of the run this one is a re-review of, or ""
	// for a first review.
	After   string
	Now     time.Time     // zero means the current time
	Timeout time.Duration // overrides the configured check timeout when set
}

// Prepare writes a new run directory and returns its manifest. It creates
// nothing when there is nothing to review.
func Prepare(o PrepareOptions) (*Manifest, error) {
	// The earlier run is checked before anything is written, so a refused
	// round leaves no run directory behind.
	if o.Full && len(o.Reviewers) > 0 {
		return nil, ErrFullWithReviewers
	}
	prev, err := previous(o)
	if err != nil {
		return nil, err
	}
	rng, err := gitx.ResolveRange(o.Repo, o.Base, "")
	if err != nil {
		return nil, err
	}
	files, err := gitx.ChangedFiles(o.Repo, rng)
	if err != nil {
		return nil, err
	}
	changed := []gitx.FileChange{}
	for _, f := range files {
		if !underReviewDir(f.Path) {
			changed = append(changed, f)
		}
	}
	if len(changed) == 0 {
		return nil, ErrNothingToReview
	}
	head, err := gitx.Run(o.Repo, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	head = strings.TrimSpace(head)

	names := o.Reviewers
	if len(names) == 0 {
		names = findings.Reviewers
	}

	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()
	runsDir := filepath.Join(o.Repo, Dir, "runs")
	if err := os.MkdirAll(runsDir, 0o755); err != nil {
		return nil, err
	}
	base := now.Format("20060102T150405Z") + "-" + short(head)
	id, runDir := base, ""
	for n := 2; ; n++ {
		runDir = filepath.Join(runsDir, id)
		err := os.Mkdir(runDir, 0o755)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			return nil, err
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
	// A bundle that could not be completed must not be left looking like
	// a run.
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(runDir)
		}
	}()
	if err := os.Mkdir(filepath.Join(runDir, FindingsDir), 0o755); err != nil {
		return nil, err
	}

	m := &Manifest{
		SchemaVersion: 1, RunID: id, CreatedAt: now.Format(time.RFC3339),
		Repo: o.Repo, RunDir: runDir, Branch: gitx.CurrentBranch(o.Repo),
		Range: Range{
			BaseRef: rng.BaseRef, Base: rng.Base, MergeBase: rng.MergeBase,
			Head: gitx.Worktree, HeadCommit: head,
		},
		FactsPath: filepath.Join(runDir, FactsFile), ChecksSkipped: o.SkipChecks,
		DiffPath: filepath.Join(runDir, DiffFile), ChangedFiles: changed,
		OpenSpec: OpenSpec{LivingSpecs: []string{}},
		Notes:    []string{},
		Round:    1,
		Full:     o.Full,
	}
	if prev != nil {
		m.Round, m.PreviousRun = prev.RoundOf()+1, &prev.RunID
	}
	for _, n := range names {
		m.Reviewers = append(m.Reviewers, Reviewer{Name: n, Output: filepath.Join(runDir, FindingsDir, n+".json")})
	}
	// The reference documents are copied into the run, so that a reviewer
	// reads nothing outside the project and the run records the policy it
	// was reviewed under.
	refDir := filepath.Join(runDir, ReferenceDir)
	if err := os.Mkdir(refDir, 0o755); err != nil {
		return nil, err
	}
	for name, dst := range map[string]*string{
		"review-policy.md":    &m.Reference.ReviewPolicy,
		"findings-format.md":  &m.Reference.FindingsFormat,
		"reading-openspec.md": &m.Reference.ReadingOpenSpec,
	} {
		data, err := os.ReadFile(filepath.Join(o.PluginRoot, ReferenceDir, name))
		if err != nil {
			return nil, fmt.Errorf("the plugin's reference document is missing: %w", err)
		}
		*dst = filepath.Join(refDir, name)
		if err := os.WriteFile(*dst, data, 0o644); err != nil {
			return nil, err
		}
	}
	if p := filepath.Join(o.Repo, "REVIEW.md"); isFile(p) {
		m.ProjectPolicy = &p
	}

	diff, err := gitx.Run(o.Repo, "diff", "--no-color", "--no-ext-diff", "-M", rng.MergeBase)
	if err != nil {
		return nil, err
	}
	m.DiffBytes = len(diff)
	if err := os.WriteFile(m.DiffPath, []byte(diff), 0o644); err != nil {
		return nil, err
	}
	untracked := 0
	for _, f := range changed {
		if f.Untracked {
			untracked++
		}
	}
	if untracked > 0 {
		m.Notes = append(m.Notes, fmt.Sprintf("%d changed file(s) are untracked and so are not in diff.patch; read them in place.", untracked))
	}

	skip := map[string]bool{}
	if o.SkipChecks {
		skip["checks"] = true
		m.Notes = append(m.Notes, "Build, test and lint were not run (--skip-checks); their results cannot be cited.")
	}
	all := collect.RunAll(collect.Options{Repo: o.Repo, Base: o.Base, CheckTimeout: o.Timeout}, skip)
	if err := writeJSON(m.FactsPath, all); err != nil {
		return nil, err
	}
	for _, n := range collect.Names {
		if e := all.Collectors[n]; e.Status != envelope.OK && !(n == "checks" && o.SkipChecks) {
			m.Notes = append(m.Notes, fmt.Sprintf("Collector %q is %s: %s", n, e.Status, e.Reason))
		}
	}
	// The diff collector's list is the same files with test files marked,
	// which the raw listing cannot know.
	if facts, ok := all.Collectors["diff"].Facts.(collect.DiffFacts); ok {
		marked := map[string]bool{}
		for _, f := range facts.Files {
			marked[f.Path] = f.Test
		}
		for i := range m.ChangedFiles {
			m.ChangedFiles[i].Test = marked[m.ChangedFiles[i].Path]
		}
	}
	if err := fillOpenSpec(m, all.Collectors["openspec"]); err != nil {
		return nil, err
	}

	fp, err := TakeFingerprint(o.Repo)
	if err != nil {
		return nil, err
	}
	fp.Bundle = hashBundle(runDir)
	m.Fingerprint = FingerprintRef{Head: fp.Head, Hash: fp.Hash()}
	if err := writeJSON(filepath.Join(runDir, FingerprintFile), fp); err != nil {
		return nil, err
	}
	// Taken last, with the fingerprint, so that both describe the tree
	// the reviewers will read (the checks may have written files).
	if m.ReviewedTree, err = gitx.WorktreeTree(o.Repo, filepath.Join(runDir, "index.tmp"), Dir); err != nil {
		return nil, fmt.Errorf("cannot record the reviewed tree: %w", err)
	}
	if prev != nil {
		edited, note := testsEdited(o.Repo, prev.ReviewedTree, m.ReviewedTree)
		m.TestsEditedSincePrevious = edited
		if note != "" {
			m.Notes = append(m.Notes, note)
		}
	}
	if err := writeJSON(filepath.Join(runDir, ManifestFile), m); err != nil {
		return nil, err
	}
	ok = true
	return m, nil
}

// ErrRoundCap means the change has had every review the fix loop allows.
var ErrRoundCap = errors.New("fix-round cap reached (2 fix rounds); hand the change to the owner")

// previous loads and checks the run named by After. It returns nil for a
// first review.
func previous(o PrepareOptions) (*Manifest, error) {
	if o.After == "" {
		return nil, nil
	}
	prev, err := LoadManifest(o.After)
	if err != nil {
		return nil, fmt.Errorf("--after: %w", err)
	}
	if !sameDir(prev.Repo, o.Repo) {
		return nil, fmt.Errorf("--after: run %s belongs to another repository (%s)", prev.RunID, prev.Repo)
	}
	if !isFile(filepath.Join(o.After, ReportFile)) {
		return nil, fmt.Errorf("--after: run %s has not been validated; run \"sdlc findings validate\" on it first", prev.RunID)
	}
	if prev.Round < 1 {
		return nil, fmt.Errorf("--after: run %s records no round (it was prepared by an earlier version of the plugin); start a new review without --after", prev.RunID)
	}
	if prev.RoundOf() >= MaxRounds {
		return nil, ErrRoundCap
	}
	return prev, nil
}

func sameDir(a, b string) bool {
	if ra, err := filepath.EvalSymlinks(a); err == nil {
		a = ra
	}
	if rb, err := filepath.EvalSymlinks(b); err == nil {
		b = rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// testsEdited lists the test files that differ between two reviewed
// trees, sorted. It returns nil and a note when that cannot be computed.
func testsEdited(repo, before, after string) ([]string, string) {
	const prefix = "Tests edited since the previous round were not computed: "
	cfg, err := config.Load(repo)
	switch {
	case errors.Is(err, config.ErrNotFound):
		return nil, prefix + "the project configures no test patterns."
	case err != nil:
		return nil, prefix + fmt.Sprintf("the project's configuration (%s) could not be loaded: %v.", config.RelPath, err)
	case len(cfg.TestPatterns) == 0:
		return nil, prefix + "the project configures no test patterns."
	}
	if before == "" {
		return nil, prefix + "the previous run recorded no reviewed tree."
	}
	out, err := gitx.Run(repo, "diff", "--name-only", "-z", "--no-renames", before, after)
	if err != nil {
		return nil, prefix + err.Error()
	}
	edited := []string{}
	for _, p := range strings.Split(out, "\x00") {
		if _, test := glob.First(cfg.TestPatterns, p); p != "" && test {
			edited = append(edited, p)
		}
	}
	sort.Strings(edited)
	return edited, ""
}

func underReviewDir(p string) bool { return p == Dir || strings.HasPrefix(p, Dir+"/") }

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// fillOpenSpec records the OpenSpec root, the resolved change's artifacts
// and the living specs, taking the root and change from the collector.
func fillOpenSpec(m *Manifest, env envelope.Envelope) error {
	if env.Status != envelope.OK {
		return nil
	}
	// The envelope may hold the typed facts or, after a round trip, a map.
	raw, err := json.Marshal(env.Facts)
	if err != nil {
		return err
	}
	var facts collect.OpenSpecFacts
	if err := json.Unmarshal(raw, &facts); err != nil {
		return err
	}
	if facts.Root == "" {
		return nil
	}
	root := filepath.Join(facts.Root, "openspec")
	m.OpenSpec.Root = &root
	living, err := specFiles(filepath.Join(root, "specs"))
	if err != nil {
		return err
	}
	m.OpenSpec.LivingSpecs = living
	if facts.Change == nil {
		return nil
	}
	dir := filepath.Join(root, "changes", facts.Change.ID)
	ch := &Change{ID: facts.Change.ID, Dir: dir}
	for name, dst := range map[string]**string{"proposal.md": &ch.Proposal, "design.md": &ch.Design, "tasks.md": &ch.Tasks} {
		if p := filepath.Join(dir, name); isFile(p) {
			*dst = &p
		}
	}
	if ch.Specs, err = specFiles(filepath.Join(dir, "specs")); err != nil {
		return err
	}
	m.OpenSpec.Change = ch
	return nil
}

// specFiles lists every spec.md beneath dir, sorted. A missing directory
// has none.
func specFiles(dir string) ([]string, error) {
	out := []string{}
	err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) && p == dir {
				return filepath.SkipAll
			}
			return err
		}
		if !e.IsDir() && e.Name() == "spec.md" {
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}
