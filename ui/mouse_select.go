package ui

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
	"github.com/sukechannnn/giff/comments"
	"github.com/sukechannnn/giff/ui/commands"
	"github.com/sukechannnn/giff/util"
)

// Dragging with the mouse selects text within the pane it starts in, where
// the terminal would take whole rows of the screen, the file list and the
// borders included. In a diff pane the line numbers are left out, and in the
// comments under a line, or a text area, what is around the text. Letting go
// copies what is selected.

// rootView is what the application shows, for the mouse to find the pane
// under it: tview does not tell
var rootView tview.Primitive

// setRoot shows root over the whole screen
func setRoot(app *tview.Application, root tview.Primitive) {
	rootView = root
	mouseDrag = nil
	app.SetRoot(root, true)
}

// screenNow is the screen as last drawn, which the text selected is read from
var screenNow tcell.Screen

// mouseX and mouseY are where the mouse was last reported
var mouseX, mouseY int

// mouseDrag is the selection being dragged, nil without one
var mouseDrag *dragSelection

// dragSelection is a selection from one cell of the screen to another
type dragSelection struct {
	view         tview.Primitive
	top, bottom  int // the rows it may take, bottom included
	left, right  int // the columns it may take, right excluded
	startX       int
	startY       int
	endX         int
	endY         int
	moved        bool
	skipComments bool   // leaves out the rows of the comments under a line
	signs        bool   // the code comes after a '+' or a '-'
	source       string // the text shown, to tell a wrapped line from two
	wrapWidth    int    // the width source is wrapped to, 0 when it is not
	dedent       bool
}

// EnableMouse has the mouse select and copy text in app, which shows root
func EnableMouse(app *tview.Application, root tview.Primitive) {
	rootView = root
	app.EnableMouse(true)
	app.SetMouseCapture(func(event *tcell.EventMouse, action tview.MouseAction) (*tcell.EventMouse, tview.MouseAction) {
		// One event may come as several actions, without the event after
		// the first
		if event != nil {
			mouseX, mouseY = event.Position()
		}
		switch action {
		case tview.MouseLeftDown:
			mouseDrag = startDrag(mouseX, mouseY)
		case tview.MouseMove:
			if mouseDrag != nil {
				mouseDrag.moveTo(mouseX, mouseY)
			}
		case tview.MouseLeftUp:
			if d := mouseDrag; d != nil && d.moved && screenNow != nil {
				copyDragged(d.text(screenNow))
			}
			mouseDrag = nil
		case tview.MouseScrollUp:
			pressKey(app, tcell.KeyUp)
		case tview.MouseScrollDown:
			pressKey(app, tcell.KeyDown)
		}
		return nil, action
	})
}

// pressKey has the wheel move as the arrow keys, which terminals send for it
// to a full-screen application that does not take the mouse
func pressKey(app *tview.Application, key tcell.Key) {
	if rootView == nil || mouseDrag != nil {
		return
	}
	if handler := rootView.InputHandler(); handler != nil {
		handler(tcell.NewEventKey(key, 0, tcell.ModNone), func(p tview.Primitive) { app.SetFocus(p) })
	}
}

// copyDragged copies text and says so in the status of the view shown
func copyDragged(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	message, color := "Copied the selection to clipboard", "forestgreen"
	if n := strings.Count(text, "\n") + 1; n > 1 {
		message = fmt.Sprintf("Copied %d lines to clipboard", n)
	}
	if err := commands.CopyToClipboard(text); err != nil {
		message, color = "Failed to copy the selection: "+err.Error(), "tomato"
	}
	main := rootView
	if pages, ok := rootView.(*tview.Pages); ok {
		main = pages.GetPage("main")
	}
	for _, ctx := range commentHosts {
		if ctx.mainView == main && ctx.updateGlobalStatus != nil {
			ctx.updateGlobalStatus(message, color)
			return
		}
	}
}

// primitiveAt returns the innermost primitive of p shown at x, y
func primitiveAt(p tview.Primitive, x, y int) tview.Primitive {
	switch v := p.(type) {
	case nil:
		return nil
	case *tview.Pages:
		// The page in front comes first. What is under a modal is left alone,
		// but not what is around the comment being written.
		for _, name := range v.GetPageNames(true) {
			page := v.GetPage(name)
			found := primitiveAt(page, x, y)
			if _, writing := page.(*anchoredBox); found != nil || !writing {
				return found
			}
		}
		return nil
	case *tview.Flex:
		for i := v.GetItemCount() - 1; i >= 0; i-- {
			if found := primitiveAt(v.GetItem(i), x, y); found != nil {
				return found
			}
		}
		return nil
	case fitTitle:
		return primitiveAt(v.Primitive, x, y)
	case *anchoredBox:
		if primitiveAt(v.Box, x, y) != nil {
			return v.inner
		}
		return nil
	}
	left, top, width, height := p.GetRect()
	if x < left || x >= left+width || y < top || y >= top+height {
		return nil
	}
	return p
}

