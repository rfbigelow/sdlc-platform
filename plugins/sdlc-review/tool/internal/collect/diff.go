package collect

import (
	"sdlc/internal/envelope"
	"sdlc/internal/gitx"
	"sdlc/internal/glob"
)

// DiffTotals sums the changed files.
type DiffTotals struct {
	Files     int `json:"files"`
	Added     int `json:"added"`
	Deleted   int `json:"deleted"`
	Binary    int `json:"binary"`
	TestFiles int `json:"testFiles"`
}

// DiffFacts is the diff collector's facts.
type DiffFacts struct {
	Files []gitx.FileChange `json:"files"`
	// TestPatternsConfigured is false when the project has no test
	// patterns, in which case no file is marked as a test file.
	TestPatternsConfigured bool       `json:"testPatternsConfigured"`
	Totals                 DiffTotals `json:"totals"`
}

// Diff reports every changed file in the range.
func Diff(o Options, rng gitx.Range) envelope.Envelope {
	// Test patterns come from the revision being inspected, so a
	// committed head is not judged by uncommitted config edits.
	cfg, err := loadConfigAt(o.Repo, rng, true)
	if err != nil {
		return envelope.Fail("diff", err.Error())
	}
	files, err := gitx.ChangedFiles(o.Repo, rng)
	if err != nil {
		return envelope.Fail("diff", err.Error())
	}
	facts := DiffFacts{Files: []gitx.FileChange{}}
	var patterns []string
	if cfg != nil {
		patterns = cfg.TestPatterns
	}
	facts.TestPatternsConfigured = len(patterns) > 0
	for _, f := range files {
		_, f.Test = glob.First(patterns, f.Path)
		facts.Files = append(facts.Files, f)
		facts.Totals.Files++
		facts.Totals.Added += f.Added
		facts.Totals.Deleted += f.Deleted
		if f.Binary {
			facts.Totals.Binary++
		}
		if f.Test {
			facts.Totals.TestFiles++
		}
	}
	return envelope.New("diff", facts)
}
