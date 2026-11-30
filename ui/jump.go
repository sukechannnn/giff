package ui

// jumpPoint is a place 'go' jumped from or to: a row of the diff of a file,
// or of the whole file in the file view
type jumpPoint struct {
	path string
	// status tells apart the staged and the unstaged diff of a file, "" where
	// there is only one
	status   string
	row      int
	fileView bool
}

// jumpListMax is how many places a jump list remembers
const jumpListMax = 100

// jumpList is the places to go back to with Ctrl+O, and forward to again
// with Ctrl+I, as in Vim
type jumpList struct {
	back, forward []jumpPoint
}

// record remembers from as the place a jump left. A new jump leaves nothing
// to go forward to.
func (l *jumpList) record(from jumpPoint) {
	l.back = append(l.back, from)
	if len(l.back) > jumpListMax {
		l.back = l.back[len(l.back)-jumpListMax:]
	}
	l.forward = nil
}

// goBack returns the place to go back to from current, which becomes one to
// go forward to
func (l *jumpList) goBack(current jumpPoint) (jumpPoint, bool) {
	if len(l.back) == 0 {
		return jumpPoint{}, false
	}
	to := l.back[len(l.back)-1]
	l.back = l.back[:len(l.back)-1]
	l.forward = append(l.forward, current)
	return to, true
}

// goForward returns the place to go forward to from current, which becomes
// one to go back to
func (l *jumpList) goForward(current jumpPoint) (jumpPoint, bool) {
	if len(l.forward) == 0 {
		return jumpPoint{}, false
	}
	to := l.forward[len(l.forward)-1]
	l.forward = l.forward[:len(l.forward)-1]
	l.back = append(l.back, current)
	return to, true
}

// recordJumpFrom notes where the cursor is, and returns what records that
// place as one to go back to, if the cursor has left it by then
func recordJumpFrom(ctx *DiffViewContext) func() {
	if ctx.jumpPointNow == nil || ctx.recordJump == nil {
		return func() {}
	}
	from := ctx.jumpPointNow()
	return func() {
		if ctx.jumpPointNow() != from {
			ctx.recordJump(from)
		}
	}
}

// showLineInDiff puts the cursor on the row of the diff shown that shows
// line of the file, opening the fold that hides it. It returns false when the
// diff has no such row.
func showLineInDiff(ctx *DiffViewContext, line int) bool {
	find := func() int {
		for r, l := range rowFileLines(ctx) {
			if l == line {
				return r
			}
		}
		return -1
	}
	row := find()
	if row < 0 && ctx.foldState != nil {
		total := getFileTotalLines(*ctx.currentDiffText, *ctx.currentFile, ctx.repoRoot)
		for _, fold := range detectFoldableRanges(*ctx.currentDiffText, 3, total) {
			if line < fold.StartLine || line > fold.EndLine || fold.Fixed || ctx.foldState.IsExpanded(fold.ID) {
				continue
			}
			ctx.foldState.ToggleExpand(fold.ID)
			InvalidateUnifiedContentCache()
			InvalidateSplitContentCache()
			if row = find(); row < 0 {
				// Not in it after all
				ctx.foldState.ToggleExpand(fold.ID)
				InvalidateUnifiedContentCache()
				InvalidateSplitContentCache()
			}
			break
		}
	}
	if row < 0 {
		return false
	}
	showDiffRow(ctx, row)
	return true
}

// showDiffRow puts the cursor on row of the diff pane, with no selection
func showDiffRow(ctx *DiffViewContext, row int) {
	*ctx.cursorY = max(min(row, viewRowCount(ctx)-1), 0)
	*ctx.isSelecting = false
	*ctx.selectStart, *ctx.selectEnd = -1, -1
	if ctx.viewUpdater != nil {
		ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
	}
}
