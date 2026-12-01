package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLocalChanges(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	write("a.txt", "one\ntwo\nthree\nfour\nfive\n")
	run("add", ".")
	run("commit", "-qm", "base")
	run("checkout", "-qb", "feature")
	// Committed on the branch, and pushed below: two changed, six added
	write("a.txt", "one\nTWO\nthree\nfour\nfive\nsix\n")
	run("commit", "-qam", "committed")
	// Not pushed: four removed, seven added
	write("a.txt", "one\nTWO\nthree\nfive\nsix\nseven\n")
	write("new.txt", "x\n")

	base, err := MergeBase(repo, "main")
	if err != nil {
		t.Fatal(err)
	}
	// Never pushed: what the commit did is marked as well
	if PushedCommit(repo) != "" {
		t.Error("a branch never pushed has a pushed commit")
	}
	never := LocalChanges(repo, base, "", "a.txt", false)
	if !never.Added(2) || !never.Removed(2) {
		t.Error("the commit of a branch never pushed is not marked")
	}
	// Pushed up to the commit
	remote := t.TempDir()
	run("init", "-q", "--bare", remote)
	run("remote", "add", "origin", remote)
	run("push", "-q", "origin", "feature")
	pushed := PushedCommit(repo)
	if pushed == "" {
		t.Fatal("no pushed commit after a push")
	}
	c := LocalChanges(repo, base, pushed, "a.txt", false)
	// Lines of the file as it is now: 1 one, 2 TWO, 3 three, 4 five, 5 six, 6 seven
	for line, want := range map[int]bool{2: false, 5: false, 6: true} {
		if got := c.Added(line); got != want {
			t.Errorf("Added(%d) = %v, want %v", line, got, want)
		}
	}
	// Lines of the file at the base: two was changed by the commit, four
	// removed since
	for line, want := range map[int]bool{2: false, 4: true} {
		if got := c.Removed(line); got != want {
			t.Errorf("Removed(%d) = %v, want %v", line, got, want)
		}
	}
	if !LocalChanges(repo, base, pushed, "new.txt", true).Added(1) {
		t.Error("a line of an untracked file is pushed")
	}

	_, untracked, err := GetLinkedChangedFiles(base, repo)
	if err != nil || len(untracked) != 1 || untracked[0] != "new.txt" {
		t.Errorf("untracked = %v, %v; want new.txt", untracked, err)
	}
}
