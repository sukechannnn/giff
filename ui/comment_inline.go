package ui

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
	"github.com/sukechannnn/giff/comments"
)

// The comments left with 'i' show in the diff pane, after the pane is drawn:
// a mark on the line number of the lines that have one, and under the
// cursor's line, once opened with 'i', the comments on it with their
// answers, as GitHub shows a review comment under its code. While a comment is written, blank rows under
// its lines make room for the text area, which lies over them.
//
// The rows added come after the cursor's, and the pane is drawn anew on every
// move, so the rows above the cursor, which the cursor and the selection count
// in, never shift.

// commentEditing is the comment being written: the text area lies over the
// height blank rows after row. A reply comes under the comments it goes on
// with, skip rows of them.
type commentEditing struct {
	row    int
	height int
	reply  bool
	skip   int
}

// commentHosts maps the text views of a diff pane to its context, so any
// updater drawing into them can show the comments
var commentHosts = map[*tview.TextView]*DiffViewContext{}

// registerCommentViews lets the diff pane of ctx show the comments, those
// on what it shows already included
func registerCommentViews(ctx *DiffViewContext) {
	watchScreen(ctx.app)
	for _, view := range []*tview.TextView{ctx.diffView, ctx.beforeView, ctx.afterView} {
		if view != nil {
			commentHosts[view] = ctx
		}
	}
	// The first file was drawn before the pane was registered
	if ctx.isSplitView != nil && *ctx.isSplitView && ctx.afterView != nil {
		decorateComments(ctx.afterView, -1)
	} else if ctx.diffView != nil {
		decorateComments(ctx.diffView, -1)
	}
}

// unregisterCommentViews forgets the diff pane of ctx, once it is closed
func unregisterCommentViews(ctx *DiffViewContext) {
	for view, c := range commentHosts {
		if c == ctx {
			delete(commentHosts, view)
			delete(paneLayouts, view)
		}
	}
}

// refreshCommentPanes draws again every diff pane open, as its comments may
// have changed: answered by Claude Code, or deleted in another pane
func refreshCommentPanes() {
	seen := map[*DiffViewContext]bool{}
	for _, ctx := range commentHosts {
		if seen[ctx] {
			continue
		}
		seen[ctx] = true
		redrawPaneAsIs(ctx)
	}
	refreshCommentLists()
	if commentChatRefresh != nil {
		commentChatRefresh()
	}
}

// redrawPaneAsIs draws the diff pane of ctx again where it is: with its
// cursor when it has the keys, and where the file list left its scroll
// otherwise
func redrawPaneAsIs(ctx *DiffViewContext) {
	if ctx.redrawComments != nil {
		ctx.redrawComments()
		return
	}
	if ctx.viewUpdater == nil || ctx.currentFile == nil || *ctx.currentFile == "" || ctx.currentDiffText == nil {
		return
	}
	if ctx.leftPaneFocused == nil || !*ctx.leftPaneFocused {
		redrawDiffPane(ctx)
		return
	}
	views := []*tview.TextView{ctx.diffView}
	if *ctx.isSplitView && !inFileView(ctx) {
		views = []*tview.TextView{ctx.beforeView, ctx.afterView}
	}
	rows, cols := make([]int, len(views)), make([]int, len(views))
	for i, v := range views {
		rows[i], cols[i] = v.GetScrollOffset()
	}
	if ctx.searchQuery != nil && *ctx.searchQuery != "" && ctx.cursorY != nil {
		// What the file list greps stays highlighted, with the cursor on
		// the match it is on
		ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
	} else {
		ctx.viewUpdater.UpdateWithoutCursor(*ctx.currentDiffText)
	}
	for i, v := range views {
		v.ScrollTo(rows[i], cols[i])
	}
}

// commentCache keeps the comments of a repository read until their file
// changes
type commentCache struct {
	mod  time.Time
	file *comments.File
}

var commentCaches = map[string]*commentCache{}

