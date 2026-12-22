package git

import (
	"errors"
	"fmt"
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
	return browseBranch(repoRoot, branch)
}

// OpenInBrowser opens, with the GitHub CLI, the pull request of the branch b
// in the browser, or the branch itself on GitHub when it has none. It
// returns what it opened, to tell.
func (b Branch) OpenInBrowser(repoRoot string) (string, error) {
	if b.PR == nil {
		return browseBranch(repoRoot, b.Name)
	}
	view := exec.Command("gh", "pr", "view", fmt.Sprint(b.PR.Number), "--web")
	view.Dir = repoRoot
	if output, err := view.CombinedOutput(); err != nil {
		if msg := failureReason(string(output)); msg != "" {
			return "", errors.New(msg)
		}
		return "", err
	}
	return fmt.Sprintf("#%d of %s", b.PR.Number, b.Name), nil
}

// browseBranch opens the branch on GitHub in the browser
func browseBranch(repoRoot, branch string) (string, error) {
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
