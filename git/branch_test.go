package git

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestOrderBranches(t *testing.T) {
	prs := []PullRequest{
		{Number: 5, Title: "Other", Head: "other", Base: "develop"},
		{Number: 4, Title: "Top of the stack", Head: "feature-c", Base: "feature-b"},
		{Number: 3, Title: "Middle", Head: "feature-b", Base: "feature-a"},
		{Number: 2, Title: "Bottom", Head: "feature-a", Base: "develop"},
	}
	// others leaves out the branch checked out, which is told apart below
	others := func(branches []Branch) []Branch {
		var out []Branch
		for _, b := range branches {
			if !b.Current {
				out = append(out, b)
			}
		}
		return out
	}
	names := func(branches []Branch) []string {
		// The others: the current one is told apart below
		var out []string
		for _, b := range branches {
			if !b.Current {
				out = append(out, b.Name)
			}
		}
		return out
	}

	t.Run("follows the bases of the current branch up to the default branch", func(t *testing.T) {
		all := orderBranches(LocalBranches{Names: []string{"mine", "feature-c", "develop", "feature-a"}, Current: "feature-c", Default: "develop"}, prs)
		got := others(all)
		_ = all
		want := []string{"feature-b", "feature-a", "develop", "other", "mine"}
		if !reflect.DeepEqual(names(got), want) {
			t.Fatalf("orderBranches() = %v, want %v", names(got), want)
		}
		if got[0].BaseDepth != 1 || got[1].BaseDepth != 2 || got[2].BaseDepth != 0 {
			t.Errorf("BaseDepth = %d, %d, %d, want 1, 2, 0", got[0].BaseDepth, got[1].BaseDepth, got[2].BaseDepth)
		}
		if got[0].Local || !got[1].Local {
			t.Errorf("Local = %v, %v, want false, true", got[0].Local, got[1].Local)
		}
		if got[0].PR == nil || got[0].PR.Number != 3 || got[2].PR != nil {
			t.Errorf("PR of feature-b = %v, of develop = %v", got[0].PR, got[2].PR)
		}
	})

	t.Run("puts the default branch first off the chain", func(t *testing.T) {
		all := orderBranches(LocalBranches{Names: []string{"mine", "develop"}, Current: "mine", Default: "develop"}, prs)
		got := others(all)
		_ = all
		want := []string{"develop", "feature-a", "feature-b", "feature-c", "other"}
		if !reflect.DeepEqual(names(got), want) {
			t.Errorf("orderBranches() = %v, want %v", names(got), want)
		}
	})

	t.Run("stops at a base it has listed already", func(t *testing.T) {
		loop := []PullRequest{
			{Number: 1, Head: "x", Base: "y"},
			{Number: 2, Head: "y", Base: "x"},
		}
		all := orderBranches(LocalBranches{Names: []string{"x"}, Current: "x", Default: "main"}, loop)
		got := others(all)
		_ = all
		if want := []string{"y"}; !reflect.DeepEqual(names(got), want) {
			t.Errorf("orderBranches() = %v, want %v", names(got), want)
		}
	})

	t.Run("puts the branches of the current issue first, and those of an issue together", func(t *testing.T) {
		issuePRs := []PullRequest{
			{Number: 9, Title: "Remote part", Head: "feature/20225-remote", Base: "develop", State: "OPEN"},
			{Number: 8, Title: "Shipped", Head: "fix/100-gone", Base: "develop", State: "MERGED"},
			{Number: 7, Title: "Named after nothing", Head: "yyy", Base: "develop", State: "OPEN",
				Closes: []struct {
					Number int `json:"number"`
				}{{Number: 20225}}},
			{Number: 6, Title: "Done", Head: "fix/22981-api", Base: "develop", State: "MERGED"},
		}
		locals := []string{"fix/22981-replica", "feature/20225-ingest", "other", "feature/20225-detect", "fix/22981-api", "yyy", "develop"}
		all := orderBranches(LocalBranches{Names: locals, Current: "feature/20225-detect", Default: "develop"}, issuePRs)
		got := others(all)
		_ = all
		// Of an issue, those with a pull request first, in the order the
		// pull requests were opened
		want := []string{"yyy", "feature/20225-remote", "feature/20225-ingest", "develop", "fix/22981-api", "fix/22981-replica", "other"}
		if !reflect.DeepEqual(names(got), want) {
			t.Fatalf("orderBranches() = %v, want %v", names(got), want)
		}
		// The branch checked out is listed where it stands in its issue:
		// after those with a pull request, the newest of those without
		var listed []string
		for _, b := range all {
			listed = append(listed, b.Name)
			if b.Current != (b.Name == "feature/20225-detect") {
				t.Errorf("%s: Current = %v", b.Name, b.Current)
			}
		}
		if wantAll := []string{"yyy", "feature/20225-remote", "feature/20225-ingest", "feature/20225-detect"}; !reflect.DeepEqual(listed[:4], wantAll) {
			t.Errorf("the branches of the issue = %v, want %v", listed[:4], wantAll)
		}
		for i, b := range got {
			if b.SameIssue != (i < 3) {
				t.Errorf("%s: SameIssue = %v", b.Name, b.SameIssue)
			}
		}
		// A merged pull request tells of its local branch, and lists no
		// branch of its own
		if got[4].PR == nil || got[4].PR.State != "MERGED" || got[4].Issue != 22981 {
			t.Errorf("fix/22981-api = %+v, want its merged pull request and issue", got[4])
		}
	})

	t.Run("lists one's own before those of others, those with a pull request first", func(t *testing.T) {
		groupPRs := []PullRequest{
			{Number: 9, Head: "theirs-new", Base: "main", State: "OPEN"},
			{Number: 8, Head: "mine-new", Base: "main", State: "OPEN", Mine: true},
			{Number: 5, Head: "mine-remote", Base: "main", State: "OPEN", Mine: true},
			{Number: 4, Head: "theirs-old", Base: "main", State: "MERGED"},
			{Number: 3, Head: "mine-old", Base: "main", State: "MERGED", Mine: true},
		}
		local := LocalBranches{
			Names:   []string{"theirs-bare-old", "mine-bare-old", "mine-new", "now", "theirs-old", "mine-bare-new", "theirs-bare-new", "mine-old", "main"},
			Current: "now", Default: "main",
			Created: map[string]int64{"theirs-bare-old": 10, "theirs-bare-new": 20, "mine-bare-old": 30, "mine-bare-new": 40},
			Mine:    map[string]bool{"mine-bare-old": true, "mine-bare-new": true, "theirs-old": true},
		}
		got := names(orderBranches(local, groupPRs))
		// The pull requests by when they were opened, the oldest first; the
		// branches without one by when they were created, the newest first.
		// Whose a branch with a pull request is, the pull request tells.
		want := []string{"main",
			"mine-old", "mine-remote", "mine-new",
			"mine-bare-new", "mine-bare-old",
			"theirs-old", "theirs-new",
			"theirs-bare-new", "theirs-bare-old"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("orderBranches() = %v, want %v", got, want)
		}
	})

	t.Run("lists the local branches without pull requests", func(t *testing.T) {
		all := orderBranches(LocalBranches{Names: []string{"b", "main", "a"}, Current: "a", Default: "main"}, nil)
		got := others(all)
		_ = all
		if want := []string{"main", "b"}; !reflect.DeepEqual(names(got), want) {
			t.Errorf("orderBranches() = %v, want %v", names(got), want)
		}
	})
}

