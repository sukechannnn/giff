package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiffOfRenamedFiles(t *testing.T) {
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
		return strings.TrimSpace(string(out))
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	body := func(word string) string {
		return strings.Repeat(word+" line\n", 10) + "last\n"
	}
	run("init", "-q", "-b", "main")
	write("same.txt", body("same"))
	write("edited.txt", body("edited"))
	write("spaced.txt", body("spaced"))
	run("add", ".")
	run("commit", "-qm", "first")
	base := run("rev-parse", "HEAD")

	run("mv", "same.txt", "same 日本.txt")
	run("mv", "edited.txt", "edited2.txt")
	run("mv", "spaced.txt", "spaced2.txt")
	write("edited2.txt", body("edited")+"more\n")
	write("spaced2.txt", body("spaced")[:len(body("spaced"))-5]+"  last\n")
	write("brand new.txt", "n\n")
	run("add", ".")

	check := func(where string, diff func(path string, w bool) (string, error)) {
		t.Helper()
		get := func(path string, w bool) string {
			t.Helper()
			text, err := diff(path, w)
			if err != nil {
				t.Fatalf("%s: diff of %s: %v", where, path, err)
			}
			return text
		}
		if got, want := get("same 日本.txt", false), "File renamed without changes\nfrom: same.txt\nto:   same 日本.txt\n"; got != want {
			t.Errorf("%s: renamed only: %q, want %q", where, got, want)
		}
		if got := get("edited2.txt", false); !strings.Contains(got, "\n+more") || strings.Contains(got, "\n+edited") {
			t.Errorf("%s: renamed and edited, want the line added only:\n%s", where, got)
		}
		if got := get("spaced2.txt", true); !strings.HasPrefix(got, "File renamed with whitespace changes only\nfrom: spaced.txt\n") {
			t.Errorf("%s: whitespace ignored: %q", where, got)
		}
		if got := get("brand new.txt", false); !strings.Contains(got, "\n+n") {
			t.Errorf("%s: a new file is not shown added:\n%s", where, got)
		}
	}
	check("staged", func(path string, w bool) (string, error) { return GetStagedDiffWithOptions(path, repo, w) })
	readOnly := func(args func(opts []string, paths ...string) []string) func(string, bool) (string, error) {
		return func(path string, w bool) (string, error) {
			var opts []string
			if w {
				opts = []string{"-w"}
			}
			return FileDiff(repo, path, opts, args)
		}
	}
	check("linked", readOnly(func(opts []string, paths ...string) []string {
		return LinkedDiffArgs(base, append(append(append([]string{}, opts...), "--"), paths...)...)
	}))
	run("commit", "-qm", "renames")
	check("commit", readOnly(func(opts []string, paths ...string) []string {
		args := append([]string{"-c", "core.quotepath=false", "show", "--format="}, opts...)
		return append(append(args, "HEAD", "--"), paths...)
	}))

	// Pushed as renamed, then one more line: only that one is not pushed
	pushed := run("rev-parse", "HEAD")
	write("edited2.txt", body("edited")+"more\nlocal\n")
	c := LocalChanges(repo, base, pushed, "edited2.txt", false)
	if c.Added(12) || !c.Added(13) {
		t.Errorf("not pushed: %+v, want line 13 only", c)
	}
	// Not pushed as renamed: the lines the rename kept are not marked
	c = LocalChanges(repo, base, base, "edited2.txt", false)
	if c.Added(1) || !c.Added(12) {
		t.Errorf("rename not pushed: %+v, want lines 12 and 13", c)
	}
}
