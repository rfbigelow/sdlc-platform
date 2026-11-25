// Package openspec runs the OpenSpec CLI and decodes the parts of its JSON
// output the collector uses. Format knowledge stays inside OpenSpec: nothing
// here reads OpenSpec's files, and unknown fields are ignored.
package openspec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrNotInstalled means the openspec command is not on PATH.
var ErrNotInstalled = errors.New("the OpenSpec CLI is missing: 'openspec' was not found on PATH")

// CLI runs openspec in a project directory.
type CLI struct {
	Dir string
}

// run returns standard output. A non-zero exit is not an error here:
// several commands exit 1 to report a state (no root, invalid change) while
// still printing the JSON that describes it.
func (c CLI) run(args ...string) ([]byte, error) {
	bin, err := exec.LookPath("openspec")
	if err != nil {
		return nil, ErrNotInstalled
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = c.Dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return nil, fmt.Errorf("openspec %s: %v", strings.Join(args, " "), err)
		}
		if out.Len() == 0 {
			return nil, fmt.Errorf("openspec %s: exit %d: %s", strings.Join(args, " "), exitErr.ExitCode(), strings.TrimSpace(errb.String()))
		}
	}
	return out.Bytes(), nil
}

func (c CLI) runJSON(v any, args ...string) error {
	out, err := c.run(args...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, v); err != nil {
		return fmt.Errorf("openspec %s: unparseable output: %v", strings.Join(args, " "), err)
	}
	return nil
}

// Version returns the CLI version.
func (c CLI) Version() (string, error) {
	out, err := c.run("--version")
	return strings.TrimSpace(string(out)), err
}

// Root identifies the OpenSpec root a command resolved.
type Root struct {
	Path   string `json:"path"`
	Source string `json:"source"`
}

// ChangeSummary is one entry of "openspec list".
type ChangeSummary struct {
	Name           string `json:"name"`
	CompletedTasks int    `json:"completedTasks"`
	TotalTasks     int    `json:"totalTasks"`
	Status         string `json:"status"`
}

// List is the output of "openspec list --json".
type List struct {
	Changes []ChangeSummary `json:"changes"`
	Root    *Root           `json:"root"`
	Status  []struct {
		Severity string `json:"severity"`
		Code     string `json:"code"`
		Message  string `json:"message"`
	} `json:"status"`
}

// NoRoot reports whether the listing says there is no OpenSpec root.
func (l List) NoRoot() bool {
	if l.Root != nil {
		return false
	}
	for _, s := range l.Status {
		if s.Code == "no_openspec_root" {
			return true
		}
	}
	return false
}

// List lists active changes.
func (c CLI) List() (List, error) {
	var l List
	err := c.runJSON(&l, "list", "--json")
	return l, err
}

// Show is the output of "openspec show <id> --json --type change".
type Show struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	DeltaCount int    `json:"deltaCount"`
	Deltas     []struct {
		Spec      string `json:"spec"`
		Operation string `json:"operation"`
	} `json:"deltas"`
}

// Show describes a change.
func (c CLI) Show(id string) (Show, error) {
	var s Show
	err := c.runJSON(&s, "show", id, "--json", "--type", "change", "--no-interactive")
	if err == nil && s.ID == "" {
		err = fmt.Errorf("openspec show %s: output has no change id", id)
	}
	return s, err
}

// Issue is one validation issue.
type Issue struct {
	Level   string `json:"level"`
	Path    string `json:"path"`
	Message string `json:"message"`
}

// Validation is the output of "openspec validate <id> --strict --json".
type Validation struct {
	Items []struct {
		ID     string  `json:"id"`
		Type   string  `json:"type"`
		Valid  bool    `json:"valid"`
		Issues []Issue `json:"issues"`
	} `json:"items"`
}

// Validate validates a change in strict mode. An invalid change is a
// result, not an error.
func (c CLI) Validate(id string) (valid bool, issues []Issue, err error) {
	var v Validation
	if err := c.runJSON(&v, "validate", id, "--strict", "--json", "--type", "change", "--no-interactive"); err != nil {
		return false, nil, err
	}
	for _, it := range v.Items {
		if it.ID == id {
			return it.Valid, it.Issues, nil
		}
	}
	return false, nil, fmt.Errorf("openspec validate %s: output has no result for the change", id)
}

// Artifact is one planning artifact's completion state.
type Artifact struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// Status is the output of "openspec status --change <id> --json".
type Status struct {
	ChangeName string     `json:"changeName"`
	SchemaName string     `json:"schemaName"`
	Artifacts  []Artifact `json:"artifacts"`
}

// Status reports a change's artifact completion.
func (c CLI) Status(id string) (Status, error) {
	var s Status
	err := c.runJSON(&s, "status", "--change", id, "--json")
	if err == nil && s.ChangeName == "" {
		err = fmt.Errorf("openspec status --change %s: output has no change name", id)
	}
	return s, err
}
