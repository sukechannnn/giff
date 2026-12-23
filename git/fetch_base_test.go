package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A branch stacked on one merged on the remote shows its own changes alone
// once the base is fetched
func TestFetchBaseLeavesOutWhatWasMerged(t *testing.T) {
	dir := t.TempDir()
	remote, repo, other := filepath.Join(dir, "remote.git"), filepath.Join(dir, "repo"), filepath.Join(dir, "other")
	run := func(in string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = in
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	commit := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run(repo, "add", name)
		run(repo, "commit", "-q", "-m", name)
	}
	run(dir, "init", "-q", "--bare", "-b", "main", remote)
	run(dir, "init", "-q", "-b", "main", repo)
	run(repo, "remote", "add", "origin", remote)
	commit("base.txt")
	run(repo, "push", "-q", "origin", "main")
	run(repo, "switch", "-q", "-c", "first")
	commit("first.txt")
	run(repo, "push", "-q", "origin", "first")
	run(repo, "switch", "-q", "-c", "second")
	commit("second.txt")

	// first is merged on the remote, which repo does not know
	run(dir, "clone", "-q", remote, other)
	run(other, "merge", "-q", "--no-ff", "-m", "merge", "origin/first")
	run(other, "push", "-q", "origin", "main")

	changed := func() string {
		t.Helper()
		fork, err := MergeBase(repo, "origin/main")
		if err != nil {
			t.Fatal(err)
		}
		output, _, err := GetLinkedChangedFiles(fork, repo)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(output)
	}
	if got := changed(); !strings.Contains(got, "first.txt") {
		t.Fatalf("changed files before the fetch = %q, want first.txt among them", got)
	}
	if err := FetchBase(repo, "origin/main", time.Minute); err != nil {
		t.Fatal(err)
	}
	if got := changed(); got != "A\tsecond.txt" {
		t.Errorf("changed files after the fetch = %q, want second.txt alone", got)
	}
	// A base that is not of the remote is left as it is
	if err := FetchBase(repo, "main", time.Minute); err != nil {
		t.Errorf("FetchBase(main) = %v, want nothing done", err)
	}
}
