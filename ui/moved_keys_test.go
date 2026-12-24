package ui

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// Ctrl+F and Ctrl+B are left for paging, as in Vim: the file name filter is on
// Ctrl+P and the blame on B
func TestFilterAndBlameKeysInTheDiffPane(t *testing.T) {
	ctx := newWordCursorContext("@@ -1 +1 @@\n-a\n+b\n")
	no := false
	ctx.isSearchMode, ctx.leftPaneFocused = &no, &no
	ctx.gPressed = &no
	ctx.app, ctx.fileListView = tview.NewApplication(), tview.NewTextView()
	ctx.updateFileListView, ctx.restoreStatus = func() {}, func() {}
	filtered, blamed := 0, 0
	ctx.filterFiles = func() { filtered++ }
	ctx.toggleBlame = func() { blamed++ }
	ctx.splitViewFlex = tview.NewFlex()
	SetupDiffViewKeyBindings(ctx)
	press := func(key tcell.Key, r rune) { ctx.diffView.GetInputCapture()(tcell.NewEventKey(key, r, tcell.ModNone)) }

	press(tcell.KeyCtrlF, 0)
	press(tcell.KeyCtrlB, 0)
	if filtered != 0 || blamed != 0 {
		t.Errorf("Ctrl+F filtered %d times and Ctrl+B blamed %d times, want neither", filtered, blamed)
	}
	press(tcell.KeyRune, 'B')
	press(tcell.KeyCtrlP, 0)
	if filtered != 1 || blamed != 1 {
		t.Errorf("Ctrl+P filtered %d times and B blamed %d times, want once each", filtered, blamed)
	}
}