// commentsOf returns the comments of the repository, read again when their
// file changed
func commentsOf(repoRoot string) []comments.Comment {
	path, err := comments.PathFor(repoRoot)
	if err != nil {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		delete(commentCaches, repoRoot)
		return nil
	}
	if c, ok := commentCaches[repoRoot]; ok && c.mod.Equal(info.ModTime()) {
		return c.file.Comments
	}
	f, err := comments.Read(repoRoot)
	if err != nil {
		return nil
	}
	commentCaches[repoRoot] = &commentCache{mod: info.ModTime(), file: f}
	return f.Comments
}

// rowFileLines returns, for every row of the diff pane, the line of the file
// as it is now that the row shows, 0 for a row that shows none: a fold, a '-'
// line
func rowFileLines(ctx *DiffViewContext) []int {
	if inFileView(ctx) {
		lines := make([]int, len(fileViewLines(*ctx.currentDiffText)))
		for i := range lines {
			lines[i] = i + 1
		}
		return lines
	}
	_, newLineMap := createLineNumberMapping(*ctx.currentDiffText)
	if *ctx.isSplitView {
		rows := getCachedSplitContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot).Rows
		lines := make([]int, len(rows))
		for r, row := range rows {
			switch {
			case row.FileLine > 0:
				lines[r] = row.FileLine
			case row.DiffStart >= 0:
				for i := row.DiffStart; i <= row.DiffEnd; i++ {
					if num, ok := newLineMap[i]; ok {
						lines[r] = num
					}
				}
			}
		}
		return lines
	}
	content := getCachedUnifiedContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot).Lines
	lines := make([]int, len(content))
	diffIdx := 0
	for r, line := range content {
		if line.FoldID != "" {
			lines[r] = line.FileLine
			continue
		}
		if num, ok := newLineMap[diffIdx]; ok && line.LineType != '-' {
			lines[r] = num
		}
		diffIdx++
	}
	return lines
}

// commentFileMods is when the file of each path was last looked at for
// comments to move, by repository and path
var commentFileMods = map[string]time.Time{}

// relocateComments moves the comments on the file at path to where their
// lines are now, when the file has changed since it was last looked at
func relocateComments(repoRoot, path string) {
	info, err := os.Stat(filepath.Join(repoRoot, path))
	if err != nil {
		return
	}
	key := repoRoot + "\x00" + path
	if commentFileMods[key].Equal(info.ModTime()) {
		return
	}
	commentFileMods[key] = info.ModTime()
	comments.Relocate(repoRoot, path)
}

// commentRows maps the row that shows the last line of each comment on the
// file shown to the comments
func commentRows(ctx *DiffViewContext) map[int][]comments.Comment {
	if len(commentsOf(ctx.repoRoot)) > 0 {
		relocateComments(ctx.repoRoot, *ctx.currentFile)
	}
	var mine []comments.Comment
	for _, c := range commentsOf(ctx.repoRoot) {
		if c.Path == *ctx.currentFile {
			mine = append(mine, c)
		}
	}
	if len(mine) == 0 {
		return nil
	}
	lines := rowFileLines(ctx)
	byLine := map[int]int{}
	for r, line := range lines {
		if line > 0 {
			byLine[line] = r
		}
	}
	rows := map[int][]comments.Comment{}
	for _, c := range mine {
		if r, ok := byLine[c.EndLine]; ok {
			rows[r] = append(rows[r], c)
		}
	}
	return rows
}

// closeOpenComment closes the comment opened under the cursor's line, and
// returns whether there was one
func closeOpenComment(ctx *DiffViewContext) bool {
	if !ctx.commentOpen || ctx.commentOpenRow != *ctx.cursorY || len(commentRows(ctx)[*ctx.cursorY]) == 0 {
		return false
	}
	ctx.commentOpen = false
	redrawDiffPane(ctx)
	return true
}

