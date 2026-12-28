package git

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// The linked diff is the pull request diff and the local changes as one: the
// changes from where the branch forked off its base up to the working tree,
// committed or not. Its lines are those of the files as they are now.

// MergeBase returns the commit where the branch checked out forked off base
func MergeBase(repoRoot, base string) (string, error) {
	cmd := exec.Command("git", "merge-base", base, "HEAD")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to find where the branch forked off %s: %w", base, err)
	}
	return strings.TrimSpace(string(output)), nil
}

// LinkedDiffArgs returns the git arguments printing the linked diff, from
// the commit mergeBase to the working tree, followed by extra arguments
func LinkedDiffArgs(mergeBase string, extra ...string) []string {
	args := []string{"-c", "core.quotepath=false", "diff", mergeBase}
	return append(args, extra...)
}

// GetLinkedChangedFiles returns `git diff --name-status` output for the
// linked diff, and the untracked files, which it does not list
func GetLinkedChangedFiles(mergeBase string, repoRoot string) (nameStatus string, untracked []string, err error) {
	cmd := exec.Command("git", LinkedDiffArgs(mergeBase, "--name-status")...)
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return "", nil, fmt.Errorf("failed to execute git diff %s: %w", mergeBase, err)
	}
	cmd = exec.Command("git", "-c", "core.quotepath=false", "ls-files", "--others", "--exclude-standard")
	cmd.Dir = repoRoot
	others, err := cmd.Output()
	if err != nil {
		return "", nil, fmt.Errorf("failed to list the untracked files: %w", err)
	}
	for _, path := range strings.Split(strings.TrimSpace(string(others)), "\n") {
		if path != "" {
			untracked = append(untracked, path)
		}
	}
	return string(output), untracked, nil
}

// lineRange is the lines from start to end of a file, both included
type lineRange struct{ start, end int }

// LocalChange tells which lines of the linked diff of a file are not pushed
// yet: the commits not pushed and what is not committed
type LocalChange struct {
	// All is whether the whole file is: it is untracked
	All bool
	// added is the lines of the file that differ from what is pushed
	added []lineRange
	// pushed is the lines of the file at the merge base that the commits
	// pushed changed or removed
	pushed []lineRange
}

// Added reports whether line of the file as it is now is not pushed
func (c LocalChange) Added(line int) bool {
	return c.All || inRanges(c.added, line)
}

// Removed reports whether the removal of baseLine, a line of the file at the
// merge base, is not pushed: the remote branch still has the line
func (c LocalChange) Removed(baseLine int) bool {
	return !c.All && !inRanges(c.pushed, baseLine)
}

// Any reports whether the file has anything not pushed that Added tells
func (c LocalChange) Any() bool {
	return c.All || len(c.added) > 0
}

func inRanges(ranges []lineRange, line int) bool {
	for _, r := range ranges {
		if line >= r.start && line <= r.end {
			return true
		}
	}
	return false
}

var hunkRanges = regexp.MustCompile(`(?m)^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// hunkLineRanges returns the lines the hunks of a diff made with -U0 take
// away from the old file, and those they put in the new one
func hunkLineRanges(diff string) (old, new []lineRange) {
	for _, m := range hunkRanges.FindAllStringSubmatch(diff, -1) {
		num := func(s string, empty int) int {
			if s == "" {
				return empty
			}
			n, _ := strconv.Atoi(s)
			return n
		}
		if start, count := num(m[1], 0), num(m[2], 1); count > 0 {
			old = append(old, lineRange{start, start + count - 1})
		}
		if start, count := num(m[3], 0), num(m[4], 1); count > 0 {
			new = append(new, lineRange{start, start + count - 1})
		}
	}
	return old, new
}

// PushedCommit returns the commit of the branch checked out that the remote
// has, as of the last push or fetch: where the branch pushes to, or the
// branch of the same name on origin. It is empty when the branch was never
// pushed.
func PushedCommit(repoRoot string) string {
	resolve := func(ref string) string {
		cmd := exec.Command("git", "rev-parse", "--verify", "--quiet", ref+"^{commit}")
		cmd.Dir = repoRoot
		output, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(output))
	}
	if commit := resolve("@{push}"); commit != "" {
		return commit
	}
	cmd := exec.Command("git", "symbolic-ref", "--quiet", "--short", "HEAD")
	cmd.Dir = repoRoot
	branch, err := cmd.Output()
	if err != nil {
		return ""
	}
	return resolve("refs/remotes/origin/" + strings.TrimSpace(string(branch)))
}

// LocalChanges tells what of the linked diff of the file at path, from
// mergeBase, is not in pushed, the commit the remote has. With no such
// commit, nothing of the branch is pushed.
func LocalChanges(repoRoot, mergeBase, pushed, path string, untracked bool) LocalChange {
	if untracked {
		return LocalChange{All: true}
	}
	diff := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "-U0"}, args...)...)
		cmd.Dir = repoRoot
		output, err := cmd.Output()
		if err != nil {
			return ""
		}
		return string(output)
	}
	var c LocalChange
	if pushed == "" {
		pushed = mergeBase
	}
	paths := []string{"--", path}
	if old := renamedSince(repoRoot, mergeBase, path); old != "" {
		// Compared with the file it was, whichever name is pushed
		paths = append(paths, old)
	}
	_, c.added = hunkLineRanges(diff(append([]string{pushed}, paths...)...))
	if pushed != mergeBase {
		c.pushed, _ = hunkLineRanges(diff(append([]string{mergeBase, pushed}, paths...)...))
	}
	return c
}
