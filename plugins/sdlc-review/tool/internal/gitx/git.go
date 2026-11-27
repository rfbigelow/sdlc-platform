// Package gitx wraps the git commands the collectors need.
package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Worktree is the head value meaning "the working tree, including
// uncommitted and untracked files".
const Worktree = "WORKTREE"

// appleGits are where the real git binary lives on macOS, behind the
// /usr/bin/git shim.
var appleGits = []string{
	"/Library/Developer/CommandLineTools/usr/bin/git",
	"/Applications/Xcode.app/Contents/Developer/usr/bin/git",
}

// binary returns the git to run. It is "git" from PATH unless that cannot
// run at all. On macOS /usr/bin/git is a shim that looks the real binary
// up through xcrun, which needs to write a cache; inside a sandbox that
// write is refused and the shim reports that git is not installed. The
// real binary runs fine there, so it is used directly in that case.
var binary = sync.OnceValue(func() string {
	if g := os.Getenv("SDLC_GIT"); g != "" {
		return g
	}
	if runtime.GOOS != "darwin" || runs("git") {
		return "git"
	}
	for _, g := range appleGits {
		if runs(g) {
			return g
		}
	}
	return "git"
})

// runs reports whether a git binary answers "--version" promptly. The
// limit matters: inside a sandbox the macOS shim has been seen to hang
// instead of failing, which would stall every command for good.
func runs(git string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, git, "--version")
	cmd.WaitDelay = time.Second
	return cmd.Run() == nil
}

// Run executes git in dir and returns its standard output.
func Run(dir string, args ...string) (string, error) {
	return RunEnv(dir, nil, args...)
}

// RunEnv is Run with extra environment variables, each "NAME=value".
func RunEnv(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command(binary(), args...)
	cmd.Dir = dir
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return out.String(), nil
}

// TopLevel returns the root of the repository containing dir.
func TopLevel(dir string) (string, error) {
	out, err := Run(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		if strings.Contains(err.Error(), "not a git repository") {
			return "", fmt.Errorf("%s is not inside a git repository", dir)
		}
		// A missing git binary, a missing directory or an ownership
		// refusal is a different problem: report git's own words.
		return "", fmt.Errorf("cannot find the git repository for %s: %v", dir, err)
	}
	return strings.TrimSpace(out), nil
}

