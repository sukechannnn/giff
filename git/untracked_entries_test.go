package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestUntrackedEntriesKeepDirectoriesWhole(t *testing.T) {
	repo := t.TempDir()
	write := func(path string) {
		t.Helper()
		full := filepath.Join(repo, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	write(".gitignore")
	write("tmp/.keep")
	write("app/main.rb")
	run("add", ".gitignore", "tmp/.keep", "app/main.rb")
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("/tmp/*\n!/tmp/.keep\nnode_modules/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	write("tmp/demo/run.rb")
	write("tmp/demo/lib/helper.rb")
	write("tmp/pid")
	write("node_modules/a/index.js")
	write("app/new.rb")

	got, err := UntrackedEntries(repo)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"app/new.rb", "node_modules/", "tmp/demo/", "tmp/pid"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("UntrackedEntries() = %v, want %v", got, want)
	}
	if got, want := DirEntries(repo, "tmp/demo/"), []string{"tmp/demo/lib/", "tmp/demo/run.rb"}; !reflect.DeepEqual(got, want) {
		t.Errorf("DirEntries() = %v, want %v", got, want)
	}
}
