package collect

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"sdlc/internal/envelope"
	"sdlc/internal/gitx"
	"sdlc/internal/glob"
)

// ModuleChange is one dependency added, removed or changed.
type ModuleChange struct {
	Manifest   string `json:"manifest"`
	Module     string `json:"module"`
	Version    string `json:"version,omitempty"`
	OldVersion string `json:"oldVersion,omitempty"`
	NewVersion string `json:"newVersion,omitempty"`
	Direct     bool   `json:"direct"`
	// WasDirect is set on changed modules whose direct/indirect status flipped.
	WasDirect *bool `json:"wasDirect,omitempty"`
}

// ToolchainChange is a change to a go.mod's go or toolchain directive.
type ToolchainChange struct {
	Manifest  string `json:"manifest"`
	Directive string `json:"directive"` // "go" or "toolchain"
	Old       string `json:"old"`
	New       string `json:"new"`
}

// ReplaceChange is a replace directive added, removed or retargeted. A
// replace swaps the code a module path resolves to, so it changes what is
// built even when no required version moves.
type ReplaceChange struct {
	Manifest string `json:"manifest"`
	Change   string `json:"change"` // added, removed, changed
	Module   string `json:"module"`
	// ModuleVersion is set when the directive replaces one version only.
	ModuleVersion string `json:"moduleVersion,omitempty"`
	Target        string `json:"target,omitempty"`
	TargetVersion string `json:"targetVersion,omitempty"`
	OldTarget     string `json:"oldTarget,omitempty"`
	OldVersion    string `json:"oldTargetVersion,omitempty"`
}

// DirectiveChange is an exclude or tool directive added or removed.
type DirectiveChange struct {
	Manifest  string `json:"manifest"`
	Directive string `json:"directive"` // "exclude" or "tool"
	Change    string `json:"change"`    // added, removed
	Module    string `json:"module"`
	Version   string `json:"version,omitempty"`
}

// UnparsedManifest is a changed dependency file this collector cannot parse.
type UnparsedManifest struct {
	Path   string `json:"path"`
	Change string `json:"change"`
}

// DepsFacts is the deps collector's facts.
type DepsFacts struct {
	Manifests  []string           `json:"manifests"`
	Added      []ModuleChange     `json:"added"`
	Removed    []ModuleChange     `json:"removed"`
	Changed    []ModuleChange     `json:"changed"`
	Replaced   []ReplaceChange    `json:"replaced"`
	Directives []DirectiveChange  `json:"directives"`
	Toolchain  []ToolchainChange  `json:"toolchain"`
	Unparsed   []UnparsedManifest `json:"unparsed"`
}

// Dependency files of ecosystems that are detected but not parsed.
var unparsedManifests = []string{
	"**/package.json", "**/package-lock.json", "**/yarn.lock", "**/pnpm-lock.yaml",
	"**/Cargo.toml", "**/Cargo.lock",
	"**/pyproject.toml", "**/poetry.lock", "**/uv.lock", "**/requirements*.txt", "**/Pipfile", "**/Pipfile.lock",
	"**/Gemfile", "**/Gemfile.lock",
	"**/Packages/manifest.json", "**/Packages/packages-lock.json",
	"**/*.csproj", "**/packages.lock.json",
	// Go workspaces and vendored module lists also change what is built.
	"**/go.work", "**/vendor/modules.txt",
}

type goMod struct {
	Go        string
	Toolchain string
	Require   []struct {
		Path     string
		Version  string
		Indirect bool
	}
	Replace []struct{ Old, New modVersion }
	Exclude []modVersion
	Tool    []struct{ Path string }
}

type modVersion struct{ Path, Version string }

// Deps reports dependency changes in the range.
func Deps(o Options, rng gitx.Range) envelope.Envelope {
	files, err := gitx.ChangedFiles(o.Repo, rng)
	if err != nil {
		return envelope.Fail("deps", err.Error())
	}
	facts := DepsFacts{
		Manifests: []string{}, Added: []ModuleChange{}, Removed: []ModuleChange{},
		Changed: []ModuleChange{}, Replaced: []ReplaceChange{}, Directives: []DirectiveChange{},
		Toolchain: []ToolchainChange{}, Unparsed: []UnparsedManifest{},
	}
	for _, f := range files {
		if path.Base(f.Path) == "go.mod" {
			facts.Manifests = append(facts.Manifests, f.Path)
			oldPath := f.Path
			if f.PreviousPath != "" {
				oldPath = f.PreviousPath
			}
			before, err := readGoMod(o.Repo, rng, oldPath, false)
			if err != nil {
				return envelope.Fail("deps", err.Error())
			}
			after, err := readGoMod(o.Repo, rng, f.Path, true)
			if err != nil {
				return envelope.Fail("deps", err.Error())
			}
			compareGoMod(&facts, f.Path, before, after)
			continue
		}
		if _, ok := glob.First(unparsedManifests, f.Path); ok {
			facts.Unparsed = append(facts.Unparsed, UnparsedManifest{Path: f.Path, Change: f.Change})
		}
	}
	return envelope.New("deps", facts)
}

