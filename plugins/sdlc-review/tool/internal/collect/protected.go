package collect

import (
	"sdlc/internal/envelope"
	"sdlc/internal/gitx"
	"sdlc/internal/glob"
)

// builtinProtected are always applied once a project has protected paths.
// They cover the files that control review itself, so a change cannot
// quietly reconfigure its own review.
var builtinProtected = []string{".sdlc/**", "REVIEW.md"}

// ProtectedHit is a changed file that matches a protected pattern.
type ProtectedHit struct {
	// Path is the path that matched. For a file renamed away from a
	// protected location this is its previous path.
	Path    string `json:"path"`
	Pattern string `json:"pattern"`
	// Source says where the pattern came from: "config" (the inspected
	// revision's config), "base-config" (only in the merge base's config,
	// so this change removed it) or "built-in".
	Source string `json:"source"`
	Change string `json:"change"`
	// RenamedTo is set when the match was on a rename's previous path.
	RenamedTo string `json:"renamedTo,omitempty"`
}

// ProtectedFacts is the protected-paths collector's facts.
type ProtectedFacts struct {
	// Patterns are the configured patterns that were applied: the
	// inspected revision's, then any the change removed.
	Patterns []string `json:"patterns"`
	// RemovedPatterns were protected at the merge base and are not in the
	// inspected revision's config. They are still applied.
	RemovedPatterns []string       `json:"removedPatterns"`
	BuiltIn         []string       `json:"builtIn"`
	Hits            []ProtectedHit `json:"hits"`
}

type sourcedPattern struct{ pattern, source string }

// ProtectedPaths reports changed files that match the project's protected
// patterns. Patterns in force at the merge base still apply, so a change
// cannot hide itself by deleting them.
func ProtectedPaths(o Options, rng gitx.Range) envelope.Envelope {
	const name = "protected-paths"
	headCfg, err := loadConfigAt(o.Repo, rng, true)
	if err != nil {
		return envelope.Fail(name, err.Error())
	}
	// An unreadable base config cannot be fixed on this branch: treat it
	// as absent instead of failing every run.
	baseCfg, _ := loadConfigAt(o.Repo, rng, false)

	facts := ProtectedFacts{Patterns: []string{}, RemovedPatterns: []string{}, BuiltIn: builtinProtected, Hits: []ProtectedHit{}}
	var patterns []sourcedPattern
	seen := map[string]bool{}
	if headCfg != nil {
		for _, p := range headCfg.ProtectedPaths {
			if !seen[p] {
				seen[p] = true
				patterns = append(patterns, sourcedPattern{p, "config"})
				facts.Patterns = append(facts.Patterns, p)
			}
		}
	}
	if baseCfg != nil {
		for _, p := range baseCfg.ProtectedPaths {
			if !seen[p] {
				seen[p] = true
				patterns = append(patterns, sourcedPattern{p, "base-config"})
				facts.Patterns = append(facts.Patterns, p)
				facts.RemovedPatterns = append(facts.RemovedPatterns, p)
			}
		}
	}
	if len(patterns) == 0 {
		if headCfg == nil && baseCfg == nil {
			return envelope.Skip(name, missingConfig)
		}
		return envelope.Skip(name, "no protectedPaths configured in .sdlc/config.json")
	}
	for _, p := range builtinProtected {
		if !seen[p] {
			patterns = append(patterns, sourcedPattern{p, "built-in"})
		}
	}

	files, err := gitx.ChangedFiles(o.Repo, rng)
	if err != nil {
		return envelope.Fail(name, err.Error())
	}
	first := func(path string) (sourcedPattern, bool) {
		for _, p := range patterns {
			if glob.Match(p.pattern, path) {
				return p, true
			}
		}
		return sourcedPattern{}, false
	}
	for _, f := range files {
		if p, ok := first(f.Path); ok {
			facts.Hits = append(facts.Hits, ProtectedHit{Path: f.Path, Pattern: p.pattern, Source: p.source, Change: f.Change})
		}
		if f.PreviousPath != "" && f.Change == "renamed" {
			if p, ok := first(f.PreviousPath); ok {
				facts.Hits = append(facts.Hits, ProtectedHit{Path: f.PreviousPath, Pattern: p.pattern, Source: p.source, Change: f.Change, RenamedTo: f.Path})
			}
		}
	}
	return envelope.New(name, facts)
}