// CurrentBranch returns the checked-out branch name, or "" when detached.
func CurrentBranch(repo string) string {
	out, err := Run(repo, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func resolve(repo, ref string) (string, error) {
	out, err := Run(repo, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("ref %q does not resolve to a commit", ref)
	}
	return strings.TrimSpace(out), nil
}

// DefaultBase returns the ref to compare against when none is given: the
// remote's default branch, else the remote's main or master, else a local
// main or master. Remote branches come first because a local main is often
// behind, which would pull other people's merged commits into the range.
func DefaultBase(repo string) (string, error) {
	if out, err := Run(repo, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if ref := strings.TrimSpace(out); ref != "" {
			return ref, nil
		}
	}
	for _, ref := range []string{"origin/main", "origin/master", "main", "master"} {
		if _, err := resolve(repo, ref); err == nil {
			return ref, nil
		}
	}
	return "", errors.New("no default branch found (tried origin/HEAD, origin/main, origin/master, main, master); pass --base")
}

// Range is a resolved comparison: Head against its merge base with Base.
type Range struct {
	BaseRef   string // as given or defaulted
	Base      string // commit ID
	MergeBase string // commit ID
	Head      string // commit ID, or Worktree
	HeadRef   string // as given; "" for the working tree
}

// IsWorktree reports whether the head is the working tree.
func (r Range) IsWorktree() bool { return r.Head == Worktree }

// ResolveRange resolves base and head. An empty base means the default
// branch; an empty head means the working tree.
func ResolveRange(repo, base, head string) (Range, error) {
	var r Range
	if base == "" {
		b, err := DefaultBase(repo)
		if err != nil {
			return r, err
		}
		base = b
	}
	r.BaseRef = base
	sha, err := resolve(repo, base)
	if err != nil {
		return r, fmt.Errorf("base %w", err)
	}
	r.Base = sha

	headCommit := "HEAD"
	if head != "" {
		headCommit = head
	}
	hsha, err := resolve(repo, headCommit)
	if err != nil {
		return r, fmt.Errorf("head %w", err)
	}
	if head == "" {
		r.Head = Worktree
	} else {
		r.Head, r.HeadRef = hsha, head
	}
	mb, err := Run(repo, "merge-base", r.Base, hsha)
	if err != nil {
		return r, fmt.Errorf("no merge base between %s and %s", base, headCommit)
	}
	r.MergeBase = strings.TrimSpace(mb)
	return r, nil
}

// FileChange is one changed path in a range.
type FileChange struct {
	Path         string `json:"path"`
	Change       string `json:"change"` // added, modified, deleted, renamed, copied, typeChanged
	PreviousPath string `json:"previousPath,omitempty"`
	Added        int    `json:"added"`
	Deleted      int    `json:"deleted"`
	Binary       bool   `json:"binary"`
	Test         bool   `json:"test"`
	Untracked    bool   `json:"untracked,omitempty"`
}

var changeNames = map[byte]string{
	'A': "added", 'M': "modified", 'D': "deleted", 'R': "renamed", 'C': "copied", 'T': "typeChanged",
}

// ChangedFiles lists every file that differs across the range, sorted by
// path. For a working-tree head it includes untracked files.
func ChangedFiles(repo string, r Range) ([]FileChange, error) {
	target := []string{r.MergeBase}
	if !r.IsWorktree() {
		target = append(target, r.Head)
	}
	status, err := Run(repo, append([]string{"diff", "--name-status", "-z", "-M"}, target...)...)
	if err != nil {
		return nil, err
	}
	numstat, err := Run(repo, append([]string{"diff", "--numstat", "-z", "-M"}, target...)...)
	if err != nil {
		return nil, err
	}

	var files []FileChange
	index := map[string]int{}
	fields := strings.Split(strings.TrimSuffix(status, "\x00"), "\x00")
	for i := 0; i < len(fields) && fields[i] != ""; {
		code := fields[i]
		name, ok := changeNames[code[0]]
		if !ok {
			name = "unknown:" + code
		}
		fc := FileChange{Change: name}
		if code[0] == 'R' || code[0] == 'C' {
			if i+2 >= len(fields) {
				return nil, fmt.Errorf("unexpected git diff --name-status output near %q", code)
			}
			fc.PreviousPath, fc.Path = fields[i+1], fields[i+2]
			i += 3
		} else {
			if i+1 >= len(fields) {
				return nil, fmt.Errorf("unexpected git diff --name-status output near %q", code)
			}
			fc.Path = fields[i+1]
			i += 2
		}
		index[fc.Path] = len(files)
		files = append(files, fc)
	}

	// --numstat -z: "added\tdeleted\tpath\0", or for renames
	// "added\tdeleted\t\0old\0new\0". Binary files report "-".
	nf := strings.Split(strings.TrimSuffix(numstat, "\x00"), "\x00")
	for i := 0; i < len(nf) && nf[i] != ""; i++ {
		parts := strings.SplitN(nf[i], "\t", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("unexpected git diff --numstat output %q", nf[i])
		}
		path := parts[2]
		if path == "" {
			if i+2 >= len(nf) {
				return nil, fmt.Errorf("unexpected git diff --numstat rename output")
			}
			path = nf[i+2]
			i += 2
		}
		j, ok := index[path]
		if !ok {
			continue
		}
		if parts[0] == "-" {
			files[j].Binary = true
			continue
		}
		files[j].Added, _ = strconv.Atoi(parts[0])
		files[j].Deleted, _ = strconv.Atoi(parts[1])
	}

	if r.IsWorktree() {
		out, err := Run(repo, "ls-files", "--others", "--exclude-standard", "-z")
		if err != nil {
			return nil, err
		}
		for _, p := range strings.Split(strings.TrimSuffix(out, "\x00"), "\x00") {
			if p == "" {
				continue
			}
			if j, ok := index[p]; ok {
				// Removed from the index but still on disk: git has
				// already reported it once. Mark that entry instead of
				// listing the path a second time.
				files[j].Untracked = true
				continue
			}
			fc := FileChange{Path: p, Change: "added", Untracked: true}
			fc.Added, fc.Binary = countLines(filepath.Join(repo, filepath.FromSlash(p)))
			files = append(files, fc)
		}
	}
	sortFiles(files)
	return files, nil
}

func sortFiles(files []FileChange) {
	for i := 1; i < len(files); i++ {
		for j := i; j > 0 && files[j].Path < files[j-1].Path; j-- {
			files[j], files[j-1] = files[j-1], files[j]
		}
	}
}

// countLines counts lines the way git does for an added text file, and
// reports whether the file looks binary.
func countLines(path string) (lines int, binary bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	probe := data
	if len(probe) > 8000 {
		probe = probe[:8000]
	}
	if bytes.IndexByte(probe, 0) >= 0 {
		return 0, true
	}
	lines = bytes.Count(data, []byte{'\n'})
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lines++
	}
	return lines, false
}

// ReadAt returns the contents of path at a revision of the range: the merge
// base when head is false, otherwise the head (the working tree file for a
// working-tree head). ok is false when the file does not exist there.
func ReadAt(repo string, r Range, path string, head bool) (data []byte, ok bool, err error) {
	if head && r.IsWorktree() {
		data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(path)))
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return data, err == nil, err
	}
	rev := r.MergeBase
	if head {
		rev = r.Head
	}
	if _, err := Run(repo, "cat-file", "-e", rev+":"+path); err != nil {
		return nil, false, nil
	}
	out, err := Run(repo, "show", rev+":"+path)
	if err != nil {
		return nil, false, err
	}
	return []byte(out), true, nil
}

