package git

import (
	"errors"
	"os/exec"
	"strings"
)

// OpenBranchInBrowser opens, with the GitHub CLI, the pull request of the
// branch checked out in the browser, or the branch itself on GitHub when it
// has no pull request yet. It returns what it opened, to tell.
func OpenBranchInBrowser(repoRoot string) (string, error) {
	cmd := exec.Command("git", "symbolic-ref", "--quiet", "--short", "HEAD")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return "", errors.New("no branch is checked out (detached HEAD)")
	}
	branch := strings.TrimSpace(string(output))

	view := exec.Command("gh", "pr", "view", "--web")
	view.Dir = repoRoot
	if view.Run() == nil {
		return "the pull request of " + branch, nil
	}
	browse := exec.Command("gh", "browse", "--branch", branch)
	browse.Dir = repoRoot
	if output, err := browse.CombinedOutput(); err != nil {
		if msg := failureReason(string(output)); msg != "" {
			return "", errors.New(msg)
		}
		return "", err
	}
	return branch + " on GitHub (it has no pull request yet)", nil
}
