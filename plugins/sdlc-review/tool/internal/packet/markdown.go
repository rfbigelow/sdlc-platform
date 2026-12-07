package packet

import (
	"fmt"
	"strings"

	"sdlc/internal/findings"
)

// Markdown renders the packet. Every section is always present: one with
// nothing to report says "None", and a value that is not computed is named
// as such.
func (p *Packet) Markdown() string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	title := p.Branch
	if p.Change != nil {
		title = p.Change.ID
	}
	if title == "" {
		title = "commit " + short(p.HeadCommit)
	}
	if p.Full {
		line("## Review packet — %s (full)", text(title))
		line("")
		line("**Proposed tier:** %s", tierText(p))
	} else {
		line("## Review packet — %s (local, advisory)", text(title))
	}
	line("")
	outcome := p.Outcome
	if len(p.Reasons) > 0 {
		var parts []string
		for _, r := range p.Reasons {
			parts = append(parts, reasonText(r))
		}
		outcome += " — " + strings.Join(parts, ", ")
	}
	line("**Outcome:** %s", outcome)
	line("")
	implements := "none"
	if p.Change != nil {
		implements = text(p.Change.Dir)
	}
	branch := "detached"
	if p.Branch != "" {
		branch = text(p.Branch)
	}
	line("**Implements:** %s · **Branch:** %s · **Base:** %s (%s) · **Reviewed:** tree %s on commit %s · **Round:** %d of %d",
		implements, branch, text(p.Base.Ref), short(p.Base.Commit), short(p.ReviewedTree), short(p.HeadCommit), p.Round, p.MaxRounds)
	line("")
	var reviewers []string
	for _, r := range p.Reviewers {
		name := r.Name
		if r.Result != "valid" {
			name += " (failed)"
		}
		reviewers = append(reviewers, name)
	}
	if p.Full {
		line("**Reviewers:** %s", orNone(strings.Join(reviewers, ", ")))
	} else {
		line("**Reviewers:** %s · **Proposed tier:** not proposed for a local packet", orNone(strings.Join(reviewers, ", ")))
	}

	line("")
	line("### Decisions detected")
	switch {
	case p.Decisions.State != Reported:
		line("%s", unreported(p.Decisions.State, p.Decisions.Reason))
	case len(p.Decisions.Items) == 0:
		line("None")
	default:
		line("| Decision | Where | Declared? | Reversible? | Alternatives |")
		line("|---|---|---|---|---|")
		for _, d := range p.Decisions.Items {
			declared := "Yes"
			if d.Declared == "undeclared" {
				declared = "No"
			}
			var alts []string
			for _, a := range d.Alternatives {
				alts = append(alts, text(a))
			}
			line("| %s | %s | %s | %s | %s |", text(d.What), where(d.Location), declared, capital(d.Reversible), orNone(strings.Join(alts, "; ")))
		}
	}

	line("")
	line("### Conformance")
	if c := p.Conformance; c.State != Reported {
		line("%s", unreported(c.State, c.Reason))
	} else {
		drift := "None"
		if len(c.Drift) > 0 {
			drift = fmt.Sprint(len(c.Drift))
		}
		line("Tasks: %d done, %d deferred · Scenarios: %d mapped, %d weak, %d unmapped · Plan drift: %s",
			c.TasksDone, c.TasksDeferred, c.Mapped, c.Weak, c.Unmapped, drift)
		if len(c.Drift) > 0 {
			line("")
			for _, d := range c.Drift {
				line("- Drift: %s", text(d))
			}
		}
	}

	line("")
	line("### Blast radius")
	line("Files: %s · Protected paths: %s · Deps: %s · Public API: %s · Schema/config: %s",
		diffText(p.BlastRadius.Diff), protectedText(p.BlastRadius.Protected), depsText(p.BlastRadius.Deps),
		p.BlastRadius.PublicAPI, p.BlastRadius.SchemaConfig)

	line("")
	line("### Findings (Important)")
	if len(p.Findings) == 0 {
		line("None")
	}
	for i, f := range p.Findings {
		mark := f.Verification
		if mark == "" {
			mark = Unverified
		}
		entry := fmt.Sprintf("%d. [%s] %s — %s — %s", i+1, mark, f.Reviewer, text(f.Claim), where(f.Location))
		if mark == Refuted {
			entry += " — verifier: " + text(f.VerifierReason)
		}
		line("%s", entry)
	}
	line("")
	nits := fmt.Sprintf("Nits: %d", p.Nits)
	if p.NitsOmitted > 0 {
		nits += fmt.Sprintf(" (and %d more the reviewers left out)", p.NitsOmitted)
	}
	line("%s", nits)

	line("")
	line("### Evidence")
	var ev []string
	for _, c := range p.Evidence.Checks {
		state := strings.ReplaceAll(c.State, "-", " ")
		switch c.State {
		case Passed:
			state += " ✓"
		case CheckFailed:
			state += " ✗"
		}
		if c.Detail != "" {
			state += " (" + text(c.Detail) + ")"
		}
		ev = append(ev, c.Name+" "+state)
	}
	edited := "tests edited since the previous round: "
	switch t := p.Evidence.TestsEdited; {
	case t.State == "first-round":
		edited += "first round"
	case t.State != "computed":
		edited += NotComputed
	case len(t.Files) == 0:
		edited += "None"
	default:
		var files []string
		for _, f := range t.Files {
			files = append(files, text(f))
		}
		edited += strings.Join(files, ", ")
	}
	ev = append(ev, edited, "test count: "+p.Evidence.TestCount, "verifier: "+p.Evidence.Verifier)
	line("%s", strings.Join(ev, " · "))

	line("")
	line("### Reading guide")
	if len(p.ReadingGuide) == 0 {
		line("None")
	}
	for i, g := range p.ReadingGuide {
		line("%d. %s — %s", i+1, where(g.Location), g.Reason)
	}
	if p.ReadingGuideOmitted > 0 {
		line("")
		line("%d more in the sections above.", p.ReadingGuideOmitted)
	}

	line("")
	line("### Couldn't verify")
	if len(p.CouldNotVerify) == 0 {
		line("None")
	}
	for _, c := range p.CouldNotVerify {
		line("- %s", text(c))
	}
	return b.String()
}