// startDrag starts a selection at x, y, within what is shown there
func startDrag(x, y int) *dragSelection {
	p := primitiveAt(rootView, x, y)
	box, ok := p.(interface{ GetInnerRect() (int, int, int, int) })
	if !ok || screenNow == nil {
		return nil
	}
	left, top, width, height := box.GetInnerRect()
	if width <= 0 || height <= 0 {
		return nil
	}
	d := &dragSelection{view: p, top: top, bottom: top + height - 1, left: left, right: left + width}
	y = min(max(y, d.top), d.bottom)

	if view, ok := p.(*tview.TextView); ok {
		if ctx := commentHosts[view]; ctx != nil {
			y = d.withinDiffPane(ctx, view, y)
		} else {
			d.source, d.wrapWidth = view.GetText(true), width
			d.dedent = view == commentChatHistory
		}
	}
	d.startX = min(max(x, d.left), d.right-1)
	d.startY = y
	d.endX, d.endY = d.startX, d.startY
	return d
}

// withinDiffPane narrows the selection starting on the row y of a diff pane
// to the comment under a line it is on, or else to the code, and returns the
// row it starts on
func (d *dragSelection) withinDiffPane(ctx *DiffViewContext, view *tview.TextView, y int) int {
	x0, x1 := d.left, d.right
	switch commentEdge(screenNow, x0, y) {
	case '┌':
		y = min(y+1, d.bottom)
	case '└':
		y = max(y-1, d.top)
	}
	if commentEdge(screenNow, x0, y) == '│' {
		first, last := y, y
		for first > d.top && commentEdge(screenNow, x0, first-1) == '│' {
			first--
		}
		for last < d.bottom && commentEdge(screenNow, x0, last+1) == '│' {
			last++
		}
		d.top, d.bottom = first, last
		d.left = min(x0+commentTextColumn, x1-1)
		d.right = min(d.left+commentTextWidth(x1-x0), x1)
		var said []string
		for _, c := range commentsOf(ctx.repoRoot) {
			said = append(said, messagesOf(c)...)
		}
		d.source, d.wrapWidth = strings.Join(said, "\n"), commentTextWidth(x1-x0)
		return y
	}
	d.skipComments = true
	// The line number is as wide on every row, but a wrapped row has it on
	// its first line only
	for _, row := range append([]int{y}, rowsBetween(d.top, d.bottom)...) {
		if commentEdge(screenNow, x0, row) != 0 {
			continue
		}
		if gutter := gutterPattern.FindString(rowText(screenNow, row, x0, x1)); gutter != "" {
			d.left = x0 + len([]rune(gutter))
			if !inFileView(ctx) {
				d.left++
				d.signs = true
			}
			d.left = min(d.left, x1-1)
			break
		}
	}
	return y
}

// gutterPattern is the line number a row of a diff pane starts with, with
// the marks that may stand in for its bar
var gutterPattern = regexp.MustCompile(`^ *\d* [│┃●] `)

func rowsBetween(first, last int) []int {
	var rows []int
	for y := first; y <= last; y++ {
		rows = append(rows, y)
	}
	return rows
}

// messagesOf returns what was said on c
func messagesOf(c comments.Comment) []string {
	var said []string
	for _, m := range c.Thread {
		said = append(said, m.Text)
	}
	return said
}

// commentEdge returns the left edge of the comment drawn on the row y of the
// pane starting at x0: '┌', '│' or '└', or 0 when the row is not of one. Its
// color tells it from the bar of a line number.
func commentEdge(screen tcell.Screen, x0, y int) rune {
	r, _, style, _ := screen.GetContent(x0+len(commentIndent), y)
	fg, _, _ := style.Decompose()
	if (r == '┌' || r == '│' || r == '└') && (fg == tcell.GetColor("gold") || fg == tcell.GetColor("forestgreen")) {
		return r
	}
	return 0
}

// moveTo extends the selection to x, y, as far as it may go
func (d *dragSelection) moveTo(x, y int) {
	switch {
	case y < d.top:
		x, y = d.left, d.top
	case y > d.bottom:
		x, y = d.right-1, d.bottom
	}
	x = min(max(x, d.left), d.right-1)
	d.moved = d.moved || x != d.startX || y != d.startY
	d.endX, d.endY = x, y
}

