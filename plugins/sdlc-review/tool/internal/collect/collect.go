// Package collect implements the fact collectors. Each collector returns one
// envelope; none of them prints or exits.
package collect

import (
	"errors"
	"fmt"
	"time"

	"sdlc/internal/config"
	"sdlc/internal/envelope"
	"sdlc/internal/gitx"
)

// Names lists the collectors in the order "collect all" runs them.
var Names = []string{"diff", "protected-paths", "deps", "checks", "openspec"}

// Options are the inputs shared by the collectors.
type Options struct {
	Repo   string // repository root
	Base   string // "" means the default branch
	Head   string // "" means the working tree
	Change string // OpenSpec change ID; "" means resolve from the branch

	// CheckTimeout overrides the configured per-command timeout when set.
	CheckTimeout time.Duration
}

// Known reports whether name is a collector.
func Known(name string) bool {
	for _, n := range Names {
		if n == name {
			return true
		}
	}
	return false
}

// Run runs one collector by name.
func Run(name string, o Options) envelope.Envelope {
	switch name {
	case "diff", "protected-paths", "deps":
		rng, err := gitx.ResolveRange(o.Repo, o.Base, o.Head)
		if err != nil {
			return envelope.Fail(name, err.Error())
		}
		return runRanged(name, o, rng)
	case "checks":
		return Checks(o)
	case "openspec":
		return OpenSpec(o)
	}
	return envelope.Fail(name, "unknown collector")
}

func runRanged(name string, o Options, rng gitx.Range) envelope.Envelope {
	var e envelope.Envelope
	switch name {
	case "diff":
		e = Diff(o, rng)
	case "protected-paths":
		e = ProtectedPaths(o, rng)
	case "deps":
		e = Deps(o, rng)
	}
	e.Range = &envelope.Range{Base: rng.Base, MergeBase: rng.MergeBase, Head: rng.Head}
	return e
}

// All is the combined document printed by "collect all".
type All struct {
	SchemaVersion int                          `json:"schemaVersion"`
	Collectors    map[string]envelope.Envelope `json:"collectors"`
}

// ExitCode is 1 when any collector errored.
func (a All) ExitCode() int {
	for _, e := range a.Collectors {
		if e.Status == envelope.Error {
			return envelope.ExitError
		}
	}
	return envelope.ExitOK
}

// RunAll runs every collector over one range. A collector named in skip is
// reported as skipped; one collector's failure does not stop the others.
func RunAll(o Options, skip map[string]bool) All {
	all := All{SchemaVersion: 1, Collectors: map[string]envelope.Envelope{}}
	rng, rngErr := gitx.ResolveRange(o.Repo, o.Base, o.Head)
	for _, name := range Names {
		switch {
		case skip[name]:
			all.Collectors[name] = envelope.Skip(name, "excluded with --skip")
		case name == "checks":
			all.Collectors[name] = Checks(o)
		case name == "openspec":
			all.Collectors[name] = OpenSpec(o)
		case rngErr != nil:
			all.Collectors[name] = envelope.Fail(name, rngErr.Error())
		default:
			all.Collectors[name] = runRanged(name, o, rng)
		}
	}
	return all
}

// loadConfig returns the project config, or nil with a reason when the
// project has none. A config that exists but is invalid is an error.
func loadConfig(repo string) (cfg *config.Config, missing string, err error) {
	cfg, err = config.Load(repo)
	if errors.Is(err, config.ErrNotFound) {
		return nil, fmt.Sprintf("%s; run /sdlc-review:init-project to create it", err), nil
	}
	return cfg, "", err
}
