package ui

import (
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"strings"
	"testing"
	"time"
)

// longDiff is a diff that adds n lines to f.go: n rows in the pane
func longDiff(n int) string {
	var b strings.Builder
	b.WriteString("diff --git a/f.go b/f.go\n--- a/f.go\n+++ b/f.go\n")
	fmt.Fprintf(&b, "@@ -0,0 +1,%d @@\n", n)
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "+line %d\n", i)
	}
	return b.String()
}

// pagingContext is a context on a 10-row pane showing a diff of 36 rows
func pagingContext() *DiffViewContext {
	diff := longDiff(36)
	ctx := newWordCursorContext(diff)
	ctx.diffView.ScrollTo(0, 0) // an undrawn TextView reports no scroll offset
	ctx.splitViewFlex = tview.NewFlex()
	// What the key handler reads
	notSearching, notPending, notFocused, ignore := false, false, false, false
	pressedAt := time.Time{}
	ctx.isSearchMode, ctx.gPressed, ctx.lastGTime = &notSearching, &notPending, &pressedAt
	ctx.leftPaneFocused, ctx.ignoreWhitespace = &notFocused, &ignore
	return ctx
}

func scrollTop(ctx *DiffViewContext) int {
	row, _ := ctx.diffView.GetScrollOffset()
	return row
}

func TestScrollRowsMovesTheCursorOnlyWhenOffScreen(t *testing.T) {
	ctx := pagingContext()
	if got := viewRowCount(ctx); got != 36 {
		t.Fatalf("the diff has %d rows, want 36", got)
	}
	*ctx.cursorY = 7

	scrollRows(ctx, 1, halfPageRows(ctx)) // Ctrl+D: 5 rows, row 7 stays in view
	if top, cursor := scrollTop(ctx), *ctx.cursorY; top != 5 || cursor != 7 {
		t.Errorf("after Ctrl+D: top %d, cursor %d; want 5, 7", top, cursor)
	}
	scrollRows(ctx, 1, halfPageRows(ctx)) // row 7 goes off the top
	if top, cursor := scrollTop(ctx), *ctx.cursorY; top != 10 || cursor != 10 {
		t.Errorf("after the second Ctrl+D: top %d, cursor %d; want 10, 10", top, cursor)
	}
	scrollRows(ctx, -1, halfPageRows(ctx)) // Ctrl+U: row 10 stays in view
	if top, cursor := scrollTop(ctx), *ctx.cursorY; top != 5 || cursor != 10 {
		t.Errorf("after Ctrl+U: top %d, cursor %d; want 5, 10", top, cursor)
	}
}

func TestFullPageKeepsTwoRowsInView(t *testing.T) {
	ctx := pagingContext()
	scrollRows(ctx, 1, fullPageRows(ctx)) // PgDn: 8 rows of a pane of 10
	if top, cursor := scrollTop(ctx), *ctx.cursorY; top != 8 || cursor != 8 {
		t.Errorf("after PgDn: top %d, cursor %d; want 8, 8", top, cursor)
	}
	scrollRows(ctx, -1, fullPageRows(ctx)) // row 8 is the bottom of the first page
	if top, cursor := scrollTop(ctx), *ctx.cursorY; top != 0 || cursor != 8 {
		t.Errorf("after PgUp: top %d, cursor %d; want 0, 8", top, cursor)
	}
}

func TestScrollRowsStopsAtTheEnds(t *testing.T) {
	ctx := pagingContext()

	// Down: as far as Ctrl+E goes, the last row at the top
	for range 10 {
		scrollRows(ctx, 1, halfPageRows(ctx))
	}
	if top, cursor := scrollTop(ctx), *ctx.cursorY; top != 35 || cursor != 35 {
		t.Errorf("at the end: top %d, cursor %d; want 35, 35", top, cursor)
	}

	// Up: the pane stops at the first row, the cursor at the bottom of it
	for range 10 {
		scrollRows(ctx, -1, halfPageRows(ctx))
	}
	if top, cursor := scrollTop(ctx), *ctx.cursorY; top != 0 || cursor != 8 {
		t.Errorf("at the start: top %d, cursor %d; want 0, 8", top, cursor)
	}
}

func TestScrollRowsExtendsTheSelection(t *testing.T) {
	ctx := pagingContext()
	*ctx.isSelecting = true
	*ctx.selectStart, *ctx.selectEnd = 0, 0
	scrollRows(ctx, 1, halfPageRows(ctx))
	if *ctx.selectStart != 0 || *ctx.selectEnd != 5 {
		t.Errorf("selection %d-%d after Ctrl+D, want 0-5", *ctx.selectStart, *ctx.selectEnd)
	}
}

func TestScrollRowsTakesTheWordCursorToTheNewRow(t *testing.T) {
	ctx := pagingContext()
	moveWordCursor(ctx, 1) // on "line" in the first row with one
	scrollRowsKeepingWordCursor(ctx, 1, halfPageRows(ctx))
	if !wordCursorActive(ctx) || ctx.wordRow != *ctx.cursorY {
		t.Errorf("word cursor active %v on row %d, cursor on row %d; want it on the cursor's row", wordCursorActive(ctx), ctx.wordRow, *ctx.cursorY)
	}
}