func TestFailureReason(t *testing.T) {
	output := "error: Your local changes to the following files would be overwritten by checkout:\n\ta.txt\nPlease commit your changes or stash them before you switch branches.\nAborting\n"
	if got, want := failureDetail(output), "error: Your local changes to the following files would be overwritten by checkout:\n    a.txt\nPlease commit your changes or stash them before you switch branches."; got != want {
		t.Errorf("failureDetail() = %q, want %q", got, want)
	}
	if got, want := failureDetail("fatal: invalid reference: x\n"), "fatal: invalid reference: x"; got != want {
		t.Errorf("failureDetail() = %q, want %q", got, want)
	}
	if got, want := failureReason(output), "error: Your local changes to the following files would be overwritten by checkout:"; got != want {
		t.Errorf("failureReason() = %q, want %q", got, want)
	}
	if got, want := failureReason("something went wrong\n\n"), "something went wrong"; got != want {
		t.Errorf("failureReason() = %q, want %q", got, want)
	}
}

func TestLocalBranchesAndSwitch(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "test")
	run("commit", "--allow-empty", "-m", "first")
	run("branch", "topic")

	names, current, err := localBranches(repo)
	if err != nil {
		t.Fatalf("localBranches() error = %v", err)
	}
	if current != "main" || len(names) != 2 {
		t.Fatalf("localBranches() = %v, %q", names, current)
	}

	if err := SwitchBranch(repo, Branch{Name: "topic", Local: true}); err != nil {
		t.Fatalf("SwitchBranch() error = %v", err)
	}
	if _, current, _ := localBranches(repo); current != "topic" {
		t.Errorf("current branch = %q after switching, want topic", current)
	}
	if err := SwitchBranch(repo, Branch{Name: "no-such-branch"}); err == nil {
		t.Error("SwitchBranch() to a missing branch succeeded")
	}
}

