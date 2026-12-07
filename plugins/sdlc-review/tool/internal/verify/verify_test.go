package verify

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sdlc/internal/gittest"
	"sdlc/internal/openspectest"
	"sdlc/internal/review"
)

var pluginRoot = func() string {
	root, err := filepath.Abs("../../..")
	if err != nil {
		panic(err)
	}
	return root
}()

// project is a repository with an uncommitted change on a branch.
func project(t *testing.T) *gittest.Repo {
	t.Helper()
	r := gittest.New(t)
	r.Write(".gitignore", ".review/\n")
	r.Write("store/store.go", "package store\n\nfunc Append() {}\n")
	r.Commit("base")
	r.Git("checkout", "-q", "-b", "work")
	r.Write("store/store.go", "package store\n\nfunc Append(p *int) int { return *p }\n")
	r.Write("store/caller.go", "package store\n\nfunc Call(p *int) int {\n\tif p == nil {\n\t\treturn 0\n\t}\n\treturn Append(p)\n}\n")
	openspectest.Stub(t, "", "")
	return r
}

func prepared(t *testing.T, r *gittest.Repo, reviewers ...string) *review.Manifest {
	t.Helper()
	m, err := review.Prepare(review.PrepareOptions{Repo: r.Dir, PluginRoot: pluginRoot, Reviewers: reviewers, SkipChecks: true})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func write(t *testing.T, m *review.Manifest, rel, body string) {
	t.Helper()
	path := filepath.Join(m.RunDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(body, "RUN", m.RunID)), 0o644); err != nil {
		t.Fatal(err)
	}
}

const quote = `{"type":"code","path":"store/store.go","startLine":3,"endLine":3,"quote":"func Append(p *int) int { return *p }"}`

func finding(id, severity string) string {
	return `{"id":"` + id + `","severity":"` + severity + `","confidence":"high","category":"logic","claim":"Claim ` + id + `.","location":{"path":"store/store.go","startLine":3,"endLine":3},"trigger":"p is nil","evidence":[` + quote + `]}`
}

func document(reviewer string, findings ...string) string {
	return `{"schemaVersion":1,"reviewer":"` + reviewer + `","runId":"RUN","status":"complete","summary":"S.","couldNotVerify":[],"findings":[` + strings.Join(findings, ",") + `]}`
}

// validated writes the given findings as the correctness document and
// validates the run.
func validated(t *testing.T, r *gittest.Repo, findings ...string) *review.Manifest {
	t.Helper()
	m := prepared(t, r, "correctness")
	write(t, m, "findings/correctness.json", document("correctness", findings...))
	if rep, err := review.Validate(m.RunDir); err != nil || !rep.Valid {
		t.Fatalf("findings validate: %v %+v", err, rep)
	}
	return m
}

const guard = `{"type":"code","path":"store/caller.go","startLine":4,"endLine":6,"quote":"if p == nil {\n\t\treturn 0\n\t}"}`

func verdict(id, v, reason, evidence string) string {
	return `{"reviewer":"correctness","id":"` + id + `","verdict":"` + v + `","reason":"` + reason + `","evidence":[` + evidence + `]}`
}

func verdicts(vs ...string) string {
	return `{"schemaVersion":1,"runId":"RUN","verdicts":[` + strings.Join(vs, ",") + `]}`
}

func TestPrepareListsImportantFindingsOnly(t *testing.T) {
	r := project(t)
	m := validated(t, r, finding("c-1", "important"), finding("c-2", "nit"), finding("c-3", "important"), finding("c-4", "nit"), finding("c-5", "nit"))
	in, err := Prepare(m.RunDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Findings) != 2 || in.Findings[0].ID != "c-1" || in.Findings[1].ID != "c-3" {
		t.Fatalf("input findings = %+v", in.Findings)
	}
	f := in.Findings[0]
	if f.Reviewer != "correctness" || f.Claim != "Claim c-1." || f.Trigger != "p is nil" || len(f.Evidence) != 1 || f.Location.StartLine != 3 {
		t.Errorf("finding = %+v", f)
	}
	if in.Output != filepath.Join(m.RunDir, "verify", "verdicts.json") {
		t.Errorf("output = %s", in.Output)
	}
	if !r.Exists(filepath.Join(".review/runs", m.RunID, "verify/input.json")) {
		t.Error("input.json was not written")
	}
}

