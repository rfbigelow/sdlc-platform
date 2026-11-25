package collect

import (
	"sdlc/internal/envelope"
	"sdlc/internal/gitx"
	"sdlc/internal/glob"
)

// ProtectedHit is a changed file that matches a protected pattern.
type ProtectedHit struct {
	// Path is the path that matched. For a file renamed away from a
	// protected location this is its previous path.
	Path    string `json:"path"`
	Pattern string `json:"pattern"`
	Change  string `json:"change"`
	// RenamedTo is set when the match was on a rename's previous path.
	RenamedTo string `json:"renamedTo,omitempty"`
}

// ProtectedFacts is the protected-paths collector's facts.
type ProtectedFacts struct {
	Patterns []string       `json:"patterns"`
	Hits     []ProtectedHit `json:"hits"`
}

// ProtectedPaths reports changed files that match the project's protected
// patterns.
func ProtectedPaths(o Options, rng gitx.Range) envelope.Envelope {
	const name = "protected-paths"
	cfg, missing, err := loadConfig(o.Repo)
	if err != nil {
		return envelope.Fail(name, err.Error())
	}
	if cfg == nil {
		return envelope.Skip(name, missing)
	}
	if len(cfg.ProtectedPaths) == 0 {
		return envelope.Skip(name, "no protectedPaths configured in .sdlc/config.json")
	}
	files, err := gitx.ChangedFiles(o.Repo, rng)
	if err != nil {
		return envelope.Fail(name, err.Error())
	}
	facts := ProtectedFacts{Patterns: cfg.ProtectedPaths, Hits: []ProtectedHit{}}
	for _, f := range files {
		if p, ok := glob.First(cfg.ProtectedPaths, f.Path); ok {
			facts.Hits = append(facts.Hits, ProtectedHit{Path: f.Path, Pattern: p, Change: f.Change})
		}
		if f.PreviousPath != "" && f.Change == "renamed" {
			if p, ok := glob.First(cfg.ProtectedPaths, f.PreviousPath); ok {
				facts.Hits = append(facts.Hits, ProtectedHit{Path: f.PreviousPath, Pattern: p, Change: f.Change, RenamedTo: f.Path})
			}
		}
	}
	return envelope.New(name, facts)
}