func TestPageKeysKeepTheWordCursor(t *testing.T) {
	// Through the key handler, which drops the word cursor on any key it
	// does not list
	keys := []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyCtrlD, 0, tcell.ModCtrl),
		tcell.NewEventKey(tcell.KeyCtrlN, 0, tcell.ModCtrl),
		tcell.NewEventKey(tcell.KeyPgDn, 0, tcell.ModNone),
	}
	for _, key := range keys {
		ctx := pagingContext()
		ctx.restoreStatus = func() {}
		SetupDiffViewKeyBindings(ctx)
		moveWordCursor(ctx, 1)
		ctx.diffView.GetInputCapture()(key)
		if !wordCursorActive(ctx) || ctx.wordRow != *ctx.cursorY || *ctx.cursorY == 0 {
			t.Errorf("%s: word cursor active %v on row %d, cursor on row %d; want it kept, on the cursor's row after the scroll",
				key.Name(), wordCursorActive(ctx), ctx.wordRow, *ctx.cursorY)
		}
	}
}

func TestPageKeysScrollTheDiff(t *testing.T) {
	for _, tc := range []struct {
		key  tcell.Key
		want int
	}{
		{tcell.KeyCtrlD, 5}, {tcell.KeyCtrlN, 8}, {tcell.KeyPgDn, 8},
	} {
		ctx := pagingContext()
		SetupDiffViewKeyBindings(ctx)
		ctx.diffView.GetInputCapture()(tcell.NewEventKey(tc.key, 0, tcell.ModNone))
		if *ctx.cursorY != tc.want || scrollTop(ctx) != tc.want {
			t.Errorf("key %v: cursor %d, top %d; want both %d", tc.key, *ctx.cursorY, scrollTop(ctx), tc.want)
		}
		ctx.diffView.GetInputCapture()(tcell.NewEventKey(map[tcell.Key]tcell.Key{tcell.KeyCtrlD: tcell.KeyCtrlU, tcell.KeyCtrlN: tcell.KeyCtrlP, tcell.KeyPgDn: tcell.KeyPgUp}[tc.key], 0, tcell.ModNone))
		// The cursor, left on the first page's last rows, stays
		if *ctx.cursorY != tc.want || scrollTop(ctx) != 0 {
			t.Errorf("key %v and back: cursor %d, top %d; want %d, 0", tc.key, *ctx.cursorY, scrollTop(ctx), tc.want)
		}
	}
}

func TestScrollRowsInSplitViewMovesBothSides(t *testing.T) {
	diff := longDiff(36)
	ctx := newWordCursorContext(diff)
	split := true
	ctx.isSplitView = &split
	before, after := tview.NewTextView(), tview.NewTextView()
	before.SetRect(0, 0, 40, 10)
	after.SetRect(40, 0, 40, 10)
	ctx.beforeView, ctx.afterView = before, after
	ctx.viewUpdater = NewSplitViewUpdater(before, after, ctx.foldState, ctx.currentFile, ctx.repoRoot, ctx.searchQuery)
	before.ScrollTo(0, 0)
	after.ScrollTo(0, 0)

	scrollRows(ctx, 1, 5)
	b, _ := before.GetScrollOffset()
	a, _ := after.GetScrollOffset()
	if b != 5 || a != 5 || *ctx.cursorY != 5 {
		t.Errorf("split view: before %d, after %d, cursor %d; want 5, 5, 5", b, a, *ctx.cursorY)
	}
}

func TestScrollRowsWrappedExtendsTheSelection(t *testing.T) {
	// A long line wraps into several lines of the view, and the selection
	// still grows with the cursor
	var b strings.Builder
	b.WriteString("diff --git a/f.go b/f.go\n--- a/f.go\n+++ b/f.go\n@@ -0,0 +1,30 @@\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "+%s %d\n", strings.Repeat("word ", 30), i)
	}
	ctx := newWordCursorContext(b.String())
	ctx.diffView.SetRect(0, 0, 80, 10)
	commentHosts[ctx.diffView] = ctx
	wrapLines = true
	defer func() { wrapLines = false; delete(commentHosts, ctx.diffView); delete(paneLayouts, ctx.diffView) }()
	ctx.viewUpdater.UpdateWithSelection(*ctx.currentDiffText, 0, -1, -1, false)
	ctx.diffView.ScrollTo(0, 0)

	*ctx.isSelecting = true
	*ctx.selectStart, *ctx.selectEnd = 0, 0
	scrollRows(ctx, 1, 5)
	if *ctx.cursorY == 0 || *ctx.selectEnd != *ctx.cursorY || *ctx.selectStart != 0 {
		t.Errorf("wrapped: cursor %d, selection %d-%d; want the selection to end at the cursor, which moved", *ctx.cursorY, *ctx.selectStart, *ctx.selectEnd)
	}
}