func TestBranchIssue(t *testing.T) {
	for name, want := range map[string]int{
		"feature/20225-detect-external": 20225,
		"fix/22129":                     22129,
		"20225-x":                       20225,
		"fix/#123_x":                    123,
		"fix/22071-release4":            22071,
		"feature/run-on-ecs":            0,
		"release4":                      0,
		"fix/v2-thing":                  0,
		"main":                          0,
	} {
		if got := BranchIssue(name); got != want {
			t.Errorf("BranchIssue(%q) = %d, want %d", name, got, want)
		}
	}
}

func TestPullRequestsOfBranches(t *testing.T) {
	query := pullRequestsQuery([]string{"fix/1", `odd"name`})
	for _, want := range []string{`b0: pullRequests(headRefName: "fix/1",`, `b1: pullRequests(headRefName: "odd\"name",`} {
		if !strings.Contains(query, want) {
			t.Errorf("query lacks %s:\n%s", want, query)
		}
	}

	answer := `{"data":{"repository":{
		"b1":{"nodes":[{"number":7,"title":"Seven","headRefName":"b","baseRefName":"main","isDraft":false,"state":"MERGED"}]},
		"b0":{"nodes":[]},
		"b2":{"nodes":[{"number":9,"title":"Nine","headRefName":"c","baseRefName":"main","isDraft":true,"state":"OPEN"},
			{"number":3,"title":"Three","headRefName":"c","baseRefName":"main","isDraft":false,"state":"CLOSED"}]}}}}`
	prs := parsePullRequestsOf([]byte(answer), 3)
	var got []string
	for _, pr := range prs {
		got = append(got, fmt.Sprintf("%d %s %s", pr.Number, pr.Head, pr.State))
	}
	want := []string{"7 b MERGED", "9 c OPEN", "3 c CLOSED"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if prs := parsePullRequestsOf([]byte("not json"), 1); prs != nil {
		t.Errorf("got %v from a broken answer", prs)
	}
}

// A fake gh stands for the real one: it checks the branch out and then
// fails to fast-forward it, as gh pr checkout does on a diverged branch
func TestSwitchBranchToADivergedPullRequest(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "test")
	run("commit", "--allow-empty", "-m", "first")
	run("branch", "topic")

	bin := t.TempDir()
	fakeGH := func(script string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	pr := &PullRequest{Number: 7, Head: "topic"}

	fakeGH("git checkout -q topic\necho 'fatal: Not possible to fast-forward, aborting.' >&2\nexit 1\n")
	err := SwitchBranch(repo, Branch{Name: "topic", Local: true, PR: pr})
	var diverged *DivergedError
	if !errors.As(err, &diverged) {
		t.Fatalf("SwitchBranch() error = %v, want a DivergedError", err)
	}
	if got := CurrentBranch(repo); got != "topic" {
		t.Errorf("current branch = %q, want topic", got)
	}

	// Not checked out, it is a failure like any other
	run("checkout", "-q", "main")
	fakeGH("echo 'fatal: Not possible to fast-forward, aborting.' >&2\nexit 1\n")
	err = SwitchBranch(repo, Branch{Name: "topic", Local: true, PR: pr})
	if err == nil || errors.As(err, &diverged) {
		t.Errorf("SwitchBranch() error = %v, want a plain failure", err)
	}
}

// Whose a branch without a pull request is, Git tells by how it was created
// and by its last commit
func TestBranchOrigins(t *testing.T) {
	origin, repo := t.TempDir(), t.TempDir()
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=other", "GIT_AUTHOR_EMAIL=other@example.com",
			"GIT_COMMITTER_NAME=other", "GIT_COMMITTER_EMAIL=other@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run(origin, "init", "-b", "main")
	run(origin, "commit", "--allow-empty", "-m", "first")
	run(origin, "branch", "theirs")
	run(repo, "clone", origin, ".")
	run(repo, "config", "user.email", "me@example.com")
	run(repo, "switch", "theirs")
	run(repo, "switch", "-c", "cut", "origin/main")
	run(repo, "switch", "-c", "feature/x")

	created, mine := branchOrigins(repo)
	want := map[string]bool{"main": false, "theirs": false, "cut": true, "feature/x": true}
	if !reflect.DeepEqual(mine, want) {
		t.Errorf("mine = %v, want %v", mine, want)
	}
	for name := range want {
		if created[name] == 0 {
			t.Errorf("%s: no time of creation", name)
		}
	}
}
