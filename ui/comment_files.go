package ui

import (
	"regexp"
	"strings"

	"github.com/sukechannnn/giff/comments"
)

// The file list marks the files with comments, as the diff pane marks their
// lines: yellow while any of them waits for an answer, green once they are
// all answered. The mark comes before the name, where a narrow list does not
// cut it off.

// fileRowPattern matches the row of a file list up to the name, with the
// color its text is in
var fileRowPattern = regexp.MustCompile(`^[^\[]*\[([^:\]]+):[^\]]*\](?:\["[^"]*"\])?[├└]─`)

// markCommentedFiles adds to content, a file list drawn with its entries on
// the lines lineNumberMap tells, the marks of the files with comments
func markCommentedFiles(content, repoRoot string, fileList []FileEntry, lineNumberMap map[int]int) string {
	answered := map[string]bool{}
	for _, c := range commentsOf(repoRoot) {
		all, seen := answered[c.Path]
		answered[c.Path] = (all || !seen) && c.Status == comments.StatusAnswered
	}
	if len(answered) == 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	for i, entry := range fileList {
		done, commented := answered[entry.Path]
		n, drawn := lineNumberMap[i]
		if entry.IsDirectory || !commented || !drawn || n >= len(lines) {
			continue
		}
		m := fileRowPattern.FindStringSubmatchIndex(lines[n])
		if m == nil {
			continue
		}
		textColor := lines[n][m[2]:m[3]]
		lines[n] = lines[n][:m[1]] + "[" + fileMarkColor(done, textColor) + "]●[" + textColor + "] " + lines[n][m[1]:]
	}
	return strings.Join(lines, "\n")
}

// fileMarkColor is the color of the mark on a row whose text is in textColor:
// darker on the white row of the selection without the keys
func fileMarkColor(answered bool, textColor string) string {
	onWhite := textColor == "black"
	switch {
	case answered && onWhite:
		return "darkgreen"
	case answered:
		return "limegreen"
	case onWhite:
		return "#8a6d00"
	}
	return "gold"
}

// refreshCommentLists draws again the file list of every view open, as the
// comments changed
func refreshCommentLists() {
	seen := map[*DiffViewContext]bool{}
	for _, ctx := range commentHosts {
		if !seen[ctx] && ctx.updateFileListView != nil {
			ctx.updateFileListView()
		}
		seen[ctx] = true
	}
}