// decorateComments shows the comments in the diff pane view belongs to,
// once it is drawn, with the cursor on cursorY (-1 when it is not shown)
func decorateComments(view *tview.TextView, cursorY int) {
	ctx, ok := commentHosts[view]
	if !ok || ctx.currentFile == nil || *ctx.currentFile == "" || ctx.currentDiffText == nil {
		return
	}
	views := []*tview.TextView{ctx.diffView}
	main := ctx.diffView
	if *ctx.isSplitView && !inFileView(ctx) {
		views = []*tview.TextView{ctx.beforeView, ctx.afterView}
		main = ctx.afterView
	}
	// The comment opened closes once the cursor leaves its row
	if cursorY >= 0 && cursorY != ctx.commentOpenRow {
		ctx.commentOpen = false
	}
	rows := commentRows(ctx)
	localAfter, localBefore := localRows(ctx)
	if len(rows) == 0 && ctx.commentEditing == nil && len(localAfter) == 0 && len(localBefore) == 0 && !wrapLines {
		return
	}

	texts := make([][]string, len(views))
	for i, v := range views {
		texts[i] = strings.Split(v.GetText(false), "\n")
	}
	mainText := texts[len(texts)-1]

	// The mark on the line numbers: of the comments, then of what is not
	// pushed yet where no comment has taken its place
	for r, cs := range rows {
		if r < len(mainText) {
			mainText[r] = strings.Replace(mainText[r], "│", commentMark(cs), 1)
		}
	}
	for r := range localAfter {
		if r < len(mainText) {
			mainText[r] = strings.Replace(mainText[r], "│", localMark, 1)
		}
	}
	if len(texts) > 1 {
		for r := range localBefore {
			if r < len(texts[0]) {
				texts[0][r] = strings.Replace(texts[0][r], "│", localMark, 1)
			}
		}
	}

	// What goes under a row: the room for the comment being written, or the
	// comments on the cursor's line
	under, block := -1, []string(nil)
	_, _, width, _ := main.GetInnerRect()
	if e := ctx.commentEditing; e != nil {
		under = e.row
		block = make([]string, e.height)
		e.skip = 0
		if cs := rows[e.row]; e.reply && len(cs) > 0 {
			shown := commentBlock(cs, width)
			e.skip = len(shown)
			block = append(shown, block...)
		}
	} else if cs, ok := rows[cursorY]; ok && cursorY >= 0 && ctx.commentOpen && (ctx.leftPaneFocused == nil || !*ctx.leftPaneFocused) {
		under = cursorY
		block = commentBlock(cs, width)
	}
	if under >= 0 && under < len(mainText) {
		for i := range texts {
			lines := make([]string, len(block))
			if i == len(texts)-1 {
				copy(lines, block)
			}
			texts[i] = append(texts[i][:under+1], append(lines, texts[i][under+1:]...)...)
		}
	}

	// Wrapped, a row takes the lines it needs, and the scroll goes by them
	if wrapLines {
		wrapPanes(views, texts, cursorY, under, len(block))
		return
	}

	for i, v := range views {
		row, col := v.GetScrollOffset()
		v.SetText(strings.Join(texts[i], "\n"))
		if under >= 0 {
			row = scrollToShow(v, row, under, len(block))
		}
		v.ScrollTo(row, col)
	}
}

// scrollToShow returns the scroll row that shows the rows from under to under
// plus extra, keeping under in sight, from row
func scrollToShow(view *tview.TextView, row, under, extra int) int {
	_, _, _, height := view.GetInnerRect()
	if height <= 0 {
		return row
	}
	if last := under + extra; last >= row+height {
		row = last - height + 1
	}
	return max(min(row, under), 0)
}

// commentMark is the mark on the line number of a line with comments: green
// once they are all answered
func commentMark(cs []comments.Comment) string {
	for _, c := range cs {
		if c.Status != comments.StatusAnswered {
			return "[gold]●[-]"
		}
	}
	return "[forestgreen]●[-]"
}