// readGoMod parses one side of a go.mod with "go mod edit -json". A file
// that does not exist on that side yields an empty module.
func readGoMod(repo string, rng gitx.Range, p string, head bool) (goMod, error) {
	var m goMod
	data, ok, err := gitx.ReadAt(repo, rng, p, head)
	if err != nil || !ok {
		return m, err
	}
	dir, err := os.MkdirTemp("", "sdlc-gomod-")
	if err != nil {
		return m, err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return m, err
	}
	cmd := exec.Command("go", "mod", "edit", "-json", tmp)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return m, fmt.Errorf("go mod edit -json (%s): %s", p, strings.TrimSpace(errb.String()+" "+err.Error()))
	}
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		return m, fmt.Errorf("go mod edit -json (%s): unparseable output: %v", p, err)
	}
	return m, nil
}

func compareGoMod(facts *DepsFacts, manifest string, before, after goMod) {
	type req struct {
		version  string
		indirect bool
	}
	old := map[string]req{}
	for _, r := range before.Require {
		old[r.Path] = req{r.Version, r.Indirect}
	}
	seen := map[string]bool{}
	for _, r := range after.Require {
		seen[r.Path] = true
		o, existed := old[r.Path]
		switch {
		case !existed:
			facts.Added = append(facts.Added, ModuleChange{Manifest: manifest, Module: r.Path, Version: r.Version, Direct: !r.Indirect})
		case o.version != r.Version || o.indirect != r.Indirect:
			c := ModuleChange{Manifest: manifest, Module: r.Path, OldVersion: o.version, NewVersion: r.Version, Direct: !r.Indirect}
			if o.indirect != r.Indirect {
				was := !o.indirect
				c.WasDirect = &was
			}
			facts.Changed = append(facts.Changed, c)
		}
	}
	for _, r := range before.Require {
		if !seen[r.Path] {
			facts.Removed = append(facts.Removed, ModuleChange{Manifest: manifest, Module: r.Path, Version: r.Version, Direct: !r.Indirect})
		}
	}
	if before.Go != after.Go {
		facts.Toolchain = append(facts.Toolchain, ToolchainChange{Manifest: manifest, Directive: "go", Old: before.Go, New: after.Go})
	}
	if before.Toolchain != after.Toolchain {
		facts.Toolchain = append(facts.Toolchain, ToolchainChange{Manifest: manifest, Directive: "toolchain", Old: before.Toolchain, New: after.Toolchain})
	}
	compareReplaces(facts, manifest, before, after)
	compareDirectives(facts, manifest, before, after)
	byModule := func(s []ModuleChange) {
		sort.SliceStable(s, func(i, j int) bool {
			if s[i].Manifest != s[j].Manifest {
				return s[i].Manifest < s[j].Manifest
			}
			return s[i].Module < s[j].Module
		})
	}
	byModule(facts.Added)
	byModule(facts.Removed)
	byModule(facts.Changed)
}

func compareReplaces(facts *DepsFacts, manifest string, before, after goMod) {
	old := map[modVersion]modVersion{}
	for _, r := range before.Replace {
		old[r.Old] = r.New
	}
	seen := map[modVersion]bool{}
	for _, r := range after.Replace {
		seen[r.Old] = true
		c := ReplaceChange{Manifest: manifest, Module: r.Old.Path, ModuleVersion: r.Old.Version, Target: r.New.Path, TargetVersion: r.New.Version}
		prev, existed := old[r.Old]
		switch {
		case !existed:
			c.Change = "added"
		case prev != r.New:
			c.Change, c.OldTarget, c.OldVersion = "changed", prev.Path, prev.Version
		default:
			continue
		}
		facts.Replaced = append(facts.Replaced, c)
	}
	for _, r := range before.Replace {
		if !seen[r.Old] {
			facts.Replaced = append(facts.Replaced, ReplaceChange{
				Manifest: manifest, Change: "removed", Module: r.Old.Path, ModuleVersion: r.Old.Version,
				OldTarget: r.New.Path, OldVersion: r.New.Version,
			})
		}
	}
}

func compareDirectives(facts *DepsFacts, manifest string, before, after goMod) {
	diff := func(directive string, old, cur []modVersion) {
		in := func(list []modVersion, m modVersion) bool {
			for _, x := range list {
				if x == m {
					return true
				}
			}
			return false
		}
		for _, m := range cur {
			if !in(old, m) {
				facts.Directives = append(facts.Directives, DirectiveChange{Manifest: manifest, Directive: directive, Change: "added", Module: m.Path, Version: m.Version})
			}
		}
		for _, m := range old {
			if !in(cur, m) {
				facts.Directives = append(facts.Directives, DirectiveChange{Manifest: manifest, Directive: directive, Change: "removed", Module: m.Path, Version: m.Version})
			}
		}
	}
	tools := func(m goMod) []modVersion {
		var out []modVersion
		for _, t := range m.Tool {
			out = append(out, modVersion{Path: t.Path})
		}
		return out
	}
	diff("exclude", before.Exclude, after.Exclude)
	diff("tool", tools(before), tools(after))
}
