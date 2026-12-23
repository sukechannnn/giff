package ui

import (
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
	"github.com/sukechannnn/giff/util"
)

// wrapLines is whether the diff panes wrap the lines that run off their
// right edge, which W toggles. The rows the cursor and the selection count in
// stay the lines of the diff: a wrapped row takes several lines of its view,
// and paneLayouts tells which.
var wrapLines bool

// wrapMinColumns is the least room for the text next to the line numbers
// that is worth wrapping into
const wrapMinColumns = 10

// rowPaddingColumns is how many spaces the renderers put after a row to fill
// it with its background up to the right edge
const rowPaddingColumns = 500

// styleReset is the tag that ends every colour and attribute
const styleReset = "[-:-:-]"

// paneLayout is how a view was last wrapped
type paneLayout struct {
	// offsets[i] is the first line of the view that row i is on, with the
	// count of all the lines at the end. It is nil when nothing is wrapped:
	// a row is then the line of the same number.
	offsets []int
	// width is the width of the view the rows are wrapped to
	width int
	// asked is the width the view was last asked to be drawn again for
	asked int
	// wrapped keeps how each row was wrapped, by its text
	wrapped map[string]wrappedRow
}

// wrappedRow is a row wrapped to the width of its view
type wrappedRow struct {
	lines []string
	// blank is a line as blank as the row, to stand under it when the same
	// row of the other side of the split view takes more lines
	blank string
}

// paneLayouts has the layout of the views drawn wrapped
var paneLayouts = map[*tview.TextView]*paneLayout{}

// wrapsLines reports whether view, a diff pane, wraps its lines
func wrapsLines(view *tview.TextView) bool {
	return wrapLines && commentHosts[view] != nil
}

// first returns the first line of the view that row is on
func (l *paneLayout) first(row int) int {
	if l == nil || l.offsets == nil {
		return max(row, 0)
	}
	return l.offsets[min(max(row, 0), len(l.offsets)-1)]
}

// rowAt returns the row that line of the view shows
func (l *paneLayout) rowAt(line int) int {
	if l == nil || l.offsets == nil {
		return max(line, 0)
	}
	rows := len(l.offsets) - 1
	if rows <= 0 {
		return 0
	}
	// The last row that starts at line or above it
	return min(max(sort.SearchInts(l.offsets[:rows], line+1)-1, 0), rows-1)
}

// paneLineOfRow returns the first line of view that row is on: row itself
// unless the view is wrapped
func paneLineOfRow(view *tview.TextView, row int) int {
	return paneLayouts[view].first(row)
}

// paneViews returns the views of the diff pane of ctx
func paneViews(ctx *DiffViewContext) []*tview.TextView {
	var views []*tview.TextView
	for _, v := range []*tview.TextView{ctx.diffView, ctx.beforeView, ctx.afterView} {
		if v != nil {
			views = append(views, v)
		}
	}
	return views
}

// syncWrap is called before view is drawn. Once the wrapping is turned off,
// it turns the scroll position of the pane, counted in lines of the view, back
// into rows.
func syncWrap(view *tview.TextView) {
	ctx := commentHosts[view]
	if ctx == nil || wrapLines {
		return
	}
	for _, v := range paneViews(ctx) {
		if l := paneLayouts[v]; l != nil {
			line, _ := v.GetScrollOffset()
			v.ScrollTo(l.rowAt(line), 0)
			delete(paneLayouts, v)
		}
	}
}

// screenWatched is whether watchScreen is in place
var screenWatched bool