func TestPrepareWithNothingToVerify(t *testing.T) {
	r := project(t)
	m := validated(t, r, finding("c-1", "nit"))
	in, err := Prepare(m.RunDir)
	if err != nil || len(in.Findings) != 0 {
		t.Fatalf("in = %+v, err = %v", in, err)
	}
	// No verdict document is needed.
	rep, err := Validate(m.RunDir)
	if err != nil || !rep.OK() || rep.Findings != 0 {
		t.Fatalf("report = %+v, err = %v", rep, err)
	}
}

func TestPrepareRefusesARunThatIsNotValidated(t *testing.T) {
	r := project(t)
	m := prepared(t, r, "correctness")
	if _, err := Prepare(m.RunDir); !errors.Is(err, ErrNotValidated) {
		t.Fatalf("err = %v", err)
	}
	if r.Exists(filepath.Join(".review/runs", m.RunID, "verify")) {
		t.Error("something was written for a run that is not validated")
	}
}

func TestPrepareRefusesWhenTheTreeChanged(t *testing.T) {
	r := project(t)
	m := prepared(t, r, "correctness")
	write(t, m, "findings/correctness.json", document("correctness", finding("c-1", "important")))
	r.Write("store/other.go", "package store\n")
	if _, err := review.Validate(m.RunDir); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(m.RunDir); !errors.Is(err, ErrTreeChanged) {
		t.Fatalf("err = %v", err)
	}
}

func TestPrepareLeavesOutInvalidDocuments(t *testing.T) {
	r := project(t)
	m := prepared(t, r, "correctness", "security")
	write(t, m, "findings/correctness.json", document("correctness", finding("c-1", "important")))
	write(t, m, "findings/security.json", strings.Replace(document("security", finding("s-1", "important")), "func Append(p *int)", "func Missing(p *int)", 1))
	if rep, err := review.Validate(m.RunDir); err != nil || rep.Valid {
		t.Fatalf("err = %v, report valid = %v; want one invalid document", err, rep != nil && rep.Valid)
	}
	in, err := Prepare(m.RunDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Findings) != 1 || in.Findings[0].Reviewer != "correctness" {
		t.Fatalf("input = %+v", in.Findings)
	}
}

func TestPrepareDiscardsEarlierVerdicts(t *testing.T) {
	r := project(t)
	m := validated(t, r, finding("c-1", "important"))
	if _, err := Prepare(m.RunDir); err != nil {
		t.Fatal(err)
	}
	write(t, m, VerdictsFile, verdicts(verdict("c-1", Stands, "It dereferences p.", "")))
	if _, err := Validate(m.RunDir); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(m.RunDir); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{VerdictsFile, ReportFile} {
		if r.Exists(filepath.Join(".review/runs", m.RunID, f)) {
			t.Errorf("%s survived a new prepare", f)
		}
	}
}

func verified(t *testing.T, body string) (*gittest.Repo, *review.Manifest, *Report) {
	t.Helper()
	r := project(t)
	m := validated(t, r, finding("c-1", "important"), finding("c-2", "important"))
	if _, err := Prepare(m.RunDir); err != nil {
		t.Fatal(err)
	}
	if body != "" {
		write(t, m, VerdictsFile, body)
	}
	rep, err := Validate(m.RunDir)
	if err != nil {
		t.Fatal(err)
	}
	return r, m, rep
}

func messages(rep *Report) string {
	var out []string
	for _, i := range rep.Issues {
		out = append(out, i.Where+" ["+i.ID+"] "+i.Message)
	}
	return strings.Join(out, "\n")
}

func TestValidateAcceptsOneVerdictPerFinding(t *testing.T) {
	r, m, rep := verified(t, verdicts(
		verdict("c-1", Refuted, "The only caller returns before the call when p is nil.", guard),
		verdict("c-2", Stands, "Nothing prevents a nil p.", ""),
	))
	if !rep.OK() || len(rep.Issues) != 0 || len(rep.Verdicts) != 2 || rep.Verdicts[0].Verdict != Refuted {
		t.Fatalf("report = %+v\n%s", rep, messages(rep))
	}
	if !r.Exists(filepath.Join(".review/runs", m.RunID, ReportFile)) {
		t.Error("the report was not written")
	}
	loaded, err := Load(m.RunDir)
	if err != nil || loaded == nil || loaded.Result != Valid {
		t.Errorf("Load = %+v, %v", loaded, err)
	}
}