// commentThreadShown is how many messages of a comment show under its line
// at most: the first, and the latest after it. The chat (I) has them all.
const commentThreadShown = 4

// commentIndent is what the comments under a line are indented by
const commentIndent = "  "

// commentTextColumn is the column the text of a comment starts at, after its
// edge and its "Q. " or "A. "
const commentTextColumn = len(commentIndent) + 5

// commentTextWidth is the width the text of a comment is wrapped to, in a
// pane width columns wide
func commentTextWidth(width int) int {
	return max(commentBoxWidth(width)-commentTextColumn+len(commentIndent)-2, 17)
}

// commentBoxWidth is how wide the box of a comment is, its edges included,
// in a pane width columns wide: a column is left after it, as before it
func commentBoxWidth(width int) int {
	return width - len(commentIndent) - 1
}

// commentBorder returns the top or the bottom of the box of a comment, from
// its corner left to its corner right, with text on it
func commentBorder(left, text, right string, textWidth int) string {
	line := left + text
	// The text of the comment, and what is around it
	room := textWidth + commentTextColumn - len(commentIndent) + 2 - uniseg.StringWidth(line) - 1
	if room < 0 {
		runes := []rune(line)
		line, room = string(runes[:max(len(runes)+room, 1)]), 0
	}
	return line + strings.Repeat("─", room) + right
}

// commentBlock draws the comments cs as boxes width columns wide, to show
// under the line they are on: each with its exchange, the earlier messages
// of a long one left to the chat I opens
func commentBlock(cs []comments.Comment, width int) []string {
	const indent = commentIndent
	textWidth := commentTextWidth(width)
	var lines []string
	for i, c := range cs {
		color, state := "gold", "waiting for /giff"
		switch c.Status {
		case comments.StatusAnswered:
			color, state = "forestgreen", "answered"
		case comments.StatusInProgress:
			color, state = "gold", answeringMark+" Claude Code is answering"
		}
		lines = append(lines, indent+"["+color+"]"+commentBorder("┌", " "+state+" ", "┐", textWidth)+"[-]")
		// row is a line of the text after its label, up to the right edge
		row := func(label, text string) {
			pad := strings.Repeat(" ", max(textWidth+3-tview.TaggedStringWidth(label+text), 0))
			lines = append(lines, indent+"["+color+"]│[-] "+label+text+pad+" ["+color+"]│[-]")
		}
		add := func(label, text string) {
			wrapped := []string{}
			// A tab would move the right edge by as many columns as it takes
			for _, para := range strings.Split(strings.ReplaceAll(text, "\t", "    "), "\n") {
				w := tview.WordWrap(tview.Escape(para), textWidth)
				if len(w) == 0 {
					w = []string{""}
				}
				wrapped = append(wrapped, w...)
			}
			for i, w := range wrapped {
				prefix := "   "
				if i == 0 {
					prefix = label
				}
				// The space a line is wrapped at is left at its end
				row(prefix, strings.TrimRight(w, " "))
			}
		}
		message := func(m comments.Message) {
			if m.From == comments.FromClaude {
				add("[forestgreen]A.[-] ", m.Text)
			} else {
				add("[gold]Q.[-] ", m.Text)
			}
		}
		// The comment, then the latest of the exchange
		for i, m := range c.Thread {
			hidden := len(c.Thread) - commentThreadShown
			switch {
			case i == 0 || hidden <= 0 || i > hidden:
				message(m)
			case i == 1:
				row("", "[gray]… "+plural(hidden, "earlier message")+" in the chat (I)[-]")
			}
		}
		foot := ""
		// The keys go to the last comment of the line
		if i == len(cs)-1 {
			foot = "─ i:reply  I:chat  D:delete  Esc:close "
		}
		lines = append(lines, indent+"["+color+"]"+commentBorder("└", foot, "┘", textWidth)+"[-]")
	}
	return lines
}
