package ui

import "github.com/rivo/tview"

// paneHeight is how many rows the diff pane shows
func paneHeight(ctx *DiffViewContext) int {
	_, _, _, height := scrollViews(ctx)[0].GetInnerRect()
	return height
}

// scrollViews are the views the diff pane scrolls together: both sides in
// split view, the one view otherwise (the file view is never split)
func scrollViews(ctx *DiffViewContext) []*tview.TextView {
	if *ctx.isSplitView && !inFileView(ctx) {
		return []*tview.TextView{ctx.beforeView, ctx.afterView}
	}
	return []*tview.TextView{ctx.diffView}
}

// halfPageRows and fullPageRows are how far Ctrl+D / Ctrl+U and Ctrl+N / Ctrl+P (PgDn / PgUp)
// go: a full page keeps two rows of the last page in view, as Vim's Ctrl+F
func halfPageRows(ctx *DiffViewContext) int { return max(paneHeight(ctx)/2, 1) }
func fullPageRows(ctx *DiffViewContext) int { return max(paneHeight(ctx)-2, 1) }

// scrollRows scrolls the diff pane by rows lines in direction (1 down, -1 up),
// as far as Ctrl+E and Ctrl+Y go (the last line at the top). The cursor stays
// where it is unless the scroll takes it off the screen, and then it goes to
// the first or last row that is still in view, as with Ctrl+E and Ctrl+Y.
// With wrapped lines (W) a row can take several lines, so it counts lines, as
// the pane scrolls by them.
func scrollRows(ctx *DiffViewContext, direction, rows int) {
	rows = max(rows, 1)
	total := viewRowCount(ctx)
	if total == 0 {
		return
	}
	views := scrollViews(ctx)
	main := views[len(views)-1]
	_, _, _, height := main.GetInnerRect()
	top, _ := main.GetScrollOffset()

	// The lines of the pane, and where its rows start in them
	lines := total
	layout := paneLayouts[main]
	wrapped := wrapsLines(ctx.diffView)
	if wrapped {
		if layout == nil || layout.offsets == nil {
			return
		}
		lines = layout.offsets[len(layout.offsets)-1]
	}

	next := max(top-rows, 0)
	if direction > 0 {
		next = max(top, min(top+rows, lines-1))
	}
	for _, v := range views {
		v.ScrollTo(next, 0)
	}

	bottom := next + max(height-2, 0) // the lowest line the cursor may be on
	cursor := min(max(*ctx.cursorY, 0), total-1)
	if wrapped {
		if layout.offsets[cursor] < next {
			// The first row that starts in the view
			for cursor < total-1 && layout.offsets[cursor] < next {
				cursor++
			}
		} else if layout.offsets[cursor+1]-1 > bottom {
			// The last row that ends in it
			for cursor > 0 && layout.offsets[cursor+1]-1 > bottom {
				cursor--
			}
		}
	} else {
		cursor = min(max(cursor, next), max(bottom, next))
		cursor = min(cursor, total-1)
	}
	if cursor != *ctx.cursorY {
		*ctx.cursorY = cursor
		if *ctx.isSelecting {
			*ctx.selectEnd = cursor
		}
	}
	if ctx.viewUpdater != nil {
		ctx.viewUpdater.UpdateWithSelection(*ctx.currentDiffText, *ctx.cursorY, *ctx.selectStart, *ctx.selectEnd, *ctx.isSelecting)
	}
}
