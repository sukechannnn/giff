package ui

import (
	"reflect"
	"testing"

	"github.com/sukechannnn/giff/git"
)

// A path ending with a slash is a directory of the browser's list, though
// none of its files is listed
func TestBrowserListsADirectoryByItself(t *testing.T) {
	files := []git.FileInfo{
		{Path: "app/main.rb"},
		{Path: "node_modules/", ChangeStatus: untrackedStatus},
		{Path: "tmp/demo/", ChangeStatus: untrackedStatus},
		{Path: "tmp/pid", ChangeStatus: untrackedStatus},
	}
	var list []FileEntry
	BuildFileListContentForBrowser(files, 0, true, &list, map[int]int{}, NewDirCollapseState(), "", nil)
	var got []string
	for _, entry := range list {
		name := entry.Path
		if entry.IsDirectory {
			name += "/"
		}
		got = append(got, name)
	}
	want := []string{"app/", "app/main.rb", "node_modules/", "tmp/", "tmp/demo/", "tmp/pid"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("listed %v, want %v", got, want)
	}
}

func TestSoleSubdirectory(t *testing.T) {
	list := []FileEntry{
		{Path: "a", IsDirectory: true},
		{Path: "a/b", IsDirectory: true},
		{Path: "a/b/c", IsDirectory: true},
		{Path: "a/b/x.go"},
		{Path: "d", IsDirectory: true},
		{Path: "d/only.go"},
		{Path: "e", IsDirectory: true},
	}
	for index, want := range map[int]int{0: 1, 1: -1, 4: -1, 6: -1} {
		if got := soleSubdirectory(list, index); got != want {
			t.Errorf("soleSubdirectory(%d) = %d, want %d", index, got, want)
		}
	}
}
