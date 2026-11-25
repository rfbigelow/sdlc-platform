package collect

import (
	"fmt"
	"sort"
	"strings"

	"sdlc/internal/envelope"
	"sdlc/internal/gitx"
	"sdlc/internal/openspec"
)

// ResolvedChange identifies the OpenSpec change a branch implements.
type ResolvedChange struct {
	ID           string `json:"id"`
	ResolvedFrom string `json:"resolvedFrom"` // "flag" or "branch"
	Title        string `json:"title"`
	Schema       string `json:"schema"`
}

// TaskCounts is task progress as OpenSpec reports it.
type TaskCounts struct {
	Completed int `json:"completed"`
	Total     int `json:"total"`
}

// SpecDeltas counts a change's requirement deltas for one spec.
type SpecDeltas struct {
	Spec     string `json:"spec"`
	Added    int    `json:"added"`
	Modified int    `json:"modified"`
	Removed  int    `json:"removed"`
	Renamed  int    `json:"renamed"`
}

// ValidationFacts summarises strict validation.
type ValidationFacts struct {
	Valid      bool `json:"valid"`
	IssueCount int  `json:"issueCount"`
}

// OpenSpecFacts is the openspec collector's facts. When no change is
// resolved, Change is null and the change-specific fields are omitted.
type OpenSpecFacts struct {
	CLIVersion    string              `json:"cliVersion"`
	Root          string              `json:"root"`
	Branch        string              `json:"branch"`
	ActiveChanges []string            `json:"activeChanges"`
	Change        *ResolvedChange     `json:"change"`
	Artifacts     []openspec.Artifact `json:"artifacts,omitempty"`
	Tasks         *TaskCounts         `json:"tasks,omitempty"`
	DeltaCount    *int                `json:"deltaCount,omitempty"`
	Deltas        []SpecDeltas        `json:"deltas,omitempty"`
	Validation    *ValidationFacts    `json:"validation,omitempty"`
}

// OpenSpec reports the state of the change the branch implements, taken
// from OpenSpec CLI output.
func OpenSpec(o Options) envelope.Envelope {
	const name = "openspec"
	cli := openspec.CLI{Dir: o.Repo}

	version, err := cli.Version()
	if err != nil {
		return envelope.Fail(name, err.Error())
	}
	list, err := cli.List()
	if err != nil {
		return envelope.Fail(name, err.Error())
	}
	if list.NoRoot() {
		return envelope.Skip(name, "no OpenSpec root was found in this project")
	}
	if list.Root == nil {
		return envelope.Fail(name, "openspec list --json: output has neither a root nor a no_openspec_root status")
	}

	facts := OpenSpecFacts{
		CLIVersion: version, Root: list.Root.Path,
		Branch: gitx.CurrentBranch(o.Repo), ActiveChanges: []string{},
	}
	var summary *openspec.ChangeSummary
	for i, c := range list.Changes {
		facts.ActiveChanges = append(facts.ActiveChanges, c.Name)
		if o.Change != "" && c.Name == o.Change {
			summary = &list.Changes[i]
		}
	}
	resolvedFrom := "flag"
	if o.Change != "" && summary == nil {
		return envelope.Fail(name, fmt.Sprintf("change %q is not an active OpenSpec change", o.Change))
	}
	if o.Change == "" {
		resolvedFrom = "branch"
		summary = matchBranch(facts.Branch, list.Changes)
	}
	if summary == nil {
		return envelope.New(name, facts)
	}

	id := summary.Name
	show, err := cli.Show(id)
	if err != nil {
		return envelope.Fail(name, err.Error())
	}
	status, err := cli.Status(id)
	if err != nil {
		return envelope.Fail(name, err.Error())
	}
	valid, issues, err := cli.Validate(id)
	if err != nil {
		return envelope.Fail(name, err.Error())
	}

	facts.Change = &ResolvedChange{ID: id, ResolvedFrom: resolvedFrom, Title: show.Title, Schema: status.SchemaName}
	facts.Artifacts = status.Artifacts
	facts.Tasks = &TaskCounts{Completed: summary.CompletedTasks, Total: summary.TotalTasks}
	facts.DeltaCount = &show.DeltaCount
	facts.Deltas = summariseDeltas(show)
	facts.Validation = &ValidationFacts{Valid: valid, IssueCount: len(issues)}

	e := envelope.New(name, facts)
	for _, is := range issues {
		e.Findings = append(e.Findings, envelope.Finding{
			Level:   strings.ToLower(is.Level),
			Path:    is.Path,
			Message: is.Message,
			Source:  "openspec validate --strict",
		})
	}
	return e
}

// matchBranch returns the change whose ID equals the branch name or is its
// final path segment(s). The longest matching ID wins.
func matchBranch(branch string, changes []openspec.ChangeSummary) *openspec.ChangeSummary {
	var best *openspec.ChangeSummary
	for i, c := range changes {
		if branch == c.Name || strings.HasSuffix(branch, "/"+c.Name) {
			if best == nil || len(c.Name) > len(best.Name) {
				best = &changes[i]
			}
		}
	}
	return best
}

func summariseDeltas(show openspec.Show) []SpecDeltas {
	bySpec := map[string]*SpecDeltas{}
	for _, d := range show.Deltas {
		s := bySpec[d.Spec]
		if s == nil {
			s = &SpecDeltas{Spec: d.Spec}
			bySpec[d.Spec] = s
		}
		switch strings.ToUpper(d.Operation) {
		case "ADDED":
			s.Added++
		case "MODIFIED":
			s.Modified++
		case "REMOVED":
			s.Removed++
		case "RENAMED":
			s.Renamed++
		}
	}
	out := make([]SpecDeltas, 0, len(bySpec))
	for _, s := range bySpec {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Spec < out[j].Spec })
	return out
}
