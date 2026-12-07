// Package review prepares the bundle a review run reads and checks the
// findings documents the reviewers write into it.
package review

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"sdlc/internal/gitx"
)

// Dir is the project directory every review run writes under.
const Dir = ".review"

// Files in a run directory.
const (
	ManifestFile    = "manifest.json"
	FactsFile       = "facts.json"
	DiffFile        = "diff.patch"
	FingerprintFile = "fingerprint.json"
	ReportFile      = "report.json"
	FindingsDir     = "findings"
	ReferenceDir    = "reference"
	// LatestFile is a copy of the newest run's report, at a path that
	// does not change from run to run.
	LatestFile = "latest.json"
)

// Manifest names everything a reviewer needs. Paths are absolute unless
// stated otherwise, so a reviewer can be told the manifest's path alone.
type Manifest struct {
	SchemaVersion int    `json:"schemaVersion"`
	RunID         string `json:"runId"`
	CreatedAt     string `json:"createdAt"`
	// Repo is the repository root. Paths under changedFiles, and paths in
	// findings documents, are relative to it.
	Repo   string `json:"repo"`
	RunDir string `json:"runDir"`
	Branch string `json:"branch"`
	Range  Range  `json:"range"`

	FactsPath     string `json:"factsPath"`
	ChecksSkipped bool   `json:"checksSkipped"`
	DiffPath      string `json:"diffPath"`
	DiffBytes     int    `json:"diffBytes"`

	ChangedFiles []gitx.FileChange `json:"changedFiles"`
	Reviewers    []Reviewer        `json:"reviewers"`
	Reference    Reference         `json:"reference"`
	// ProjectPolicy is the project's REVIEW.md, or null when it has none.
	ProjectPolicy *string  `json:"projectPolicy"`
	OpenSpec      OpenSpec `json:"openspec"`
	Notes         []string `json:"notes"`

	Fingerprint FingerprintRef `json:"fingerprint"`

	// Round counts the reviews of this change that are linked to each
	// other with --after: 1 for a first review, at most MaxRounds.
	Round int `json:"round"`
	// PreviousRun is the run this one was prepared after, or null.
	PreviousRun *string `json:"previousRun"`
	// TestsEditedSincePrevious lists the test files that differ from the
	// state the previous round reviewed. It is null in round 1, and when
	// it could not be computed; Notes says why in the second case.
	TestsEditedSincePrevious []string `json:"testsEditedSincePrevious"`
	// ReviewedTree is the git tree of the working tree as it was reviewed:
	// the tree a commit of everything in it would have.
	ReviewedTree string `json:"reviewedTree"`
	// Full marks a run whose packet verifies its important findings and
	// proposes a tier. A manifest written before the field existed reads
	// as not full.
	Full bool `json:"full"`
}

// MaxRounds is the most reviews one change gets through --after: the
// first, and one after each of two fix rounds.
const MaxRounds = 3

// RoundOf is a manifest's round, reading one written before rounds were
// recorded as round 1.
func (m *Manifest) RoundOf() int {
	if m.Round < 1 {
		return 1
	}
	return m.Round
}

// Range is the comparison a run reviews: the working tree against the
// merge base of the checked-out commit and the base.
type Range struct {
	BaseRef   string `json:"baseRef"`
	Base      string `json:"base"`
	MergeBase string `json:"mergeBase"`
	Head      string `json:"head"` // always "WORKTREE"
	// HeadCommit is the commit checked out when the bundle was prepared.
	HeadCommit string `json:"headCommit"`
}

// Reviewer is one reviewer to run and where it must write.
type Reviewer struct {
	Name   string `json:"name"`
	Output string `json:"output"`
}

// Reference holds the run's copies of the plugin's reference documents.
type Reference struct {
	ReviewPolicy    string `json:"reviewPolicy"`
	FindingsFormat  string `json:"findingsFormat"`
	ReadingOpenSpec string `json:"readingOpenspec"`
}

// OpenSpec describes the project's OpenSpec state for the run.
type OpenSpec struct {
	// Root is the project's openspec directory, or null when it has none.
	Root *string `json:"root"`
	// Change is the change the branch implements, or null.
	Change      *Change  `json:"change"`
	LivingSpecs []string `json:"livingSpecs"`
}

// Change lists the artifacts of the resolved change.
type Change struct {
	ID       string   `json:"id"`
	Dir      string   `json:"dir"`
	Proposal *string  `json:"proposal"`
	Design   *string  `json:"design"`
	Tasks    *string  `json:"tasks"`
	Specs    []string `json:"specs"`
}

// FingerprintRef is the working tree's state when the bundle was prepared.
type FingerprintRef struct {
	Head string `json:"head"`
	Hash string `json:"hash"`
}

// LoadManifest reads the manifest of a run directory.
func LoadManifest(runDir string) (*Manifest, error) {
	data, err := os.ReadFile(filepath.Join(runDir, ManifestFile))
	if err != nil {
		return nil, fmt.Errorf("not a review run directory: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", ManifestFile, err)
	}
	if m.SchemaVersion != 1 || m.RunID == "" || m.Repo == "" {
		return nil, fmt.Errorf("%s: not a version 1 review manifest", ManifestFile)
	}
	return &m, nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