// watchScreen follows each draw of the screen: it moves the marks of the
// comments being answered, shows what the mouse selects, and has a wrapped pane drawn again when the width of one of
// its views is no longer the one its rows are wrapped to: once the view is
// first laid out, and as the terminal is resized
func watchScreen(app *tview.Application) {
	if screenWatched || app == nil {
		return
	}
	screenWatched = true
	mouseSet := false
	app.SetAfterDrawFunc(func(screen tcell.Screen) {
		screenNow = screen
		if !mouseSet {
			// Of the mouse, only what it is pressed for: tview asks for every
			// move, and draws the screen on each
			mouseSet = true
			screen.EnableMouse(tcell.MouseButtonEvents | tcell.MouseDragEvents)
		}
		animateAnsweringMarks(app, screen)
		if mouseDrag != nil {
			mouseDrag.draw(screen)
		}
		if !wrapLines {
			return
		}
		for view, l := range paneLayouts {
			ctx := commentHosts[view]
			_, _, width, _ := view.GetInnerRect()
			if ctx == nil || l.width == width || l.asked == width {
				continue
			}
			// Not again until it is drawn anew
			l.asked = width
			go app.QueueUpdateDraw(func() {
				if commentHosts[view] == ctx {
					redrawPaneAsIs(ctx)
				}
			})
		}
	})
}

// wrapPanes wraps texts, the rows of views as they are about to be shown,
// to the width of each view, and scrolls to keep the cursor row in sight, or
// the block of extra lines under the row under (-1 without one). The views of
// the split view stay side by side: a row takes as many lines on both sides.
func wrapPanes(views []*tview.TextView, texts [][]string, cursorY, under, extra int) {
	if len(views) == 0 {
		return
	}
	rows := 0
	for _, t := range texts {
		rows = max(rows, len(t))
	}
	layouts := make([]*paneLayout, len(views))
	wrapped := make([][]wrappedRow, len(views))
	for i, v := range views {
		_, _, width, _ := v.GetInnerRect()
		l := paneLayouts[v]
		// Wrapped otherwise before: the scroll position is told from the
		// old layout below, and then it is forgotten
		fresh := &paneLayout{width: width, wrapped: map[string]wrappedRow{}}
		if l != nil && l.width == width && len(l.wrapped) < 20000 {
			fresh.wrapped = l.wrapped
		}
		layouts[i] = fresh
		wrapped[i] = make([]wrappedRow, rows)
		for r := range wrapped[i] {
			text := ""
			if r < len(texts[i]) {
				text = texts[i][r]
			}
			w, ok := fresh.wrapped[text]
			if !ok {
				w = wrapTaggedLine(text, width)
				fresh.wrapped[text] = w
			}
			wrapped[i][r] = w
		}
	}

	// Every side has as many lines for a row as the side with the most
	offsets := make([]int, rows+1)
	out := make([]strings.Builder, len(views))
	for r := 0; r < rows; r++ {
		lines := 1
		for i := range views {
			lines = max(lines, len(wrapped[i][r].lines))
		}
		offsets[r+1] = offsets[r] + lines
		for i := range views {
			w := wrapped[i][r]
			for n := 0; n < lines; n++ {
				if n < len(w.lines) {
					out[i].WriteString(w.lines[n])
				} else {
					out[i].WriteString(w.blank)
				}
				if r < rows-1 || n < lines-1 {
					out[i].WriteByte('\n')
				}
			}
		}
	}

	// Where the pane is scrolled to, by the row at its top and how far into
	// it, as the rows may not take the lines they took
	main := views[len(views)-1]
	old := paneLayouts[main]
	line, _ := main.GetScrollOffset()
	topRow := old.rowAt(line)
	into := line - old.first(topRow)
	now := &paneLayout{offsets: offsets}
	top := now.first(topRow)
	if topRow < rows && rows > 0 {
		top += min(max(into, 0), offsets[topRow+1]-offsets[topRow]-1)
	}

	_, _, _, height := main.GetInnerRect()
	if cursorY >= 0 && cursorY < rows {
		first, last := offsets[cursorY], offsets[cursorY+1]-1
		if under == cursorY {
			// The comments under the cursor row
			last = offsets[min(cursorY+1+extra, rows)] - 1
		}
		if last >= top+height-1 {
			top = last - height + 2
		}
		if first < top {
			top = first
		}
	} else if under >= 0 && under < rows {
		// The comment being written, under its row
		if last := offsets[min(under+1+extra, rows)] - 1; last >= top+height {
			top = last - height + 1
		}
		top = min(top, offsets[under])
	} else if len(views) > 1 {
		// The split view starts from its top without a cursor
		top = 0
	}
	top = max(top, 0)

	for i, v := range views {
		layouts[i].offsets = offsets
		paneLayouts[v] = layouts[i]
		v.SetText(out[i].String())
		v.ScrollTo(top, 0)
	}
}