// tierText is the proposed tier with the first condition that matched
// and how many others did.
func tierText(p *Packet) string {
	if p.ProposedTier == nil {
		return "not proposed"
	}
	if len(p.TierConditions) == 0 {
		return *p.ProposedTier + " — no condition of the tier rule matched"
	}
	first := p.TierConditions[0]
	names := conditionNames[first.ID]
	out := fmt.Sprintf("%s — %s", *p.ProposedTier, plural(first.Count, names[0], names[1]))
	if first.ID == NoOpenSpecChange {
		out = *p.ProposedTier + " — " + names[0]
	}
	if more := len(p.TierConditions) - 1; more > 0 {
		out += fmt.Sprintf(" (and %d more %s)", more, map[bool]string{true: "condition", false: "conditions"}[more == 1])
	}
	return out
}

var reasonNames = map[string][2]string{
	ImportantFinding:   {"important finding", "important findings"},
	UndeclaredDecision: {"undeclared decision", "undeclared decisions"},
	FailedReviewer:     {"reviewer failed", "reviewers failed"},
	FailingCheck:       {"failing check", "failing checks"},
	FailedCollector:    {"collector failed", "collectors failed"},
}

func reasonText(r Reason) string {
	names := reasonNames[r.Kind]
	if r.Count == 1 {
		return "1 " + names[0]
	}
	return fmt.Sprintf("%d %s", r.Count, names[1])
}

func unreported(state, reason string) string {
	label := map[string]string{NotRun: "Not reviewed", Failed: "Not available", NotApplicable: "Not applicable"}[state]
	if reason == "" {
		return label
	}
	return label + ": " + text(reason)
}

func diffText(d DiffSummary) string {
	if d.Unavailable != "" {
		return "not available (" + text(d.Unavailable) + ")"
	}
	tests := "test files " + NotComputed
	if d.TestFiles != nil {
		tests = plural(*d.TestFiles, "test file", "test files")
	}
	return fmt.Sprintf("%d (+%d −%d, %s)", d.Files, d.Added, d.Deleted, tests)
}

func protectedText(p ProtectedSummary) string {
	if p.Unavailable != "" {
		return "not available (" + text(p.Unavailable) + ")"
	}
	var hits []string
	for _, h := range p.Hits {
		hits = append(hits, fmt.Sprintf("%s (matches %s)", text(h.Path), text(h.Pattern)))
	}
	return orNone(strings.Join(hits, ", "))
}

func depsText(d DepsSummary) string {
	if d.Unavailable != "" {
		return "not available (" + text(d.Unavailable) + ")"
	}
	var parts []string
	if len(d.Added) > 0 {
		var names []string
		for _, a := range d.Added {
			names = append(names, text(a))
		}
		parts = append(parts, fmt.Sprintf("+%d added (%s)", len(d.Added), strings.Join(names, ", ")))
	}
	for _, c := range []struct {
		n    int
		what string
	}{{d.Removed, "removed"}, {d.Changed, "changed"}, {d.Replaced, "replaced"}, {d.Directives, "directive changes"}, {d.Toolchain, "toolchain changes"}} {
		if c.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c.n, c.what))
		}
	}
	if len(d.Unparsed) > 0 {
		var names []string
		for _, u := range d.Unparsed {
			names = append(names, text(u))
		}
		parts = append(parts, "changed but not parsed: "+strings.Join(names, ", "))
	}
	return orNone(strings.Join(parts, ", "))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func orNone(s string) string {
	if s == "" {
		return "None"
	}
	return s
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// where renders a location as path, path:line or path:start-end.
func where(l findings.Location) string {
	s := text(l.Path)
	switch {
	case l.StartLine > 0 && l.EndLine > l.StartLine:
		s += fmt.Sprintf(":%d-%d", l.StartLine, l.EndLine)
	case l.StartLine > 0:
		s += fmt.Sprintf(":%d", l.StartLine)
	}
	return s
}

// text makes a string from a findings document or a collector safe to put
// on one line of the packet: line breaks become spaces and table pipes are
// escaped, so that a claim cannot add a row, a heading or a section.
func text(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	// An HTML comment opened in a reviewer's text would hide the rest of
	// the packet where it is rendered, and could pass for the data block
	// of a pull request comment.
	s = strings.ReplaceAll(s, "<!--", "&lt;!--")
	return strings.ReplaceAll(s, "|", `\|`)
}
