package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// UntrackedEntries lists what Git does not track in the working tree,
// ignored or not. A directory with nothing tracked in it is one entry,
// ending with a slash, and is not walked: that is what keeps node_modules
// and the like from taking seconds.
func UntrackedEntries(repoRoot string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "--others", "--directory", "--no-empty-directory", "-z")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var entries []string
	for _, entry := range strings.Split(string(output), "\x00") {
		if entry != "" {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

// DirEntries lists what is right in the directory dir of the working tree,
// as UntrackedEntries does: the directories end with a slash. A repository
// inside is left out.
func DirEntries(repoRoot, dir string) []string {
	dir = strings.TrimSuffix(dir, "/")
	found, err := os.ReadDir(filepath.Join(repoRoot, filepath.FromSlash(dir)))
	if err != nil {
		return nil
	}
	var entries []string
	for _, entry := range found {
		path := dir + "/" + entry.Name()
		switch {
		case entry.Name() == ".git":
		case entry.IsDir():
			entries = append(entries, path+"/")
		default:
			entries = append(entries, path)
		}
	}
	sort.Strings(entries)
	return entries
}