// scrollWrappedPane scrolls the wrapped pane of ctx by direction lines of
// the view, and has the cursor follow when its row leaves the view
func scrollWrappedPane(ctx *DiffViewContext, direction int) {
	views := []*tview.TextView{ctx.diffView}
	if *ctx.isSplitView && !inFileView(ctx) {
		views = []*tview.TextView{ctx.beforeView, ctx.afterView}
	}
	main := views[len(views)-1]
	l := paneLayouts[main]
	if l == nil || l.offsets == nil {
		return
	}
	rows := len(l.offsets) - 1
	total := l.offsets[rows]
	line, _ := main.GetScrollOffset()
	next := line + direction
	if next < 0 || next >= total || rows == 0 {
		return
	}
	for _, v := range views {
		v.ScrollTo(next, 0)
	}

	_, _, _, height := main.GetInnerRect()
	cursor := min(max(*ctx.cursorY, 0), rows-1)
	if direction > 0 && l.offsets[cursor] < next {
		// The first row that starts in the view
		for cursor < rows-1 && l.offsets[cursor] < next {
			cursor++
		}
	} else if bottom := next + max(height-2, 0); direction < 0 && l.offsets[cursor+1]-1 > bottom {
		// The last row that ends in it
		for cursor > 0 && l.offsets[cursor+1]-1 > bottom {
			cursor--
		}
	}
	if cursor != *ctx.cursorY {
		*ctx.cursorY = cursor
		if ctx.viewUpdater != nil {
			ctx.viewUpdater.UpdateWithSelection(*ctx.currentDiffText, *ctx.cursorY, *ctx.selectStart, *ctx.selectEnd, *ctx.isSelecting)
		}
	}
}

// toggleWrapLines turns the wrapping on or off and draws the pane of ctx
// again
func toggleWrapLines(ctx *DiffViewContext) {
	wrapLines = !wrapLines
	if ctx.viewUpdater != nil && ctx.currentFile != nil && *ctx.currentFile != "" && ctx.currentDiffText != nil {
		redrawPaneAsIs(ctx)
	}
	if ctx.updateGlobalStatus == nil {
		return
	}
	if wrapLines {
		ctx.updateGlobalStatus("Wrap long lines: on (W: off)", "forestgreen")
	} else {
		ctx.updateGlobalStatus("Wrap long lines: off", "forestgreen")
	}
}

// taggedPiece is a piece of a row as the renderers write it: a style or
// region tag, or a character as it shows
type taggedPiece struct {
	tag   string
	text  string
	width int
	// fill stands for the spaces that fill the row up to the right edge
	fill bool
}

// parseTaggedLine splits a row into its tags and the characters it shows
func parseTaggedLine(line string) []taggedPiece {
	var pieces []taggedPiece
	col := 0
	addText := func(text string) {
		state := -1
		for len(text) > 0 {
			var cluster string
			var width int
			cluster, text, width, state = uniseg.FirstGraphemeClusterInString(text, state)
			if cluster == "\t" {
				// Up to the next tab stop, as the view shows it
				for i := tview.TabSize - col%tview.TabSize; i > 0; i-- {
					pieces = append(pieces, taggedPiece{text: " ", width: 1})
					col++
				}
				continue
			}
			pieces = append(pieces, taggedPiece{text: cluster, width: width})
			col += width
		}
	}
	for len(line) > 0 {
		if line[0] == '[' {
			if m := util.MatchTviewTag(line); m != "" {
				pieces = append(pieces, taggedPiece{tag: m})
				line = line[len(m):]
				continue
			}
			if m := util.MatchTviewEscapedTag(line); m != "" {
				// "[xyz[]" shows as "[xyz]"
				addText(m[:len(m)-2] + "]")
				line = line[len(m):]
				continue
			}
			addText("[")
			line = line[1:]
			continue
		}
		end := strings.IndexByte(line, '[')
		if end < 0 {
			end = len(line)
		}
		addText(line[:end])
		line = line[end:]
	}
	return pieces
}

