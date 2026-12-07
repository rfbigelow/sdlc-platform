package packet

// Tiers a full packet can propose.
const (
	High   = "high"
	Medium = "medium"
	Low    = "low"
)

// TierCondition is one condition of the tier rule that matched, with how
// many things matched it.
type TierCondition struct {
	ID    string `json:"id"`
	Tier  string `json:"tier"`
	Count int    `json:"count"`
}

// Condition ids, in the order the rule reports them.
const (
	ProtectedPath    = "protected-path"
	ConfirmedFinding = "confirmed-finding"
	TierFailingCheck = "failing-check"
	IncompleteReview = "incomplete-review"
	TierUndeclared   = "undeclared-decision"
	DependencyChange = "dependency"
	PlanGap          = "plan-gap"
	TestsEditedInFix = "tests-edited"
	NoOpenSpecChange = "no-change"
)

// tierRule is the whole rule: a change gets the tier of the first
// condition that matches, and low when none does. Every high condition
// comes before every medium one, so the first match is also the highest.
//
// incomplete counts what kept the review from finishing: reviewers that
// failed or did not run, a failed verifier, failed collectors, and checks
// skipped at preparation. A collector skipped for its own reason is not
// counted.
var tierRule = []struct {
	id, tier string
	count    func(p *Packet, incomplete int) int
}{
	{ProtectedPath, High, func(p *Packet, _ int) int { return len(p.BlastRadius.Protected.Hits) }},
	{ConfirmedFinding, High, func(p *Packet, _ int) int {
		n := 0
		for _, f := range p.Findings {
			if f.Verification == Confirmed {
				n++
			}
		}
		return n
	}},
	{TierFailingCheck, High, func(p *Packet, _ int) int {
		n := 0
		for _, c := range p.Evidence.Checks {
			if c.State == CheckFailed {
				n++
			}
		}
		return n
	}},
	{IncompleteReview, High, func(_ *Packet, incomplete int) int { return incomplete }},
	{TierUndeclared, Medium, func(p *Packet, _ int) int {
		n := 0
		for _, d := range p.Decisions.Items {
			if d.Declared == "undeclared" {
				n++
			}
		}
		return n
	}},
	{DependencyChange, Medium, func(p *Packet, _ int) int {
		return len(p.BlastRadius.Deps.Added) + len(p.BlastRadius.Deps.Unparsed)
	}},
	{PlanGap, Medium, func(p *Packet, _ int) int {
		c := p.Conformance
		return c.TasksDeferred + c.Unmapped + len(c.Drift)
	}},
	{TestsEditedInFix, Medium, func(p *Packet, _ int) int { return len(p.Evidence.TestsEdited.Files) }},
	{NoOpenSpecChange, Medium, func(p *Packet, _ int) int {
		if p.Change == nil {
			return 1
		}
		return 0
	}},
}

// proposeTier applies the rule to a built packet. It returns the tier
// and every condition that matched, in the rule's order.
func proposeTier(p *Packet, incomplete int) (string, []TierCondition) {
	matched := []TierCondition{}
	for _, c := range tierRule {
		if n := c.count(p, incomplete); n > 0 {
			matched = append(matched, TierCondition{ID: c.id, Tier: c.tier, Count: n})
		}
	}
	if len(matched) == 0 {
		return Low, matched
	}
	return matched[0].Tier, matched
}

// conditionNames says each condition as the header gives it, for one
// match and for several.
var conditionNames = map[string][2]string{
	ProtectedPath:    {"protected path touched", "protected paths touched"},
	ConfirmedFinding: {"confirmed finding", "confirmed findings"},
	TierFailingCheck: {"failing check", "failing checks"},
	IncompleteReview: {"part of the review did not complete", "parts of the review did not complete"},
	TierUndeclared:   {"undeclared decision", "undeclared decisions"},
	DependencyChange: {"dependency added or not parsed", "dependencies added or not parsed"},
	PlanGap:          {"gap against the plan", "gaps against the plan"},
	TestsEditedInFix: {"test file edited during a fix", "test files edited during a fix"},
	NoOpenSpecChange: {"no OpenSpec change is implemented", "no OpenSpec change is implemented"},
}