// eachRow calls f with each row selected and its columns, the last excluded
func (d *dragSelection) eachRow(screen tcell.Screen, f func(y, from, to int)) {
	x0, y0, x1, y1 := d.startX, d.startY, d.endX, d.endY
	if y0 > y1 || y0 == y1 && x0 > x1 {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	for y := y0; y <= y1; y++ {
		if d.skipComments {
			left, _, _, _ := d.view.(*tview.TextView).GetInnerRect()
			if commentEdge(screen, left, y) != 0 {
				continue
			}
		}
		from, to := d.left, d.right
		if d.signs && d.goesOn(y) {
			// The rest of a wrapped row starts where its sign is
			from--
		}
		if y == y0 {
			from = x0
			// The second half of a wide character takes all of it
			if _, _, _, w := screen.GetContent(from-1, y); w == 2 && from > d.left {
				from--
			}
		}
		if y == y1 {
			to = x1 + 1
		}
		f(y, from, to)
	}
}

// rowText returns the text of the row y of the screen from the column from
// to the column to, without the spaces after it
func rowText(screen tcell.Screen, y, from, to int) string {
	var b strings.Builder
	for x := from; x < to; {
		r, combining, _, w := screen.GetContent(x, y)
		if r == 0 {
			r = ' '
		}
		b.WriteRune(r)
		for _, c := range combining {
			b.WriteRune(c)
		}
		x += max(w, 1)
	}
	return strings.TrimRight(b.String(), " ")
}

// draw shows the selection on the screen
func (d *dragSelection) draw(screen tcell.Screen) {
	if !d.moved {
		return
	}
	d.eachRow(screen, func(y, from, to int) {
		to = min(to, from+max(uniseg.StringWidth(rowText(screen, y, from, to)), 1))
		for x := from; x < to; {
			r, combining, style, w := screen.GetContent(x, y)
			screen.SetContent(x, y, r, combining, style.Reverse(true))
			x += max(w, 1)
		}
	})
}

// text returns the text selected, a line wrapped to the width of its pane as
// the one line it is
func (d *dragSelection) text(screen tcell.Screen) string {
	var lines []string
	last := -1
	d.eachRow(screen, func(y, from, to int) {
		line := rowText(screen, y, from, to)
		if last >= 0 {
			if glue, ok := d.wrapped(screen, last, y); ok {
				lines[len(lines)-1] += glue + line
				last = y
				return
			}
		}
		lines = append(lines, line)
		last = y
	})
	if d.dedent {
		// The first line has no indentation when it is taken from its middle
		if len(lines) > 1 && !strings.HasPrefix(lines[0], " ") {
			lines = append(lines[:1:1], util.Dedent(lines[1:])...)
		} else {
			lines = util.Dedent(lines)
		}
	}
	return strings.Join(lines, "\n")
}

// goesOn returns whether the row y of a diff pane that wraps its lines is the
// rest of the row of the diff above it
func (d *dragSelection) goesOn(y int) bool {
	view, ok := d.view.(*tview.TextView)
	if !ok || !wrapLines || paneLayouts[view] == nil {
		return false
	}
	_, top, _, _ := view.GetInnerRect()
	line, _ := view.GetScrollOffset()
	line += y - top
	return line > 0 && paneLayouts[view].rowAt(line) == paneLayouts[view].rowAt(line-1)
}

// wrapped returns whether the row y goes on with the line of the row above,
// and what was between them before they were wrapped
func (d *dragSelection) wrapped(screen tcell.Screen, above, y int) (string, bool) {
	if d.skipComments {
		if above != y-1 || !d.goesOn(y) {
			return "", false
		}
		// Cut at the edge, wherever that is: a space there is of the line,
		// unless it is what a wide character left as it did not fit
		edge, _, _, _ := screen.GetContent(d.right-1, above)
		if _, _, _, w := screen.GetContent(d.right-2, above); w == 2 {
			return "", true
		}
		if _, _, _, next := screen.GetContent(d.left, y); edge == ' ' && next < 2 {
			return " ", true
		}
		return "", true
	}
	if d.wrapWidth == 0 {
		return "", false
	}
	a, b := rowText(screen, above, d.left, d.right), rowText(screen, y, d.left, d.right)
	if a == "" || b == "" {
		return "", false
	}
	// It is only wrapped when what comes next had no room above, with the
	// spaces before and after it
	next, _, _, _ := uniseg.FirstLineSegmentInString(b, -1)
	if uniseg.StringWidth(a)+uniseg.StringWidth(strings.TrimRight(next, " "))+2 <= d.wrapWidth {
		return "", false
	}
	for _, glue := range []string{"", " "} {
		if strings.Contains(d.source, a+glue+b) {
			return glue, true
		}
	}
	return "", false
}
