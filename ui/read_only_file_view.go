package ui

import (
	"github.com/rivo/tview"
	"github.com/sukechannnn/giff/git"
	"github.com/sukechannnn/giff/util"
)

// readOnlyFileViewState is what the whole file view of a read-only diff
// works on
type readOnlyFileViewState struct {
	app             *tview.Application
	repoRoot        string
	diffView        *tview.TextView
	ctx             *DiffViewContext
	fileListContext *FileListKeyContext

	fileList         *[]FileEntry
	selection        *int
	searchQuery      *string
	searchMatches    *[]int
	searchMatchIndex *int

	rebuildContentFlex     func()
	updateFileListView     func()
	updateSelectedFileDiff func()
	updateGlobalStatus     func(string, string)

	// Set to what puts the diff updater back, for updateSelectedFileDiff to
	// call before it shows a diff
	leaveFileView *func()
}

// setupReadOnlyFileView lets the diff pane of a read-only diff whose after
// side is the working tree show whole files of it: 'f' switches between the
// diff and the whole file under the cursor, 'go' shows a definition, and
// Ctrl+O goes back to where 'go' was pressed. Showing a file of the list
// again puts the diff back. It returns what puts the diff back from the
// whole file, keeping the diff pane's cursor where it was.
func setupReadOnlyFileView(s readOnlyFileViewState) func() {
	ctx := s.ctx
	diffTitle := s.diffView.GetTitle()

	// What the diff pane was before it showed a whole file
	on := false
	var updaterBefore DiffViewUpdater
	splitBefore := false
	cursorBefore := 0

	// Where 'go' was pressed, for Ctrl+O to go back to and Ctrl+I forward
	// again: rows of the diffs and of whole files
	var jumps jumpList

	clearSearch := func() {
		*s.searchQuery = ""
		*s.searchMatches = nil
		*s.searchMatchIndex = -1
	}

	leave := func() {
		if !on {
			return
		}
		on = false
		clearSearch()
		s.diffView.SetTitle(diffTitle)
		ctx.viewUpdater = updaterBefore
		if splitBefore {
			*ctx.isSplitView = true
			s.rebuildContentFlex()
		}
	}
	*s.leaveFileView = leave

	backToDiff := func() {
		if !on {
			return
		}
		inDiffPane := !*ctx.leftPaneFocused
		s.updateSelectedFileDiff()
		if inDiffPane {
			*ctx.cursorY = cursorBefore
			ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
			if *ctx.isSplitView {
				s.app.SetFocus(ctx.splitViewFlex)
			} else {
				s.app.SetFocus(s.diffView)
			}
		}
	}

	// show shows line (1-based) of path, as it is in the working tree
	show := func(path string, line int) bool {
		var content string
		isBinary, err := util.IsBinaryFile(path, s.repoRoot)
		if err == nil {
			if isBinary {
				content = util.FormatBinaryNotice(path)
			} else {
				content, err = util.ReadFileContent(path, s.repoRoot)
			}
		}
		if err != nil {
			s.updateGlobalStatus("Cannot open "+tview.Escape(path)+": it is not in the working tree", "tomato")
			return false
		}

		*ctx.leftPaneFocused = false
		if !on {
			on = true
			updaterBefore = ctx.viewUpdater
			splitBefore = *ctx.isSplitView
			cursorBefore = *ctx.cursorY
			// The whole file is drawn in the unified pane
			if splitBefore {
				*ctx.isSplitView = false
				s.rebuildContentFlex()
			}
			ctx.viewUpdater = &FileViewUpdater{
				diffView:    s.diffView,
				filePath:    ctx.currentFile,
				searchQuery: s.searchQuery,
			}
		}
		clearSearch()
		*ctx.currentFile = path
		*ctx.currentDiffText = content
		*ctx.isSelecting = false
		*ctx.selectStart = -1
		*ctx.selectEnd = -1
		*ctx.cursorY = max(min(line-1, len(fileViewLines(content))-1), 0)
		s.diffView.SetTitle(util.ColoredTitle(util.PaneTitleColor, path+" (f/Esc: back to diff)"))

		// The list points at the file when it is one of the diff's
		for i, entry := range *s.fileList {
			if !entry.IsDirectory && entry.Path == path {
				*s.selection = i
				break
			}
		}
		s.updateFileListView()
		ctx.viewUpdater.UpdateWithCursor(content, *ctx.cursorY)
		s.app.SetFocus(s.diffView)
		return true
	}

	ctx.toggleFileView = func() {
		if on {
			backToDiff()
		} else if *ctx.currentFile != "" {
			show(*ctx.currentFile, getCursorFileLineNumber(ctx))
		}
	}

	ctx.leaveFileView = func() bool {
		if !on {
			return false
		}
		backToDiff()
		return true
	}

	// From the file list too, where the main view opens its file browser
	if s.fileListContext != nil {
		s.fileListContext.toggleFileBrowser = ctx.toggleFileView
	}

	// selectDiffEntry shows the diff of the file at path in the diff pane,
	// false when the list has no such file
	selectDiffEntry := func(path string) bool {
		for i, entry := range *s.fileList {
			if entry.IsDirectory || entry.Path != path {
				continue
			}
			*s.selection = i
			s.updateFileListView()
			s.updateSelectedFileDiff()
			if *ctx.isSplitView {
				s.app.SetFocus(ctx.splitViewFlex)
			} else {
				s.app.SetFocus(s.diffView)
			}
			return true
		}
		return false
	}
	jumpPointNow := func() jumpPoint {
		return jumpPoint{path: *ctx.currentFile, row: *ctx.cursorY, fileView: on}
	}
	ctx.jumpPointNow = jumpPointNow
	ctx.recordJump = func(from jumpPoint) { jumps.record(from) }
	// showJumpPoint shows p again, false when its file is gone
	showJumpPoint := func(p jumpPoint) bool {
		if p.fileView {
			return show(p.path, p.row+1)
		}
		backToDiff()
		if *ctx.currentFile != p.path && !selectDiffEntry(p.path) {
			return false
		}
		showDiffRow(ctx, p.row)
		return true
	}

	ctx.diffHasFile = func(path string) bool {
		for _, entry := range *s.fileList {
			if !entry.IsDirectory && entry.Path == path {
				return !on
			}
		}
		return false
	}
	ctx.jumpInDiff = func(loc git.Location) bool {
		if on {
			return false
		}
		from := jumpPointNow()
		if *ctx.currentFile != loc.Path && !selectDiffEntry(loc.Path) {
			return false
		}
		if !showLineInDiff(ctx, loc.Line) {
			showJumpPoint(from)
			return false
		}
		jumps.record(from)
		return true
	}
	ctx.jumpTo = func(loc git.Location) {
		from := jumpPointNow()
		if show(loc.Path, loc.Line) {
			jumps.record(from)
		}
	}

	ctx.jumpBack = func() bool {
		for {
			to, ok := jumps.goBack(jumpPointNow())
			if !ok {
				return false
			}
			if showJumpPoint(to) {
				return true
			}
		}
	}
	ctx.jumpForward = func() bool {
		for {
			to, ok := jumps.goForward(jumpPointNow())
			if !ok {
				return false
			}
			if showJumpPoint(to) {
				return true
			}
		}
	}

	return backToDiff
}
