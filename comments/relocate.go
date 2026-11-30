package comments

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// A comment is left on lines of a file, and the file goes on changing: lines
// added above move its lines down. So with the comment is kept the file as
// it was then, its snapshot, and when the file is found changed, the lines of
// the comment are moved to where the diff from the snapshot puts them, and
// the snapshot is taken again.

// snapshotDir is where the snapshots of the repository at repoRoot are kept,
// named by the hash of their content
func snapshotDir(repoRoot string) (string, error) {
	path, err := PathFor(repoRoot)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(path, ".json") + ".snapshots", nil
}

// saveSnapshot keeps content as a snapshot and returns its name
func saveSnapshot(repoRoot string, content []byte) (string, error) {
	dir, err := snapshotDir(repoRoot)
	if err != nil {
		return "", err
	}
	sum := sha1.Sum(content)
	name := hex.EncodeToString(sum[:])
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err == nil {
		return name, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return name, os.WriteFile(path, content, 0o600)
}

// tracksWorkingTree reports whether the lines of c are those of the file in
// the working tree, and not of a commit of the Git log
func tracksWorkingTree(c Comment) bool {
	return !strings.HasPrefix(c.View, "commit")
}

// snapshotNow takes the snapshot of the file of c as it is in the working
// tree, "" when it cannot be read
func snapshotNow(repoRoot string, c Comment) string {
	if !tracksWorkingTree(c) {
		return ""
	}
	content, err := os.ReadFile(filepath.Join(repoRoot, c.Path))
	if err != nil {
		return ""
	}
	name, err := saveSnapshot(repoRoot, content)
	if err != nil {
		return ""
	}
	return name
}

// hunk is a change of a diff without context: count lines from start, in
// the old and in the new file. With no lines, start is the line before them.
type hunk struct {
	oldStart, oldCount, newStart, newCount int
}

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// parseHunks reads the hunks of a diff made with -U0
func parseHunks(diff string) []hunk {
	var hunks []hunk
	for _, line := range strings.Split(diff, "\n") {
		m := hunkHeader.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		num := func(s string, empty int) int {
			if s == "" {
				return empty
			}
			n, _ := strconv.Atoi(s)
			return n
		}
		hunks = append(hunks, hunk{num(m[1], 0), num(m[2], 1), num(m[3], 0), num(m[4], 1)})
	}
	return hunks
}

// mapLine returns where line of the old file is in the new one: moved by the
// lines added and removed above it, or, when it was changed itself, the line
// that took its place
func mapLine(hunks []hunk, line int) int {
	offset := 0
	for _, h := range hunks {
		if h.oldCount == 0 {
			// Lines added after oldStart
			if h.oldStart < line {
				offset += h.newCount
			}
			continue
		}
		if h.oldStart+h.oldCount-1 < line {
			offset += h.newCount - h.oldCount
			continue
		}
		if h.oldStart > line {
			break
		}
		// The line was changed, or removed: what replaced it, or the line
		// before what was removed
		if h.newCount == 0 {
			return max(h.newStart, 1)
		}
		return h.newStart + min(line-h.oldStart, h.newCount-1)
	}
	return line + offset
}

// diffHunks returns the hunks from the file at oldPath to the one at newPath
func diffHunks(oldPath, newPath string) ([]hunk, error) {
	cmd := exec.Command("git", "diff", "--no-index", "--no-color", "--no-ext-diff", "-U0", "--", oldPath, newPath)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		// 1 only tells that the files differ
		return nil, err
	}
	return parseHunks(out.String()), nil
}

// fileHash is the name the snapshot of the file at path would have, "" when
// it cannot be read
func fileHash(path string) string {
	content, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha1.Sum(content)
	return hex.EncodeToString(sum[:])
}

// Relocate moves the comments of the repository at repoRoot to where their
// lines are now, for the files that changed since their snapshot: those at
// paths, or all of them with none. It reports whether a comment moved.
func Relocate(repoRoot string, paths ...string) (bool, error) {
	wanted := func(c Comment) bool {
		if !tracksWorkingTree(c) {
			return false
		}
		if len(paths) == 0 {
			return true
		}
		for _, p := range paths {
			if p == c.Path {
				return true
			}
		}
		return false
	}
	// Whether there is anything to do, before taking the lock to write
	stale := func(c Comment, hashes map[string]string) bool {
		if !wanted(c) {
			return false
		}
		hash, ok := hashes[c.Path]
		if !ok {
			hash = fileHash(filepath.Join(repoRoot, c.Path))
			hashes[c.Path] = hash
		}
		return hash != "" && hash != c.Snapshot
	}
	f, err := Read(repoRoot)
	if err != nil {
		return false, err
	}
	hashes := map[string]string{}
	any := false
	for _, c := range f.Comments {
		if stale(c, hashes) {
			any = true
			break
		}
	}
	if !any {
		return false, nil
	}

	dir, err := snapshotDir(repoRoot)
	if err != nil {
		return false, err
	}
	moved := false
	err = Update(repoRoot, func(f *File) error {
		hashes := map[string]string{}
		hunksFrom := map[string][]hunk{}
		for i := range f.Comments {
			c := &f.Comments[i]
			if !stale(*c, hashes) {
				continue
			}
			current := filepath.Join(repoRoot, c.Path)
			// A comment kept before there were snapshots is taken to be
			// where it says, from now on
			if c.Snapshot != "" {
				key := c.Snapshot + "\x00" + c.Path
				hunks, ok := hunksFrom[key]
				if !ok {
					if hunks, err = diffHunks(filepath.Join(dir, c.Snapshot), current); err != nil {
						// The snapshot is gone: start again from here
						hunks = nil
					}
					hunksFrom[key] = hunks
				}
				start, end := mapLine(hunks, c.StartLine), mapLine(hunks, c.EndLine)
				if end < start {
					end = start
				}
				if start != c.StartLine || end != c.EndLine {
					c.StartLine, c.EndLine = start, end
					moved = true
				}
			}
			c.Snapshot = snapshotNow(repoRoot, *c)
		}
		return nil
	})
	if err == nil {
		removeUnusedSnapshots(repoRoot)
	}
	return moved, err
}

// removeUnusedSnapshots deletes the snapshots no comment has any more
func removeUnusedSnapshots(repoRoot string) {
	dir, err := snapshotDir(repoRoot)
	if err != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	f, err := Read(repoRoot)
	if err != nil {
		return
	}
	used := map[string]bool{}
	for _, c := range f.Comments {
		used[c.Snapshot] = true
	}
	for _, e := range entries {
		if !used[e.Name()] {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
