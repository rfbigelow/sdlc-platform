package packet

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sdlc/internal/findings"
)

// Marker is the first line of every comment this tool writes. The CI
// workflow finds the comment to replace by it.
const Marker = "<!-- sdlc-review:packet -->"

// The hidden data block: one JSON object on its own line between these.
const (
	DataOpen  = "<!-- sdlc-review:packet-data"
	DataClose = "-->"
)

// MaxComment is the longest comment body, in bytes. GitHub refuses a
// comment over 65,536 characters.
const MaxComment = 60000

// DataSchemaVersion is the version of the hidden data object.
const DataSchemaVersion = 1

// ErrNoPacket means the run has no rendered packet to post.
var ErrNoPacket = errors.New("the run has no packet; run \"sdlc packet render --run <dir>\" first")

// Meta is what the caller knows about the run that the packet does not.
type Meta struct {
	PluginVersion string
	// PluginCommit is the commit of the platform repository the plugin
	// was run from, or "" when it is not known.
	PluginCommit string
	// Cost and DurationMS are what Claude Code reported for the review
	// session, or nil.
	Cost       *float64
	DurationMS *int64
}

// Data is the hidden, machine-readable part of a comment: what the tier
// rule read and what a later harvest of pull request history needs. It
// leaves out evidence quotes and suggestions.
type Data struct {
	SchemaVersion int `json:"schemaVersion"`
	// Kind is "packet", "failure" or "nothing-to-review".
	Kind   string     `json:"kind"`
	Plugin DataPlugin `json:"plugin"`

	HeadCommit string `json:"headCommit"`
	// The rest is absent unless Kind is "packet".
	RunID          string           `json:"runId,omitempty"`
	ReviewedTree   string           `json:"reviewedTree,omitempty"`
	Base           *Base            `json:"base,omitempty"`
	Change         *string          `json:"change,omitempty"`
	Full           *bool            `json:"full,omitempty"`
	ProposedTier   *string          `json:"proposedTier,omitempty"`
	TierConditions []TierCondition  `json:"tierConditions,omitempty"`
	Outcome        string           `json:"outcome,omitempty"`
	Reasons        []Reason         `json:"reasons,omitempty"`
	Reviewers      []ReviewerRun    `json:"reviewers,omitempty"`
	Decisions      []DataDecision   `json:"decisions,omitempty"`
	Findings       []DataFinding    `json:"findings,omitempty"`
	Nits           *int             `json:"nits,omitempty"`
	Conformance    *DataConformance `json:"conformance,omitempty"`
	BlastRadius    *DataBlast       `json:"blastRadius,omitempty"`
	Checks         []DataCheck      `json:"checks,omitempty"`
	Verifier       string           `json:"verifier,omitempty"`
	Cost           *float64         `json:"costUsd,omitempty"`
	DurationMS     *int64           `json:"durationMs,omitempty"`

	// Step and Reason say what failed, when Kind is "failure".
	Step   string `json:"step,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// DataPlugin names the plugin that produced the comment.
type DataPlugin struct {
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
}

// DataDecision is a decision without its alternatives.
type DataDecision struct {
	ID         string            `json:"id"`
	What       string            `json:"what"`
	Location   findings.Location `json:"location"`
	Declared   string            `json:"declared"`
	Reversible string            `json:"reversible"`
}

// DataFinding is an important finding without its evidence and its
// suggestion. It keeps the claim and the verifier's reason, so that a
// later harvest can tell what was found and why it stood or was refuted
// from the comment alone.
type DataFinding struct {
	Reviewer     string            `json:"reviewer"`
	ID           string            `json:"id"`
	Category     string            `json:"category"`
	Claim        string            `json:"claim"`
	Location     findings.Location `json:"location"`
	Verification string            `json:"verification"`
	// VerifierReason is absent when the verifier gave no verdict.
	VerifierReason string `json:"verifierReason,omitempty"`
}

// DataConformance is the conformance section as counts.
type DataConformance struct {
	State         string `json:"state"`
	TasksDone     int    `json:"tasksDone"`
	TasksDeferred int    `json:"tasksDeferred"`
	Mapped        int    `json:"scenariosMapped"`
	Weak          int    `json:"scenariosWeak"`
	Unmapped      int    `json:"scenariosUnmapped"`
	Drift         int    `json:"drift"`
}

// DataBlast is the blast radius as counts.
type DataBlast struct {
	Files          int `json:"files"`
	Added          int `json:"added"`
	Deleted        int `json:"deleted"`
	ProtectedPaths int `json:"protectedPaths"`
	DepsAdded      int `json:"dependenciesAdded"`
	Unparsed       int `json:"unparsedManifests"`
}

// DataCheck is one of build, test and lint.
type DataCheck struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

func dataOf(p *Packet, meta Meta) Data {
	d := Data{
		SchemaVersion: DataSchemaVersion, Kind: "packet",
		Plugin:     DataPlugin{Version: meta.PluginVersion, Commit: meta.PluginCommit},
		HeadCommit: p.HeadCommit, RunID: p.RunID, ReviewedTree: p.ReviewedTree, Base: &p.Base,
		Full: &p.Full, ProposedTier: p.ProposedTier, TierConditions: p.TierConditions,
		Outcome: p.Outcome, Reasons: p.Reasons, Reviewers: p.Reviewers, Nits: &p.Nits,
		Verifier: p.Evidence.Verifier, Cost: meta.Cost, DurationMS: meta.DurationMS,
	}
	if p.Change != nil {
		d.Change = &p.Change.ID
	}
	for _, x := range p.Decisions.Items {
		d.Decisions = append(d.Decisions, DataDecision{ID: x.ID, What: x.What, Location: x.Location, Declared: x.Declared, Reversible: x.Reversible})
	}
	for _, f := range p.Findings {
		d.Findings = append(d.Findings, DataFinding{Reviewer: f.Reviewer, ID: f.ID, Category: f.Category, Claim: f.Claim, Location: f.Location, Verification: f.Verification, VerifierReason: f.VerifierReason})
	}
	c := p.Conformance
	d.Conformance = &DataConformance{State: c.State, TasksDone: c.TasksDone, TasksDeferred: c.TasksDeferred, Mapped: c.Mapped, Weak: c.Weak, Unmapped: c.Unmapped, Drift: len(c.Drift)}
	b := p.BlastRadius
	d.BlastRadius = &DataBlast{Files: b.Diff.Files, Added: b.Diff.Added, Deleted: b.Diff.Deleted, ProtectedPaths: len(b.Protected.Hits), DepsAdded: len(b.Deps.Added), Unparsed: len(b.Deps.Unparsed)}
	for _, ch := range p.Evidence.Checks {
		d.Checks = append(d.Checks, DataCheck{Name: ch.Name, State: ch.State})
	}
	return d
}

// dataBlock renders the hidden block. json.Marshal writes "<", ">" and
// "&" as \u escapes, so nothing in the data can end the HTML comment.
func dataBlock(d Data) (string, error) {
	data, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	return DataOpen + "\n" + string(data) + "\n" + DataClose + "\n", nil
}

const cutNote = "\n\n_The packet was cut to fit a comment. The whole packet is `packet.md` in the run kept with this workflow run's artifacts._\n"

// Comment builds the comment body for a run with a rendered packet: the
// marker, the commit, the packet's Markdown and the hidden data. It reads
// the packet files and nothing else, so the same run gives the same body.
func Comment(runDir string, meta Meta) (string, error) {
	var p Packet
	if err := readJSON(filepath.Join(runDir, JSONFile), &p); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrNoPacket
		}
		return "", fmt.Errorf("%s: %w", JSONFile, err)
	}
	md, err := os.ReadFile(filepath.Join(runDir, MarkdownFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrNoPacket
		}
		return "", err
	}
	block, err := dataBlock(dataOf(&p, meta))
	if err != nil {
		return "", err
	}
	head := Marker + "\n" + fmt.Sprintf("Review packet for commit `%s`", short(p.HeadCommit)) + pluginText(meta) + "\n\n"
	body := strings.TrimRight(string(md), "\n")
	room := MaxComment - len(head) - len(block) - 2
	if len(body) > room {
		room -= len(cutNote)
		if room < 0 {
			return "", fmt.Errorf("the packet's data alone (%d bytes) does not fit a comment", len(block))
		}
		// Cut at the end of a line, so no Markdown construct or
		// multi-byte character is split.
		body = body[:room]
		if i := strings.LastIndexByte(body, '\n'); i >= 0 {
			body = body[:i]
		}
		body += cutNote
		body = strings.TrimRight(body, "\n")
	}
	return head + body + "\n\n" + block, nil
}

func pluginText(meta Meta) string {
	if meta.PluginVersion == "" {
		return ""
	}
	out := " · sdlc-review " + meta.PluginVersion
	if meta.PluginCommit != "" {
		out += " (" + short(meta.PluginCommit) + ")"
	}
	return out
}

// FailureComment is the body posted when no packet could be produced for
// a commit. It carries the same marker, so it replaces any earlier packet.
func FailureComment(head, step, reason string, meta Meta) (string, error) {
	block, err := dataBlock(Data{
		SchemaVersion: DataSchemaVersion, Kind: "failure",
		Plugin:     DataPlugin{Version: meta.PluginVersion, Commit: meta.PluginCommit},
		HeadCommit: head, Step: step, Reason: reason,
	})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(Marker + "\n")
	fmt.Fprintf(&b, "**No review packet for commit `%s`.**%s\n\n", short(head), pluginText(meta))
	fmt.Fprintf(&b, "The step that failed: %s.", text(step))
	if strings.TrimSpace(reason) != "" {
		fmt.Fprintf(&b, " %s", text(strings.TrimSpace(reason)))
	}
	b.WriteString("\n\nA packet shown here earlier was for an older commit and does not describe this one.\n\n")
	b.WriteString(block)
	return b.String(), nil
}

// NothingComment is the body posted when the pull request's head has no
// differences from its base.
func NothingComment(head string, meta Meta) (string, error) {
	block, err := dataBlock(Data{
		SchemaVersion: DataSchemaVersion, Kind: "nothing-to-review",
		Plugin:     DataPlugin{Version: meta.PluginVersion, Commit: meta.PluginCommit},
		HeadCommit: head,
	})
	if err != nil {
		return "", err
	}
	return Marker + "\n" + fmt.Sprintf("**Nothing to review for commit `%s`.**%s\n\nIt has no differences from the base, so no packet was made.\n\n", short(head), pluginText(meta)) + block, nil
}

// ExtractData returns the hidden data object of a comment body.
func ExtractData(body string) (*Data, error) {
	// The block is the last thing in the body, and nothing inside it can
	// open another, so the last opening marker is the real one.
	i := strings.LastIndex(body, DataOpen+"\n")
	if i < 0 {
		return nil, errors.New("the comment has no data block")
	}
	rest := body[i+len(DataOpen)+1:]
	j := strings.Index(rest, "\n"+DataClose)
	if j < 0 {
		return nil, errors.New("the comment's data block is not closed")
	}
	var d Data
	if err := json.Unmarshal([]byte(rest[:j]), &d); err != nil {
		return nil, err
	}
	return &d, nil
}
