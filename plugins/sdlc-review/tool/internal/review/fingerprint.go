package review

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sdlc/internal/gitx"
)

// Fingerprint records the checked-out commit and the content of every file
// that differs from it or is untracked, leaving out the review directory.
// Files git ignores are not covered.
type Fingerprint struct {
	Head  string            `json:"head"`
	Files map[string]string `json:"files"` // path -> content hash, or "deleted"
	// Bundle holds the content hashes of the run's own inputs (facts,
	// diff and reference documents), by path relative to the run
	// directory, so that a change to what the reviewers were given shows.
	Bundle map[string]string `json:"bundle"`
}

// bundleInputs are the files in a run directory that reviewers read and
// nothing should write after preparation.
var bundleInputs = []string{
	FactsFile, DiffFile,
	ReferenceDir + "/review-policy.md", ReferenceDir + "/findings-format.md", ReferenceDir + "/reading-openspec.md",
}

// hashBundle hashes the run's inputs as they are now.
func hashBundle(runDir string) map[string]string {
	out := map[string]string{}
	for _, p := range bundleInputs {
		out[p] = hashFile(filepath.Join(runDir, filepath.FromSlash(p)))
	}
	return out
}

// TakeFingerprint reads the working tree's current state.
func TakeFingerprint(repo string) (Fingerprint, error) {
	fp := Fingerprint{Files: map[string]string{}}
	head, err := gitx.Run(repo, "rev-parse", "HEAD")
	if err != nil {
		return fp, err
	}
	fp.Head = strings.TrimSpace(head)
	for _, args := range [][]string{
		{"diff", "--name-only", "-z", "--no-renames", "HEAD"},
		{"ls-files", "-z", "--others", "--exclude-standard"},
	} {
		out, err := gitx.Run(repo, args...)
		if err != nil {
			return fp, err
		}
		for _, p := range strings.Split(out, "\x00") {
			if p == "" || p == Dir || strings.HasPrefix(p, Dir+"/") {
				continue
			}
			fp.Files[p] = hashFile(filepath.Join(repo, filepath.FromSlash(p)))
		}
	}
	return fp, nil
}

func hashFile(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return "deleted"
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, _ := os.Readlink(path)
		return "link:" + target
	}
	if info.IsDir() {
		return "dir"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "unreadable"
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Hash is one digest over the whole fingerprint.
func (f Fingerprint) Hash() string {
	paths := make([]string, 0, len(f.Files))
	for p := range f.Files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	h := sha256.New()
	fmt.Fprintf(h, "head %s\n", f.Head)
	for _, p := range paths {
		fmt.Fprintf(h, "%q %s\n", p, f.Files[p])
	}
	for _, p := range bundleInputs {
		fmt.Fprintf(h, "bundle %q %s\n", p, f.Bundle[p])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Diff lists what differs between the recorded fingerprint and now, as
// sentences naming each file. It is empty when nothing changed.
func (f Fingerprint) Diff(now Fingerprint) []string {
	var out []string
	if f.Head != now.Head {
		out = append(out, fmt.Sprintf("the checked-out commit changed from %s to %s", short(f.Head), short(now.Head)))
	}
	seen := map[string]bool{}
	for p, h := range f.Files {
		seen[p] = true
		switch nh, ok := now.Files[p]; {
		case !ok:
			out = append(out, p+": restored or removed since the bundle was prepared")
		case nh != h:
			out = append(out, p+": modified since the bundle was prepared")
		}
	}
	for p := range now.Files {
		if !seen[p] {
			out = append(out, p+": changed or created since the bundle was prepared")
		}
	}
	for _, p := range bundleInputs {
		if f.Bundle[p] != now.Bundle[p] {
			out = append(out, Dir+"/…/"+p+": the bundle's copy was altered after it was prepared")
		}
	}
	sort.Strings(out)
	return out
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