// gutterColumns returns how many columns the line numbers of a row take,
// up to the text: through the bar after them, or the mark in its place, and
// the space that follows. It is 0 for a row without them.
func gutterColumns(pieces []taggedPiece) int {
	col := 0
	for _, p := range pieces {
		if p.tag != "" {
			continue
		}
		col += p.width
		if col > 80 {
			break
		}
		switch p.text {
		case "│", "┃", "●":
			return col + 1
		}
	}
	return 0
}

// wrapTaggedLine wraps a row as the renderers write it, tags and all, to
// width columns: the lines after the first start under the text, past the
// line numbers, in the colours the row has there.
func wrapTaggedLine(line string, width int) wrappedRow {
	pieces := parseTaggedLine(line)

	// The spaces that fill the row with its background are not text to wrap
	var spaces []int
	for i := len(pieces) - 1; i >= 0 && len(spaces) < rowPaddingColumns; i-- {
		if pieces[i].tag != "" {
			continue
		}
		if pieces[i].text != " " {
			break
		}
		spaces = append(spaces, i)
	}
	filled := len(spaces) == rowPaddingColumns
	if filled {
		padding := map[int]bool{}
		for _, i := range spaces {
			padding[i] = true
		}
		first := spaces[len(spaces)-1]
		kept := pieces[:0:0]
		for i, p := range pieces {
			if i == first {
				kept = append(kept, taggedPiece{fill: true})
			} else if !padding[i] {
				kept = append(kept, p)
			}
		}
		pieces = kept
	}

	indent := gutterColumns(pieces)
	total := 0
	for _, p := range pieces {
		total += p.width
	}
	asIs := width-indent < wrapMinColumns || (total <= width && !filled)

	var lines []string
	var b, text strings.Builder
	var gutterTags, textTags []string
	col, seen, tagsAtFill := 0, 0, -1
	flush := func() {
		b.WriteString(tview.Escape(text.String()))
		text.Reset()
	}
	// under starts a line under the text of the row, in its colours
	under := func(to *strings.Builder, tags []string) {
		to.WriteString(styleReset)
		for _, t := range gutterTags {
			to.WriteString(t)
		}
		to.WriteString(strings.Repeat(" ", indent))
		for _, t := range tags {
			to.WriteString(t)
		}
	}
	for _, p := range pieces {
		switch {
		case p.tag != "":
			flush()
			b.WriteString(p.tag)
			if seen < indent {
				gutterTags = append(gutterTags, p.tag)
			} else {
				textTags = append(textTags, p.tag)
			}
		case p.fill:
			flush()
			b.WriteString(strings.Repeat(" ", max(width-col, 0)))
			col = width
			tagsAtFill = len(textTags)
		default:
			if col+p.width > width && col > indent {
				flush()
				lines = append(lines, b.String())
				b.Reset()
				under(&b, textTags)
				col = indent
			}
			text.WriteString(p.text)
			col += p.width
			seen += p.width
		}
	}
	flush()
	lines = append(lines, b.String())

	// As blank as the row: every tag of it leaves the colours as its end does
	var blank strings.Builder
	if tagsAtFill >= 0 {
		under(&blank, textTags[:tagsAtFill])
		blank.WriteString(strings.Repeat(" ", max(width-indent, 0)))
		for _, t := range textTags[tagsAtFill:] {
			blank.WriteString(t)
		}
	} else {
		under(&blank, textTags)
	}
	if asIs {
		lines = []string{line}
	}
	return wrappedRow{lines: lines, blank: blank.String()}
}