func TestValidateRejections(t *testing.T) {
	stands := verdict("c-2", Stands, "Stands.", "")
	cases := []struct {
		name, body, result string
		want               []string
	}{
		{"absent document", "", Missing, []string{"wrote no document"}},
		{"not JSON", "The finding is wrong.", Invalid, []string{"cannot be parsed"}},
		{"unknown field", `{"schemaVersion":1,"runId":"RUN","verdicts":[],"findings":[]}`, Invalid, []string{"cannot be parsed"}},
		{"missing verdict", verdicts(stands), Invalid, []string{"[correctness/c-1] has no verdict"}},
		{"verdict for a finding not in the input", verdicts(verdict("c-1", Stands, "S.", ""), stands, verdict("c-9", Stands, "S.", "")), Invalid, []string{"[correctness/c-9] matches no finding in the input"}},
		{"two verdicts for one finding", verdicts(verdict("c-1", Stands, "S.", ""), verdict("c-1", Stands, "S.", ""), stands), Invalid, []string{"second verdict"}},
		{"refutation without evidence", verdicts(verdict("c-1", Refuted, "It is fine.", ""), stands), Invalid, []string{"a refutation must cite evidence"}},
		{"refutation whose quote does not match", verdicts(verdict("c-1", Refuted, "Guarded.", strings.Replace(guard, "return 0", "return 1", 1)), stands), Invalid, []string{"verdicts[0].evidence[0]"}},
		{"unknown verdict", verdicts(verdict("c-1", "confirmed", "S.", ""), stands), Invalid, []string{`is "confirmed"`}},
		{"empty reason", verdicts(verdict("c-1", Stands, "  ", ""), stands), Invalid, []string{"verdicts[0].reason"}},
		{"another run", strings.Replace(verdicts(verdict("c-1", Stands, "S.", ""), stands), "RUN", "other", 1), Invalid, []string{"runId"}},
		{"every problem in one pass", verdicts(verdict("c-1", Refuted, "", ""), verdict("c-9", "maybe", "S.", "")), Invalid,
			[]string{"verdicts[0].reason", "a refutation must cite evidence", "matches no finding", `is "maybe"`, "[correctness/c-2] has no verdict"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, rep := verified(t, c.body)
			got := messages(rep)
			if rep.Result != c.result || rep.OK() || len(rep.Verdicts) != 0 {
				t.Fatalf("result = %s, verdicts = %d\n%s", rep.Result, len(rep.Verdicts), got)
			}
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("issues do not mention %q:\n%s", w, got)
				}
			}
		})
	}
}

func TestValidateChecksEvidenceOnAStandsVerdictToo(t *testing.T) {
	_, _, rep := verified(t, verdicts(
		verdict("c-1", Stands, "S.", strings.Replace(guard, "return 0", "return 1", 1)),
		verdict("c-2", Stands, "S.", ""),
	))
	if rep.Result != Invalid {
		t.Fatalf("report = %+v", rep)
	}
}

func TestValidateRecordsAChangedTree(t *testing.T) {
	r := project(t)
	m := validated(t, r, finding("c-1", "important"))
	if _, err := Prepare(m.RunDir); err != nil {
		t.Fatal(err)
	}
	write(t, m, VerdictsFile, verdicts(verdict("c-1", Stands, "S.", "")))
	// Edited after the findings were validated.
	r.Write("store/caller.go", "package store\n")
	rep, err := Validate(m.RunDir)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Unchanged || rep.OK() || rep.Result != Valid || !strings.Contains(strings.Join(rep.TreeChanges, "\n"), "store/caller.go") {
		t.Fatalf("report = %+v", rep)
	}
}

func TestValidateNeedsAnInput(t *testing.T) {
	r := project(t)
	m := validated(t, r, finding("c-1", "important"))
	if _, err := Validate(m.RunDir); !errors.Is(err, ErrNoInput) {
		t.Fatalf("err = %v", err)
	}
}
