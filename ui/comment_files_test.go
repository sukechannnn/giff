package ui

import (
	"strings"
	"testing"

	"github.com/rivo/tview"
	"github.com/sukechannnn/giff/comments"
	"github.com/sukechannnn/giff/git"
)

func TestMarkCommentedFiles(t *testing.T) {
	t.Setenv("GIFF_COMMENTS_DIR", t.TempDir())
	repo := t.TempDir()
	ids := map[string][]string{}
	for _, path := range []string{"dir/done.go", "dir/done.go", "dir/mixed.go", "dir/mixed.go", "wait.go"} {
		c, err := comments.Add(repo, comments.Comment{Path: path, StartLine: 1, EndLine: 1, Question: "why?"})
		if err != nil {
			t.Fatal(err)
		}
		ids[path] = append(ids[path], c.ID)
	}
	for _, id := range append(ids["dir/done.go"], ids["dir/mixed.go"][0]) {
		if _, err := comments.SetAnswer(repo, id, "because"); err != nil {
			t.Fatal(err)
		}
	}

	paths := []string{"dir/done.go", "dir/mixed.go", "none.go", "wait.go"}
	want := map[string]string{"done.go": "[limegreen]●", "mixed.go": "[gold]●", "wait.go": "[gold]●", "none.go": "", "dir/": ""}
	check := func(name, content string) {
		t.Helper()
		for file, mark := range want {
			for _, line := range strings.Split(content, "\n") {
				if !strings.Contains(line, file) {
					continue
				}
				if mark == "" && strings.Contains(line, "●") || !strings.Contains(line, mark) {
					t.Errorf("%s: %q, want the mark %q", name, line, mark)
				}
				if mark != "" && !strings.Contains(tview.NewTextView().SetDynamicColors(true).SetRegions(true).SetText(line).GetText(true), "─● "+file) {
					t.Errorf("%s: %q, want the mark right before the name", name, line)
				}
			}
		}
	}

	var infos []git.FileInfo
	var entries []FileEntry
	for _, p := range paths {
		infos = append(infos, git.FileInfo{Path: p, ChangeStatus: "modified"})
		entries = append(entries, FileEntry{Path: p, ChangeStatus: "modified"})
	}
	var list []FileEntry
	rows := map[int]int{}
	content := BuildFileListContent(infos[:1], infos, nil, 0, true, &list, rows, NewDirCollapseState(), "", "", nil)
	check("changes", markCommentedFiles(content, repo, list, rows))
	content = BuildFileListContentForBrowser(infos, 0, true, &list, rows, NewDirCollapseState(), "", nil)
	check("browser", markCommentedFiles(content, repo, list, rows))
	content = BuildFileListContentForCommit(entries, 0, true, &list, rows, NewDirCollapseState())
	check("read-only diff", markCommentedFiles(content, repo, list, rows))

	// Selected, without the keys: the row is white
	content = BuildFileListContentForCommit(entries, 1, false, &list, rows, NewDirCollapseState())
	if got := markCommentedFiles(content, repo, list, rows); !strings.Contains(got, "[darkgreen]●[black] done.go") {
		t.Errorf("%q, want a dark mark on the white row", got)
	}
}
