package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// PRBaseRef returns the ref the current branch's pull request is compared
// against: the PR's base branch when the GitHub CLI knows the PR, otherwise
// the remote's default branch.
func PRBaseRef(repoRoot string) (string, error) {
	if base := ghPRBaseBranch(repoRoot); base != "" {
		for _, ref := range []string{"origin/" + base, base} {
			if refExists(ref, repoRoot) {
				return ref, nil
			}
		}
	}

	cmd := exec.Command("git", "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD")
	cmd.Dir = repoRoot
	if output, err := cmd.Output(); err == nil {
		if ref := strings.TrimSpace(string(output)); ref != "" {
			return ref, nil
		}
	}

	for _, ref := range []string{"origin/main", "origin/master", "main", "master"} {
		if refExists(ref, repoRoot) {
			return ref, nil
		}
	}
	return "", errors.New("could not find the base branch (no origin/HEAD, main or master)")
}

// ghPRBaseBranch returns the base branch of the current branch's pull request,
// or "" when the GitHub CLI is missing or there is no pull request
func ghPRBaseBranch(repoRoot string) string {
	cmd := exec.Command("gh", "pr", "view", "--json", "baseRefName", "--jq", ".baseRefName")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

// FetchBase brings base, as PRBaseRef returns it, up to date with the remote.
// Behind it, the diff of a branch that has a newer base in it, merged or
// rebased onto, also shows what came into the base since.
// It never asks for a password, and gives up when timeout has passed.
func FetchBase(repoRoot, base string, timeout time.Duration) error {
	branch, ok := strings.CutPrefix(base, "origin/")
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--no-auto-maintenance", "--recurse-submodules=no",
		"origin", "+refs/heads/"+branch+":refs/remotes/origin/"+branch)
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if os.Getenv("GIT_SSH_COMMAND") == "" && os.Getenv("GIT_SSH") == "" {
		if output, _ := gitConfig(repoRoot, "core.sshCommand"); output == "" {
			cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
		}
	}
	// What it started may hold the output open after it is killed
	cmd.WaitDelay = time.Second
	return cmd.Run()
}

// gitConfig returns the value of key in the configuration of the repository
func gitConfig(repoRoot, key string) (string, error) {
	cmd := exec.Command("git", "config", "--get", key)
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	return strings.TrimSpace(string(output)), err
}

func refExists(ref string, repoRoot string) bool {
	cmd := exec.Command("git", "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	cmd.Dir = repoRoot
	return cmd.Run() == nil
}

// PRDiffArgs returns the git arguments printing the pull request diff, the
// changes from where the branch forked off base up to HEAD (as GitHub shows
// them), followed by extra arguments
func PRDiffArgs(base string, extra ...string) []string {
	args := []string{"-c", "core.quotepath=false", "diff", base + "...HEAD"}
	return append(args, extra...)
}

// GetPRChangedFiles returns `git diff --name-status` output for the pull request diff
func GetPRChangedFiles(base string, repoRoot string) (string, error) {
	cmd := exec.Command("git", PRDiffArgs(base, "--name-status")...)
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to execute git diff %s...HEAD: %w", base, err)
	}
	return string(output), nil
}

// PRLogRange returns the range of the commits of the pull request, those of
// HEAD that base does not have (as GitHub lists them), for git log. It is ""
// when there are none, as on the base branch itself.
func PRLogRange(base string, repoRoot string) string {
	cmd := exec.Command("git", "rev-list", "--count", base+"..HEAD")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	if count := strings.TrimSpace(string(output)); count == "" || count == "0" {
		return ""
	}
	return base + "..HEAD"
}
