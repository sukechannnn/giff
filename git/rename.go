package git

import (
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// Asked for the new name of a renamed file only, git takes the file for a new
// one and prints all of it as added. Asked for the old name too, it prints
// what changed besides the name.

var renameStatus = regexp.MustCompile(`^R\d*$`)

// renameSource returns the name path had before the rename in the output of
// `git diff --name-status -z`, or "" when it was not renamed
func renameSource(nameStatus, path string) string {
	fields := strings.Split(nameStatus, "\x00")
	for i := 0; i+2 < len(fields); i++ {
		if renameStatus.MatchString(strings.TrimSpace(fields[i])) {
			if fields[i+2] == path {
				return fields[i+1]
			}
			i += 2
		}
	}
	return ""
}

// FileDiff returns the diff of the file at path. diffArgs returns the git
// arguments that print the diff of paths, or of every file when there are
// none, with opts added as diff options. A renamed file is compared with the
// file it was.
func FileDiff(repoRoot, path string, opts []string, diffArgs func(opts []string, paths ...string) []string) (string, error) {
	run := func(opts []string, paths ...string) (string, error) {
		cmd := exec.Command("git", diffArgs(opts, paths...)...)
		cmd.Dir = repoRoot
		output, err := cmd.Output()
		return string(output), err
	}
	diff, err := run(opts, path)
	if err != nil || !isNewFileDiff(diff) {
		return diff, err
	}
	// Added, or renamed: only the diff of every file tells
	names, err := run([]string{"--name-status", "-z", "--diff-filter=R"})
	if err != nil {
		return diff, nil
	}
	old := renameSource(names, path)
	if old == "" {
		return diff, nil
	}
	renamed, err := run(opts, old, path)
	// Were they not paired up when alone, it would be the diff of two files
	if err != nil || strings.Count("\n"+renamed, "\ndiff --git ") != 1 {
		return diff, nil
	}
	return renameNotice(renamed, old, path), nil
}

// diffHeader returns the lines of a diff before its first hunk
func diffHeader(diff string) string {
	header, _, _ := strings.Cut(diff, "\n@@")
	return header
}

func isNewFileDiff(diff string) bool {
	return strings.Contains(diffHeader(diff), "\nnew file mode ")
}

// renameNotice returns what to show in place of a rename's diff that has no
// line to show, and any other diff as it is
func renameNotice(diff, old, path string) string {
	if strings.Contains(diff, "\n@@") || strings.Contains(diff, "\nBinary files ") || strings.Contains(diff, "\nGIT binary patch") {
		return diff
	}
	what := "File renamed without changes"
	if !strings.Contains(diff, "\nsimilarity index 100%") {
		// With -w, which leaves out the lines that differ in it only
		what = "File renamed with whitespace changes only"
	}
	return fmt.Sprintf("%s\nfrom: %s\nto:   %s\n", what, old, path)
}

// renamedSince returns the name the file at path had at commit, or "" when it
// was there by the same name, or is new since
func renamedSince(repoRoot, commit, path string) string {
	cmd := exec.Command("git", "cat-file", "-e", commit+":"+path)
	cmd.Dir = repoRoot
	if cmd.Run() == nil {
		return ""
	}
	cmd = exec.Command("git", "diff", "--name-status", "-z", "--diff-filter=R", commit)
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return renameSource(string(output), path)
}