// WorktreeTree returns the ID of the git tree the working tree would have
// if everything in it were committed now: tracked changes, deletions and
// untracked files, without ignored files and without the top-level paths
// in exclude. It works on a copy of the index at tmpIndex, which it
// removes, so the real index, the working tree and every ref stay as they
// were. The only trace is unreferenced objects in the object database.
func WorktreeTree(repo, tmpIndex string, exclude ...string) (string, error) {
	idx, err := Run(repo, "rev-parse", "--git-path", "index")
	if err != nil {
		return "", err
	}
	idx = strings.TrimSpace(idx)
	if !filepath.IsAbs(idx) {
		idx = filepath.Join(repo, idx)
	}
	defer os.Remove(tmpIndex)
	defer os.Remove(tmpIndex + ".lock")
	data, err := os.ReadFile(idx)
	switch {
	case err == nil:
		if err := os.WriteFile(tmpIndex, data, 0o600); err != nil {
			return "", err
		}
	case errors.Is(err, os.ErrNotExist):
		// Nothing has ever been staged; git starts from an empty index.
		os.Remove(tmpIndex)
	default:
		return "", err
	}
	env := []string{"GIT_INDEX_FILE=" + tmpIndex}
	if _, err := RunEnv(repo, env, "add", "-A"); err != nil {
		return "", err
	}
	// Taken back out of the copy, not left out with an exclude pathspec:
	// git refuses a pathspec that names an ignored path.
	if len(exclude) > 0 {
		args := append([]string{"rm", "-r", "-q", "-f", "--cached", "--ignore-unmatch", "--"}, exclude...)
		if _, err := RunEnv(repo, env, args...); err != nil {
			return "", err
		}
	}
	out, err := RunEnv(repo, env, "write-tree")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// TreeOf returns the tree ID of a commit.
func TreeOf(repo, rev string) (string, error) {
	out, err := Run(repo, "rev-parse", "--verify", "--quiet", rev+"^{tree}")
	if err != nil {
		return "", fmt.Errorf("%q does not resolve to a commit", rev)
	}
	return strings.TrimSpace(out), nil
}
