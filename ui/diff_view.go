package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/sukechannnn/giff/git"
	"github.com/sukechannnn/giff/ui/commands"
	"github.com/sukechannnn/giff/util"
)

// DiffViewContext contains all the context needed for diff view key bindings
type DiffViewContext struct {
	// UI Components
	diffView        *tview.TextView
	fileListView    *tview.TextView
	beforeView      *tview.TextView
	afterView       *tview.TextView
	splitViewFlex   *tview.Flex
	unifiedViewFlex *tview.Flex
	contentFlex     *tview.Flex
	app             *tview.Application
	mainView        tview.Primitive // root layout, restored after a confirmation modal

	// State
	cursorY               *int
	selectStart           *int
	selectEnd             *int
	isSelecting           *bool
	isSplitView           *bool
	leftPaneFocused       *bool
	currentDiffText       *string
	currentFile           *string
	currentStatus         *string
	savedTargetFile       *string
	preferUnstagedSection *bool
	currentSelection      *int
	fileList              *[]FileEntry
	preserveScrollRow     *int  // preserve file list scroll position
	ignoreWhitespace      *bool // ignore whitespace mode

	// Paths
	repoRoot  string
	patchPath string

	// Key handling state
	gPressed  *bool
	lastGTime *time.Time

	// View updater
	viewUpdater DiffViewUpdater

	// Fold state
	foldState *FoldState

	// Diff content grep state. While a grep narrows the file list, n/N walk
	// past the end of one file into the next matching one.
	diffGrepQuery   *string
	advanceGrepFile func(direction int) bool

	// Search state
	searchQuery               *string // current search query (empty = no search)
	searchMatches             *[]int  // list of matched line indices
	searchMatchIndex          *int    // current match index (position within searchMatches)
	isSearchMode              *bool   // whether in search input mode
	searchInput               *string // string being typed during search (uncommitted)
	searchCursorYBeforeSearch *int    // cursor position before search started

	// Mode
	readOnly bool // if true, disable staging/discard operations

	// Undo stack for staging operations (nil in read-only mode)
	undoStack *UndoStack

	// Callbacks
	updateFileListView     func()
	updateSelectedFileDiff func() // shows the selected file again; in the file browser it re-reads the file
	updateGlobalStatus     func(string, string)
	setGlobalStatusText    func(string) // set status text directly (no timer)
	refreshFileList        func()
	onUpdate               func()
	updateCurrentDiffText  func(string, string, string, *string, bool)
	updateStatusTitle      func()
	onEsc                  func()          // if non-nil, call this instead of returning to left pane on Esc
	openTerminal           func()          // if non-nil, opens terminal command input
	openPRDiff             func()          // if non-nil, opens the pull request diff ('pr')
	pPressedAt             time.Time       // when 'p' was pressed, for the 'pr' sequence
	reload                 func()          // if non-nil, 'r' re-reads a read-only diff that can change
	toggleFileView         func()          // if non-nil, 'f' switches between the diff and the whole file
	switchBranch           func()          // if non-nil, 'b' lists the branches to switch to
	toggleBlame            func()          // if non-nil, Ctrl+B shows or hides the blame of the file browser
	leaveFileView          func() bool     // if non-nil, Esc leaves the whole file shown with 'f' for the diff, false when the diff is shown
	filterFiles            func()          // if non-nil, Ctrl+F filters the file list by name from the diff pane
	grepDiffs              func(string)    // if non-nil, Ctrl+G greps every diff as '/' in the file list does: for the word of the word cursor, or "" for one to type
	restoreStatus          func()          // if non-nil, restores this view's status instead of the main view's
	resizeFileList         func(delta int) // resize file list width

	// Word cursor: 'n' / 'N' step through the words of the cursor row while no
	// search is active, searching for the word they land on, and Enter jumps
	// to its next match
	word     wordSpan
	wordRow  int    // the row the word is on
	wordFile string // the file the word is in

	// Jump to definition: 'go' shows a definition of the word cursor's word
	// in the file view through jumpTo, and Ctrl+O goes back through jumpBack.
	// Both are nil where there is no file view.
	jumpTo   func(loc git.Location)
	jumpBack func() bool // false when there is nowhere to go back to
	// jumpForward goes forward again after jumpBack, as Ctrl+I in Vim; false
	// when there is nowhere to go forward to
	jumpForward func() bool
	// jumpInDiff, if non-nil, shows loc in the diffs, that of its file when
	// it is another one's, remembering where it was called from; false when
	// the diffs do not show loc
	jumpInDiff func(loc git.Location) bool
	// localChange, in the linked diff, tells what of the diff shown is not
	// pushed yet, to mark; false while it is not known for the file shown
	localChange func() (git.LocalChange, bool)
	// openLinkedPR, if non-nil, opens the linked diff ('ppr'): the pull
	// request diff and the local changes as one
	openLinkedPR func()
	pCount       int // how many 'p' in a row, for 'pr' and 'ppr'
	// jumpPointNow tells where the cursor is, and recordJump remembers a
	// place for Ctrl+O to go back to: the moves that leap, such as n and G,
	// are jumps too, as in Vim
	jumpPointNow func() jumpPoint
	recordJump   func(from jumpPoint)
	// diffHasFile reports whether the file at path has a diff to jump into
	diffHasFile func(path string) bool

	// commentView, if non-nil, names what the pane shows, for the comments left
	// with 'i': "unstaged diff", "PR diff"...
	commentView func() string
	// commentEditing is the comment being written under its lines, nil when
	// none is
	commentEditing *commentEditing
	// redrawComments, if non-nil, draws the pane again when the comments
	// change, in place of drawing it plainly
	redrawComments func()
	// localSearch is what the diff pane itself last searched for, with / or
	// the word cursor, in the file localSearchFile: it tells that search
	// from the grep of the file list, even for the same text
	localSearch     string
	localSearchFile string
	// commentOpen is whether the comment on the row commentOpenRow shows
	// under it, opened with 'i' until the cursor leaves the row
	commentOpen    bool
	commentOpenRow int
}

// applyUndoRedoInDiffView runs the given undo/redo action and refreshes both
// the file list and the diff view to reflect the restored index state.
func applyUndoRedoInDiffView(ctx *DiffViewContext, action func() (string, error), verb string) {
	if ctx.undoStack == nil {
		return
	}
	desc, err := action()
	if err != nil {
		if ctx.updateGlobalStatus != nil {
			ctx.updateGlobalStatus(fmt.Sprintf("Nothing to %s", verb), "yellow")
		}
		return
	}

	ctx.refreshFileList()

	// Try to locate the current file in the refreshed list so we can rebuild
	// the diff against an accurate status. If missing, hand off to onUpdate.
	currentFile := *ctx.currentFile
	foundStatus := ""
	if currentFile != "" {
		// Prefer the same status we had; fall back to any entry with the path.
		for _, fe := range *ctx.fileList {
			if fe.IsDirectory || fe.Path != currentFile {
				continue
			}
			if fe.StageStatus == *ctx.currentStatus {
				foundStatus = fe.StageStatus
				break
			}
			if foundStatus == "" {
				foundStatus = fe.StageStatus
			}
		}
	}

	if foundStatus != "" {
		*ctx.currentStatus = foundStatus
		ctx.updateCurrentDiffText(currentFile, foundStatus, ctx.repoRoot, ctx.currentDiffText, *ctx.ignoreWhitespace)
		*ctx.isSelecting = false
		*ctx.selectStart = -1
		*ctx.selectEnd = -1
		if ctx.viewUpdater != nil {
			ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
		}
		ctx.updateFileListView()
	} else if ctx.onUpdate != nil {
		ctx.onUpdate()
	}

	if ctx.updateGlobalStatus != nil {
		label := "Undone"
		if verb == "redo" {
			label = "Redone"
		}
		ctx.updateGlobalStatus(fmt.Sprintf("%s: %s", label, desc), "forestgreen")
	}
}

// moveCursorDown moves the cursor down by one line (same behavior as 'j').
func moveCursorDown(ctx *DiffViewContext) {
	maxLines := max(viewRowCount(ctx)-1, 0)

	if *ctx.cursorY < maxLines {
		(*ctx.cursorY)++
		if *ctx.isSelecting {
			*ctx.selectEnd = *ctx.cursorY
		}
		if ctx.viewUpdater != nil {
			ctx.viewUpdater.UpdateWithSelection(*ctx.currentDiffText, *ctx.cursorY, *ctx.selectStart, *ctx.selectEnd, *ctx.isSelecting)
		}
	}
}

// moveCursorUp moves the cursor up by one line (same behavior as 'k').
func moveCursorUp(ctx *DiffViewContext) {
	if *ctx.cursorY > 0 {
		(*ctx.cursorY)--
		if *ctx.isSelecting {
			*ctx.selectEnd = *ctx.cursorY
		}
		if ctx.viewUpdater != nil {
			ctx.viewUpdater.UpdateWithSelection(*ctx.currentDiffText, *ctx.cursorY, *ctx.selectStart, *ctx.selectEnd, *ctx.isSelecting)
		}
	}
}

// scrollBottomRow returns the lowest row the cursor can be on with the view
// scrolled to topRow. The renderers scroll down once the cursor reaches the
// last visible row, so that row is left out.
func scrollBottomRow(view *tview.TextView, topRow int) int {
	_, _, _, height := view.GetInnerRect()
	return topRow + max(height-2, 0)
}

// scrollDiffView scrolls the diff view by the specified direction and handles cursor following
func scrollDiffView(ctx *DiffViewContext, direction int) {
	if wrapsLines(ctx.diffView) {
		scrollWrappedPane(ctx, direction)
		return
	}
	if *ctx.isSplitView {
		currentRow, _ := ctx.beforeView.GetScrollOffset()
		maxLines := viewRowCount(ctx)

		nextRow := currentRow + direction
		// Update scroll position (keep within range)
		if nextRow >= 0 && nextRow < maxLines {
			ctx.beforeView.ScrollTo(nextRow, 0)
			ctx.afterView.ScrollTo(nextRow, 0)

			// Follow cursor if it goes off screen
			if direction > 0 && *ctx.cursorY < nextRow {
				// Scrolling down: follow if cursor is at the top of the screen
				*ctx.cursorY = nextRow
				if ctx.viewUpdater != nil {
					ctx.viewUpdater.UpdateWithSelection(*ctx.currentDiffText, *ctx.cursorY, *ctx.selectStart, *ctx.selectEnd, *ctx.isSelecting)
				}
			} else if bottom := scrollBottomRow(ctx.beforeView, nextRow); direction < 0 && *ctx.cursorY > bottom {
				// Scrolling up: follow if cursor goes off the bottom of the screen
				*ctx.cursorY = bottom
				if *ctx.cursorY >= maxLines {
					*ctx.cursorY = maxLines - 1
				}
				if ctx.viewUpdater != nil {
					ctx.viewUpdater.UpdateWithSelection(*ctx.currentDiffText, *ctx.cursorY, *ctx.selectStart, *ctx.selectEnd, *ctx.isSelecting)
				}
			}
		}
	} else {
		// Unified view case
		currentRow, _ := ctx.diffView.GetScrollOffset()
		maxLines := viewRowCount(ctx)

		nextRow := currentRow + direction
		// Update scroll position (keep within range)
		if nextRow >= 0 && nextRow < maxLines {
			ctx.diffView.ScrollTo(nextRow, 0)

			// Follow cursor if it goes off screen
			if direction > 0 && *ctx.cursorY < nextRow {
				// Scrolling down: follow if cursor is at the top of the screen
				*ctx.cursorY = nextRow
				if ctx.viewUpdater != nil {
					ctx.viewUpdater.UpdateWithSelection(*ctx.currentDiffText, *ctx.cursorY, *ctx.selectStart, *ctx.selectEnd, *ctx.isSelecting)
				}
			} else if bottom := scrollBottomRow(ctx.diffView, nextRow); direction < 0 && *ctx.cursorY > bottom {
				// Scrolling up: follow if cursor goes off the bottom of the screen
				*ctx.cursorY = bottom
				if *ctx.cursorY >= maxLines {
					*ctx.cursorY = maxLines - 1
				}
				if ctx.viewUpdater != nil {
					ctx.viewUpdater.UpdateWithSelection(*ctx.currentDiffText, *ctx.cursorY, *ctx.selectStart, *ctx.selectEnd, *ctx.isSelecting)
				}
			}
		}
	}
}

// SetupDiffViewKeyBindings sets up key bindings for diff view
func SetupDiffViewKeyBindings(ctx *DiffViewContext) {
	registerCommentViews(ctx)
	// Set viewUpdater in initial state
	if ctx.viewUpdater == nil {
		if *ctx.isSplitView {
			ctx.viewUpdater = NewSplitViewUpdater(ctx.beforeView, ctx.afterView, ctx.foldState, ctx.currentFile, ctx.repoRoot, ctx.searchQuery)
		} else {
			ctx.viewUpdater = &UnifiedViewUpdater{
				diffView:    ctx.diffView,
				foldState:   ctx.foldState,
				filePath:    ctx.currentFile,
				repoRoot:    ctx.repoRoot,
				searchQuery: ctx.searchQuery,
			}
		}
	}

	// Common key handler function
	keyHandler := func(event *tcell.EventKey) *tcell.EventKey {
		// Key handling during search mode
		if *ctx.isSearchMode {
			switch event.Key() {
			case tcell.KeyEnter:
				// Confirm search
				*ctx.searchQuery = *ctx.searchInput
				*ctx.isSearchMode = false
				// Ctrl+O goes back to where the search was started
				if ctx.jumpPointNow != nil && *ctx.cursorY != *ctx.searchCursorYBeforeSearch {
					from := ctx.jumpPointNow()
					from.row = *ctx.searchCursorYBeforeSearch
					ctx.recordJump(from)
				}
				if ctx.viewUpdater != nil {
					ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
				}
				if len(*ctx.searchMatches) > 0 {
					ctx.setGlobalStatusText(fmt.Sprintf("[white]/%s [%d/%d] matched[-]", tview.Escape(*ctx.searchQuery), *ctx.searchMatchIndex+1, len(*ctx.searchMatches)))
				} else {
					ctx.setGlobalStatusText(fmt.Sprintf("[tomato]/%s [no match][-]", tview.Escape(*ctx.searchQuery)))
				}
			case tcell.KeyEsc:
				// Cancel search: restore cursor to original position
				*ctx.isSearchMode = false
				*ctx.searchInput = ""
				*ctx.cursorY = *ctx.searchCursorYBeforeSearch
				resetSearch(ctx)
				if ctx.viewUpdater != nil {
					ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
				}
				ctx.setGlobalStatusText(diffViewKeyMessage)
			case tcell.KeyBackspace, tcell.KeyBackspace2:
				if len(*ctx.searchInput) > 0 {
					// Delete one character
					runes := []rune(*ctx.searchInput)
					*ctx.searchInput = string(runes[:len(runes)-1])
				}
				performSearch(ctx)
			case tcell.KeyRune:
				*ctx.searchInput += string(keyRune(event))
				performSearch(ctx)
			}
			return nil
		}

		// go jumps to the definition of the word cursor's word
		gPending := *ctx.gPressed && time.Since(*ctx.lastGTime) < 500*time.Millisecond
		if gPending && event.Key() == tcell.KeyRune && keyRune(event) == 'o' {
			*ctx.gPressed = false
			jumpToDefinition(ctx)
			return nil
		}

		// The whole file has no diff to stage, discard, fold, split or re-read
		// without whitespace, and those keys would put a diff in its place
		if inFileView(ctx) && diffOnlyKey(event) {
			ctx.updateGlobalStatus("Not available in the file view (f: back to diff)", "tomato")
			return nil
		}

		// Any key other than the word cursor's own turns it off
		if wordCursorActive(ctx) {
			// 'y' yanks the word, like a visual selection
			if event.Key() == tcell.KeyRune && keyRune(event) == 'y' {
				yankWord(ctx)
				return nil
			}
			// Ctrl+G greps every diff for the word, as '/' in the file list does
			if event.Key() == tcell.KeyCtrlG {
				if ctx.grepDiffs == nil {
					return nil
				}
				word := ctx.word.text
				clearWordCursor(ctx)
				if hasLocalSearch(ctx) {
					resetSearch(ctx)
				}
				focusFileList(ctx)
				ctx.grepDiffs(word)
				return nil
			}
			// 'l' / 'h' take in the next / previous word too
			if event.Key() == tcell.KeyRune && (keyRune(event) == 'l' || keyRune(event) == 'h') {
				direction := 1
				if keyRune(event) == 'h' {
					direction = -1
				}
				extendWord(ctx, direction)
				return nil
			}
			// Scrolling keeps it too, so the search can be looked over, and so
			// does the g of go
			wordKey := event.Key() == tcell.KeyEsc ||
				event.Key() == tcell.KeyCtrlE || event.Key() == tcell.KeyCtrlY ||
				(event.Key() == tcell.KeyRune && (keyRune(event) == 'n' || keyRune(event) == 'N' ||
					keyRune(event) == ']' || keyRune(event) == '[' || (keyRune(event) == 'g' && !gPending)))
			if !wordKey {
				clearWordCursor(ctx)
			}
		}

		switch event.Key() {
		case tcell.KeyEsc:
			if wordCursorActive(ctx) {
				clearWordCursor(ctx)
				return nil
			}
			// If search results exist, first Esc clears them: a search of the
			// diff pane first, which leaves the grep of the file list, then
			// that one
			if *ctx.searchQuery != "" {
				if hasLocalSearch(ctx) {
					resetSearch(ctx)
				} else {
					*ctx.searchQuery = ""
					*ctx.searchMatches = nil
					*ctx.searchMatchIndex = -1
				}
				if ctx.viewUpdater != nil {
					ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
				}
				return nil
			}
			// If in selection mode, deselect
			if *ctx.isSelecting {
				*ctx.isSelecting = false
				*ctx.selectEnd = -1
				*ctx.selectStart = -1
				if ctx.viewUpdater != nil {
					ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
				}
				return nil
			}
			// The whole file of a read-only diff gives way to the diff
			if ctx.leaveFileView != nil && ctx.leaveFileView() {
				return nil
			}
			// Return to left pane
			focusFileList(ctx)
			return nil
		case tcell.KeyEnter:
			// Return to left pane
			*ctx.isSelecting = false
			*ctx.selectStart = -1
			*ctx.selectEnd = -1
			focusFileList(ctx)
			return nil
		case tcell.KeyCtrlF:
			// The filter is typed into the file list, so the focus goes there
			if ctx.filterFiles == nil {
				return nil
			}
			*ctx.isSelecting = false
			*ctx.selectStart = -1
			*ctx.selectEnd = -1
			focusFileList(ctx)
			ctx.filterFiles()
			return nil
		case tcell.KeyCtrlG:
			// Grep every diff: typed into the file list, as '/' there
			if ctx.grepDiffs == nil {
				return nil
			}
			*ctx.isSelecting = false
			*ctx.selectStart = -1
			*ctx.selectEnd = -1
			focusFileList(ctx)
			ctx.grepDiffs("")
			return nil
		case tcell.KeyCtrlL:
			// Ctrl+L: copy the path and line, as Shift+L
			copyLineReference(ctx)
			return nil
		case tcell.KeyCtrlB:
			// Ctrl+B: the blame, in the file browser
			if ctx.toggleBlame != nil {
				ctx.toggleBlame()
			}
			return nil
		case tcell.KeyCtrlO:
			// Ctrl+O: back to where go was pressed
			if ctx.jumpBack == nil || !ctx.jumpBack() {
				ctx.updateGlobalStatus("No jump to go back from", "tomato")
			}
			return nil
		case tcell.KeyCtrlI:
			// Ctrl+I: forward again after Ctrl+O, where the terminal tells
			// it from Tab
			if ctx.jumpForward == nil || !ctx.jumpForward() {
				ctx.updateGlobalStatus("No jump to go forward to", "tomato")
			}
			return nil
		case tcell.KeyCtrlE:
			// Ctrl+E: scroll down one line (cursor follows when at top)
			scrollKeepingWordCursor(ctx, 1)
			return nil
		case tcell.KeyCtrlY:
			// Ctrl+Y: scroll up one line
			scrollKeepingWordCursor(ctx, -1)
			return nil
		case tcell.KeyTab:
			moveCursorDown(ctx)
			return nil
		case tcell.KeyBacktab:
			moveCursorUp(ctx)
			return nil
		case tcell.KeyCtrlR:
			if ctx.readOnly {
				return nil
			}
			applyUndoRedoInDiffView(ctx, ctx.undoStack.Redo, "redo")
			return nil
		case tcell.KeyRune:
			switch keyRune(event) {
			case 's':
				// Toggle split view
				*ctx.isSplitView = !*ctx.isSplitView
				refreshSearchMatches(ctx)

				if *ctx.isSplitView {
					// Show split view (maintain current cursor position)
					ctx.viewUpdater = NewSplitViewUpdater(ctx.beforeView, ctx.afterView, ctx.foldState, ctx.currentFile, ctx.repoRoot, ctx.searchQuery)
					ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
					ctx.contentFlex.RemoveItem(ctx.unifiedViewFlex)
					ctx.contentFlex.AddItem(ctx.splitViewFlex, 0, DiffViewFlexRatio, false)
					// Move focus from diffView to splitViewFlex
					if !*ctx.leftPaneFocused {
						ctx.app.SetFocus(ctx.splitViewFlex)
					}
				} else {
					// Return to normal diff view
					ctx.viewUpdater = &UnifiedViewUpdater{
						diffView:    ctx.diffView,
						foldState:   ctx.foldState,
						filePath:    ctx.currentFile,
						repoRoot:    ctx.repoRoot,
						searchQuery: ctx.searchQuery,
					}
					ctx.contentFlex.RemoveItem(ctx.splitViewFlex)
					ctx.contentFlex.AddItem(ctx.unifiedViewFlex, 0, DiffViewFlexRatio, false)
					ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
					// Move focus from splitViewFlex to diffView
					if !*ctx.leftPaneFocused {
						ctx.app.SetFocus(ctx.diffView)
					}
				}
				return nil
			case 'w':
				// Toggle ignore-whitespace mode
				*ctx.ignoreWhitespace = !*ctx.ignoreWhitespace

				// Re-fetch the diff
				ctx.updateCurrentDiffText(*ctx.currentFile, *ctx.currentStatus, ctx.repoRoot, ctx.currentDiffText, *ctx.ignoreWhitespace)

				// Reset cursor position
				*ctx.cursorY = 0

				// Show message when diff is empty
				if len(strings.TrimSpace(*ctx.currentDiffText)) == 0 {
					if *ctx.isSplitView {
						ctx.beforeView.SetText("")
						ctx.afterView.SetText("No differences")
					} else {
						ctx.diffView.SetText("No differences")
					}
				} else if ctx.viewUpdater != nil {
					ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
				}

				// Update status title
				if ctx.updateStatusTitle != nil {
					ctx.updateStatusTitle()
				}

				// Display status
				if *ctx.ignoreWhitespace {
					ctx.updateGlobalStatus("Whitespace changes hidden", "forestgreen")
				} else {
					ctx.updateGlobalStatus("Whitespace changes shown", "forestgreen")
				}
				return nil
			case 'p':
				// p starts 'pr', pp starts 'ppr'
				if time.Since(ctx.pPressedAt) < 500*time.Millisecond {
					ctx.pCount++
				} else {
					ctx.pCount = 1
				}
				ctx.pPressedAt = time.Now()
				return nil
			case 'b':
				if ctx.switchBranch != nil {
					ctx.switchBranch()
				}
				return nil
			case 'o':
				// The pull request of the branch, in the browser
				openBranchInBrowser(ctx.app, ctx.repoRoot, ctx.updateGlobalStatus)
				return nil
			case 'r':
				// pr -> pull request diff, ppr -> the linked diff; a lone r
				// reloads the pull request diff
				if time.Since(ctx.pPressedAt) < 500*time.Millisecond && (ctx.openPRDiff != nil || ctx.openLinkedPR != nil) {
					linked := ctx.pCount >= 2 && ctx.openLinkedPR != nil
					ctx.pPressedAt = time.Time{}
					ctx.pCount = 0
					if linked {
						ctx.openLinkedPR()
					} else if ctx.openPRDiff != nil {
						ctx.openPRDiff()
					}
				} else if ctx.reload != nil {
					ctx.reload()
				}
				return nil
			case 'g':
				now := time.Now()
				if *ctx.gPressed && now.Sub(*ctx.lastGTime) < 500*time.Millisecond {
					// gg -> go to top
					defer recordJumpFrom(ctx)()
					*ctx.cursorY = 0
					if *ctx.isSelecting {
						*ctx.selectEnd = *ctx.cursorY
					}
					if ctx.viewUpdater != nil {
						ctx.viewUpdater.UpdateWithSelection(*ctx.currentDiffText, *ctx.cursorY, *ctx.selectStart, *ctx.selectEnd, *ctx.isSelecting)
					}
					*ctx.gPressed = false
				} else {
					// First g press
					*ctx.gPressed = true
					*ctx.lastGTime = now
				}
				return nil
			case 'G': // Shift+G -> go to bottom
				defer recordJumpFrom(ctx)()
				// The display line count, folds included, or the file's lines
				*ctx.cursorY = max(viewRowCount(ctx)-1, 0)
				if *ctx.isSelecting {
					*ctx.selectEnd = *ctx.cursorY
				}
				if ctx.viewUpdater != nil {
					ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
				}
				return nil
			case 'j':
				moveCursorDown(ctx)
				return nil
			case 'k':
				moveCursorUp(ctx)
				return nil
			case 'W':
				// Shift+W: wrap the lines that run off the right edge
				toggleWrapLines(ctx)
				return nil
			case 'h':
				// Scroll left
				if wrapsLines(ctx.diffView) {
					return nil
				}
				if *ctx.isSplitView {
					_, col := ctx.beforeView.GetScrollOffset()
					if col > 0 {
						row, _ := ctx.beforeView.GetScrollOffset()
						ctx.beforeView.ScrollTo(row, col-4)
						row2, _ := ctx.afterView.GetScrollOffset()
						ctx.afterView.ScrollTo(row2, col-4)
					}
				} else {
					row, col := ctx.diffView.GetScrollOffset()
					if col > 0 {
						ctx.diffView.ScrollTo(row, col-4)
					}
				}
				return nil
			case 'l':
				// Scroll right
				scrollDiffPaneSideways(ctx, 4)
				return nil
			case 'V':
				// Shift+V to start selection mode
				if !*ctx.isSelecting {
					*ctx.isSelecting = true
					*ctx.selectStart = *ctx.cursorY
					*ctx.selectEnd = *ctx.cursorY
					if ctx.viewUpdater != nil {
						ctx.viewUpdater.UpdateWithSelection(*ctx.currentDiffText, *ctx.cursorY, *ctx.selectStart, *ctx.selectEnd, *ctx.isSelecting)
					}
				}
				return nil
			case 'y':
				start := *ctx.cursorY
				end := *ctx.cursorY
				if *ctx.isSelecting && *ctx.selectStart >= 0 && *ctx.selectEnd >= 0 {
					start = *ctx.selectStart
					end = *ctx.selectEnd
				}
				if start > end {
					start, end = end, start
				}

				// Get content directly from unified view (includes fold expanded lines)
				var sanitized []string
				if inFileView(ctx) {
					// The file's own lines: a leading '+' or '-' is part of them
					lines := fileViewLines(*ctx.currentDiffText)
					start, end = max(start, 0), min(end, len(lines)-1)
					if start <= end {
						sanitized = util.Dedent(lines[start : end+1])
					}
				} else if !*ctx.isSplitView {
					content := getCachedUnifiedContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
					if content != nil && len(content.Lines) > 0 {
						if start < 0 {
							start = 0
						}
						if end >= len(content.Lines) {
							end = len(content.Lines) - 1
						}
						for i := start; i <= end; i++ {
							line := content.Lines[i]
							// Strip tview tags to get plain text
							plain := stripTviewTags(line.Content)
							sanitized = append(sanitized, stripDiffPrefix(plain))
						}
						// Copied code starts at column zero, however deep it sits
						sanitized = util.Dedent(sanitized)
					}
				} else {
					content := getCachedSplitContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
					if content != nil && len(content.BeforeLines) > 0 {
						if start < 0 {
							start = 0
						}
						if end >= len(content.BeforeLines) {
							end = len(content.BeforeLines) - 1
						}
						beforeLines, afterLines := extractSplitCopyLines(content, start, end)
						beforeLines, afterLines = util.Dedent(beforeLines), util.Dedent(afterLines)
						sanitized = append(sanitized, beforeLines...)
						if len(beforeLines) > 0 && len(afterLines) > 0 {
							sanitized = append(sanitized, "")
						}
						sanitized = append(sanitized, afterLines...)
					}
				}

				if len(sanitized) == 0 {
					ctx.updateGlobalStatus("No content to copy", "tomato")
					return nil
				}
				text := strings.Join(sanitized, "\n")
				if err := commands.CopyToClipboard(text); err != nil {
					ctx.updateGlobalStatus("Failed to copy diff lines", "tomato")
				} else {
					message := "Copied line to clipboard"
					if len(sanitized) > 1 {
						message = "Copied lines to clipboard"
					}
					ctx.updateGlobalStatus(message, "forestgreen")
				}

				if *ctx.isSelecting {
					*ctx.isSelecting = false
					*ctx.selectStart = -1
					*ctx.selectEnd = -1
				}

				if ctx.viewUpdater != nil {
					ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
				}

				return nil
			case 'Y':
				// Shift+Y: copy file path
				if *ctx.currentFile != "" {
					err := commands.CopyFilePath(*ctx.currentFile)
					if err == nil {
						ctx.updateGlobalStatus("Copied path to clipboard", "forestgreen")
					} else {
						ctx.updateGlobalStatus("Failed to copy path to clipboard", "tomato")
					}
				}
				return nil
			case 'i':
				// A question or a request on the lines, for Claude Code
				if ctx.mainView != nil {
					addComment(ctx)
				}
				return nil
			case 'I':
				// The chat of the comment on the cursor's line, or the list
				// of all the comments
				if ctx.mainView != nil {
					if cs := commentRows(ctx)[*ctx.cursorY]; len(cs) > 0 && !*ctx.isSelecting {
						showCommentChat(ctx, cs[len(cs)-1].ID)
					} else {
						showComments(ctx)
					}
				}
				return nil
			case 'D':
				// Shift+D: delete the comment on the cursor's line
				if ctx.mainView != nil {
					deleteCommentAtCursor(ctx)
				}
				return nil
			case 'L':
				// Shift+L, as Ctrl+L
				copyLineReference(ctx)
				return nil
			case '/':
				// Start search mode
				*ctx.isSearchMode = true
				*ctx.searchInput = ""
				*ctx.searchCursorYBeforeSearch = *ctx.cursorY
				ctx.setGlobalStatusText("[white]/[-]")
				return nil
			case 'n', 'N':
				// The next / previous match of the search, or of the word the
				// word cursor is on
				direction := 1
				if keyRune(event) == 'N' {
					direction = -1
				}
				defer recordJumpFrom(ctx)()
				switch {
				case wordCursorActive(ctx):
					nextWordMatch(ctx, direction)
				case *ctx.searchQuery != "" && direction > 0:
					moveToNextMatch(ctx)
				case *ctx.searchQuery != "":
					moveToPrevMatch(ctx)
				default:
					ctx.updateGlobalStatus("Nothing to look for: / searches, ] / [ pick a word", "tomato")
				}
				return nil
			case ']', '[':
				// The word cursor: the next / previous word, on to the next /
				// previous line at the end
				if !*ctx.isSelecting {
					direction := 1
					if keyRune(event) == '[' {
						direction = -1
					}
					moveWordCursor(ctx, direction)
				}
				return nil
			case 'u':
				if ctx.readOnly {
					return nil
				}
				applyUndoRedoInDiffView(ctx, ctx.undoStack.Undo, "undo")
				return nil
			case 'v':
				if ctx.readOnly && missingFromWorkTree(ctx.repoRoot, *ctx.currentFile) {
					ctx.updateGlobalStatus("Not in the working tree: "+*ctx.currentFile, "tomato")
					return nil
				}
				// Open file in $EDITOR at current line
				if *ctx.currentFile != "" {
					editor := os.Getenv("EDITOR")
					if editor == "" {
						editor = "vim"
					}
					lineNum := getCursorFileLineNumber(ctx)
					editorBase := filepath.Base(editor)
					ctx.app.Suspend(func() {
						var cmd *exec.Cmd
						if lineNum > 0 && (editorBase == "vim" || editorBase == "nvim") {
							cmd = exec.Command(editor, fmt.Sprintf("+%d", lineNum), *ctx.currentFile)
						} else {
							cmd = exec.Command(editor, *ctx.currentFile)
						}
						cmd.Dir = ctx.repoRoot
						cmd.Stdin = os.Stdin
						cmd.Stdout = os.Stdout
						cmd.Stderr = os.Stderr
						cmd.Run()
					})
					// Clear selection
					*ctx.isSelecting = false
					*ctx.selectStart = -1
					*ctx.selectEnd = -1
					ctx.refreshFileList()
					ctx.updateFileListView()
					if inFileView(ctx) {
						// Read the edited file again, on the line the cursor was on
						cursorY := *ctx.cursorY
						ctx.updateSelectedFileDiff()
						*ctx.cursorY = min(cursorY, max(len(fileViewLines(*ctx.currentDiffText))-1, 0))
					} else {
						ctx.updateCurrentDiffText(*ctx.currentFile, *ctx.currentStatus, ctx.repoRoot, ctx.currentDiffText, *ctx.ignoreWhitespace)
					}
					if ctx.viewUpdater != nil {
						ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
					}
				}
				return nil
			case 'c':
				if ctx.readOnly && missingFromWorkTree(ctx.repoRoot, *ctx.currentFile) {
					ctx.updateGlobalStatus("Not in the working tree: "+*ctx.currentFile, "tomato")
					return nil
				}
				// Open file in VSCode at current line
				if *ctx.currentFile != "" {
					lineNum := getCursorFileLineNumber(ctx)
					var arg string
					if lineNum > 0 {
						arg = fmt.Sprintf("%s:%d", *ctx.currentFile, lineNum)
					} else {
						arg = *ctx.currentFile
					}
					cmd := exec.Command("code", "-g", arg)
					cmd.Dir = ctx.repoRoot
					if err := cmd.Start(); err != nil {
						ctx.updateGlobalStatus("Failed to open VSCode", "tomato")
					}
					// Clear selection
					*ctx.isSelecting = false
					*ctx.selectStart = -1
					*ctx.selectEnd = -1
					if ctx.viewUpdater != nil {
						ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
					}
				}
				return nil
			case 'd':
				// Nothing can be discarded from the PR diff or the Git log
				if ctx.readOnly {
					ctx.updateGlobalStatus("Nothing to discard here (Esc: back)", "tomato")
					return nil
				}
				discardSelectedLines(ctx)
				return nil
			case 'f':
				if ctx.toggleFileView != nil {
					ctx.toggleFileView()
				}
				return nil
			case 't':
				// Open terminal command input
				if ctx.openTerminal != nil {
					ctx.openTerminal()
				}
				return nil
			case 'e':
				// Expand/collapse fold at cursor
				if ctx.foldState != nil {
					var foldID string
					if *ctx.isSplitView {
						content := getCachedSplitContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
						foldID = content.FoldIDAtRow(*ctx.cursorY)
					} else {
						foldID = GetFoldIDAtLine(*ctx.currentDiffText, *ctx.cursorY, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
					}
					if foldID != "" {
						wasExpanded := ctx.foldState.IsExpanded(foldID)
						ctx.foldState.ToggleExpand(foldID)
						InvalidateUnifiedContentCache()
						InvalidateSplitContentCache()

						// If collapsing, move cursor to the fold indicator position
						if wasExpanded {
							if *ctx.isSplitView {
								content := getCachedSplitContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
								*ctx.cursorY = content.FoldRow(foldID)
							} else {
								*ctx.cursorY = GetFoldIndicatorPosition(*ctx.currentDiffText, foldID, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
							}
						}

						if ctx.viewUpdater != nil {
							ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
						}
					}
				}
				return nil
			case 'a':
				if ctx.readOnly {
					return nil
				}
				snapshot, _ := ctx.undoStack.CaptureSnapshot()
				selectStart, selectEnd, ok := selectionToDiffDisplayRange(ctx)
				if !ok {
					return nil
				}

				params := commands.CommandAParams{
					SelectStart:        selectStart,
					SelectEnd:          selectEnd,
					CurrentFile:        *ctx.currentFile,
					CurrentStatus:      *ctx.currentStatus,
					CurrentDiffText:    *ctx.currentDiffText,
					RepoRoot:           ctx.repoRoot,
					UpdateGlobalStatus: ctx.updateGlobalStatus,
					IsSplitView:        *ctx.isSplitView,
				}

				result, err := commands.CommandA(params)
				if err != nil {
					return nil
				}
				if result == nil {
					return nil
				}

				// Only push the snapshot if the index actually changed (skip no-op
				// cases such as selections that contained only context lines).
				if result.NewDiffText != params.CurrentDiffText {
					desc := "stage lines in " + *ctx.currentFile
					if params.CurrentStatus == "staged" {
						desc = "unstage lines in " + *ctx.currentFile
					}
					ctx.undoStack.Push(snapshot, desc)
				}

				applyDiffChange(ctx, result.NewDiffText, result.NewCursorPos)
				return nil
			case 'A':
				if ctx.readOnly {
					return nil
				}
				// Stage/unstage the current file
				if *ctx.currentFile != "" {
					snapshot, _ := ctx.undoStack.CaptureSnapshot()
					var cmd *exec.Cmd
					if *ctx.currentStatus == "staged" {
						cmd = exec.Command("git", "-c", "core.quotepath=false", "reset", "HEAD", *ctx.currentFile)
					} else {
						cmd = exec.Command("git", "-c", "core.quotepath=false", "add", *ctx.currentFile)
					}
					cmd.Dir = ctx.repoRoot

					err := cmd.Run()
					if err == nil {
						wasStaged := (*ctx.currentStatus == "staged")
						desc := "stage " + *ctx.currentFile
						if wasStaged {
							desc = "unstage " + *ctx.currentFile
						}
						ctx.undoStack.Push(snapshot, desc)

						var newDiffText string
						if *ctx.currentStatus == "staged" {
							// Show diff of now-unstaged file
							*ctx.currentStatus = "unstaged"
							newDiffText, _ = git.GetFileDiff(*ctx.currentFile, ctx.repoRoot)
						} else {
							// Show diff of now-staged file
							*ctx.currentStatus = "staged"
							newDiffText, _ = git.GetStagedDiff(*ctx.currentFile, ctx.repoRoot)
						}
						if util.IsBinaryDiff(newDiffText) {
							newDiffText = util.FormatBinaryNotice(*ctx.currentFile)
						}
						*ctx.currentDiffText = newDiffText

						// Reset cursor and selection
						*ctx.isSelecting = false
						*ctx.selectStart = -1
						*ctx.selectEnd = -1
						*ctx.cursorY = 0

						// Redraw
						if ctx.viewUpdater != nil {
							ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
						}

						// Update status
						if wasStaged {
							ctx.updateGlobalStatus("File unstaged successfully!", "forestgreen")
						} else {
							ctx.updateGlobalStatus("File staged successfully!", "forestgreen")
						}

						// Call refreshFileList to get the latest state
						ctx.refreshFileList()

						// Redraw file list and keep selection on the same file under
						// its new status. Doing this in-place (instead of calling
						// onUpdate, which rebuilds the whole UI) preserves focus on
						// the diff view so subsequent keys still hit it.
						ctx.updateFileListView()

						newSelection := -1
						for i, fileEntry := range *ctx.fileList {
							if !fileEntry.IsDirectory &&
								fileEntry.Path == *ctx.currentFile &&
								fileEntry.StageStatus == *ctx.currentStatus {
								newSelection = i
								break
							}
						}
						if newSelection >= 0 {
							*ctx.currentSelection = newSelection
							ctx.updateFileListView()
						}
					} else {
						// Error case
						if *ctx.currentStatus == "staged" {
							ctx.updateGlobalStatus("Failed to unstage file", "tomato")
						} else {
							ctx.updateGlobalStatus("Failed to stage file", "tomato")
						}
					}
				}
				return nil
			case '+', '=': // '+' to widen file list
				if ctx.resizeFileList != nil {
					ctx.resizeFileList(1)
				}
				return nil
			case '-': // '-' to narrow file list
				if ctx.resizeFileList != nil {
					ctx.resizeFileList(-1)
				}
				return nil
			case 'q':
				// Quit application
				go func() {
					time.Sleep(100 * time.Millisecond)
					os.Exit(0)
				}()
				ctx.app.Stop()
				return nil
			}
		}
		return event
	}

	// Set the same key handler for both DiffView and SplitViewFlex
	ctx.diffView.SetInputCapture(keyHandler)
	ctx.splitViewFlex.SetInputCapture(keyHandler)
}

// extractSplitCopyLines collects plain-text before/after lines from split view
// content for rows start..end, skipping placeholder rows that pad one side
func extractSplitCopyLines(content *SplitViewContent, start, end int) (beforeLines, afterLines []string) {
	for i := start; i <= end; i++ {
		if content.BeforeLines[i] != splitPlaceholderLine {
			beforeLines = append(beforeLines, stripSplitLinePrefix(stripTviewTags(content.BeforeLines[i])))
		}
		if content.AfterLines[i] != splitPlaceholderLine {
			afterLines = append(afterLines, stripSplitLinePrefix(stripTviewTags(content.AfterLines[i])))
		}
	}
	return beforeLines, afterLines
}

// stripSplitLinePrefix removes the single-character diff prefix ('-', '+', or ' ')
// that split view rendering prepends to every real line
func stripSplitLinePrefix(line string) string {
	if len(line) == 0 {
		return line
	}
	switch line[0] {
	case '+', '-', ' ':
		return line[1:]
	default:
		return line
	}
}

func stripDiffPrefix(line string) string {
	if len(line) == 0 {
		return line
	}
	switch line[0] {
	case '+', '-':
		return line[1:]
	default:
		return line
	}
}

// stripTviewTags returns the text as tview displays it: style/region tags are
// removed and escaped tags ("[xyz[]") are unescaped back to "[xyz]"
func stripTviewTags(text string) string {
	return util.StripTviewTags(text)
}

// highlightSearchInTaggedText highlights occurrences of query in a tview-tagged
// string, ignoring case just like searchInUnifiedContent.
func highlightSearchInTaggedText(tagged string, query string) string {
	if query == "" {
		return tagged
	}

	plain := stripTviewTags(tagged)
	plainRunes := []rune(plain)
	queryRunes := []rune(query)
	queryLen := len(queryRunes)

	if len(plainRunes) < queryLen {
		return tagged
	}

	// Mark matching visible character positions
	highlight := make([]bool, len(plainRunes))
	for i := 0; i <= len(plainRunes)-queryLen; i++ {
		match := true
		for j := 0; j < queryLen; j++ {
			if unicode.ToLower(plainRunes[i+j]) != unicode.ToLower(queryRunes[j]) {
				match = false
				break
			}
		}
		if match {
			for j := 0; j < queryLen; j++ {
				highlight[i+j] = true
			}
		}
	}

	// Return as-is if no matches
	anyMatch := false
	for _, h := range highlight {
		if h {
			anyMatch = true
			break
		}
	}
	if !anyMatch {
		return tagged
	}

	hlStart := "[:" + util.SearchHighlightBg + "]"
	const hlEnd = "[:-]"

	var result strings.Builder
	rest := tagged
	visibleIdx := 0
	inHL := false

	for len(rest) > 0 {
		if rest[0] == '[' {
			// Style/region tag: invisible, if highlighting re-apply around it
			if m := util.MatchTviewTag(rest); m != "" {
				if inHL {
					result.WriteString(hlEnd)
					result.WriteString(m)
					result.WriteString(hlStart)
				} else {
					result.WriteString(m)
				}
				rest = rest[len(m):]
				continue
			}
			// Escaped tag "[xyz[]" displays as "[xyz]". Tags inserted inside
			// would break the escape sequence, so a unit that is only partly
			// highlighted is split at the highlight's edges and each piece is
			// escaped again on its own.
			if m := util.MatchTviewEscapedTag(rest); m != "" {
				visible := []rune(m[:len(m)-2] + "]")
				pieceStart := 0
				for j := range visible {
					shouldHL := visibleIdx+j < len(highlight) && highlight[visibleIdx+j]
					if shouldHL == inHL {
						continue
					}
					result.WriteString(tview.Escape(string(visible[pieceStart:j])))
					pieceStart = j
					if shouldHL {
						result.WriteString(hlStart)
					} else {
						result.WriteString(hlEnd)
					}
					inHL = shouldHL
				}
				result.WriteString(tview.Escape(string(visible[pieceStart:])))
				visibleIdx += len(visible)
				rest = rest[len(m):]
				continue
			}
		}

		// Visible character
		_, size := utf8.DecodeRuneInString(rest)
		shouldHL := visibleIdx < len(highlight) && highlight[visibleIdx]

		if shouldHL && !inHL {
			result.WriteString(hlStart)
			inHL = true
		} else if !shouldHL && inHL {
			result.WriteString(hlEnd)
			inHL = false
		}

		result.WriteString(rest[:size])
		visibleIdx++
		rest = rest[size:]
	}

	if inHL {
		result.WriteString(hlEnd)
	}

	return result.String()
}

// searchInUnifiedContent searches for query in unified view content and returns
// matching line indices. Matching is case-insensitive, like the diff grep that
// feeds the same search state from the file list.
func searchInUnifiedContent(content *UnifiedViewContent, query string) []int {
	var matches []int
	needle := strings.ToLower(query)
	for i, line := range content.Lines {
		// A fold indicator's words are not file content
		if line.IsFoldIndicator {
			continue
		}
		plain := stripTviewTags(line.LineNumber + line.Content)
		if strings.Contains(strings.ToLower(plain), needle) {
			matches = append(matches, i)
		}
	}
	return matches
}

// searchInSplitContent searches for query in split view content and returns
// the matching row indices: a row matches when either side does.
// Matching is case-insensitive, as in searchInUnifiedContent.
func searchInSplitContent(content *SplitViewContent, query string) []int {
	var matches []int
	needle := strings.ToLower(query)
	for i := range content.BeforeLines {
		// A fold indicator's words are not file content
		if content.Rows[i].IsFoldIndicator {
			continue
		}
		before := stripTviewTags(content.BeforeLineNums[i] + content.BeforeLines[i])
		after := stripTviewTags(content.AfterLineNums[i] + content.AfterLines[i])
		if strings.Contains(strings.ToLower(before), needle) || strings.Contains(strings.ToLower(after), needle) {
			matches = append(matches, i)
		}
	}
	return matches
}

// findSearchMatches returns the rows of the current view (unified or split)
// that match query
func findSearchMatches(diffText string, isSplitView bool, foldState *FoldState, filePath, repoRoot, query string) []int {
	if isSplitView {
		return searchInSplitContent(getCachedSplitContent(diffText, foldState, filePath, repoRoot), query)
	}
	return searchInUnifiedContent(getCachedUnifiedContent(diffText, foldState, filePath, repoRoot), query)
}

// searchInFileLines returns the indices of the lines of a file shown in the
// file view that contain query, ignoring case like searchInUnifiedContent
func searchInFileLines(content, query string) []int {
	if query == "" {
		return nil
	}
	needle := strings.ToLower(query)
	var matches []int
	for i, line := range fileViewLines(content) {
		if strings.Contains(strings.ToLower(line), needle) {
			matches = append(matches, i)
		}
	}
	return matches
}

// refreshSearchMatches recomputes the active search's matches for the current
// view after switching between unified and split view, whose rows differ, and
// puts the cursor on the match it was at.
func refreshSearchMatches(ctx *DiffViewContext) {
	if ctx.searchQuery == nil || *ctx.searchQuery == "" || ctx.searchMatches == nil {
		return
	}
	matches := findSearchMatches(*ctx.currentDiffText, *ctx.isSplitView, ctx.foldState, *ctx.currentFile, ctx.repoRoot, *ctx.searchQuery)
	*ctx.searchMatches = matches
	if len(matches) == 0 {
		*ctx.searchMatchIndex = -1
		return
	}
	idx := *ctx.searchMatchIndex
	if idx < 0 {
		idx = 0
	}
	if idx >= len(matches) {
		idx = len(matches) - 1
	}
	*ctx.searchMatchIndex = idx
	*ctx.cursorY = matches[idx]
}

// nearestInMap returns the value of the entry whose key is closest to idx,
// preferring the first match below idx and then the one above it. Callers use
// it for display or diff lines that carry no line number of their own.
func nearestInMap(m map[int]int, idx int) (int, bool) {
	if v, ok := m[idx]; ok {
		return v, true
	}
	maxKey := 0
	for k := range m {
		if k > maxKey {
			maxKey = k
		}
	}
	for offset := 1; offset <= maxKey+1; offset++ {
		if v, ok := m[idx+offset]; ok {
			return v, true
		}
		if idx-offset >= 0 {
			if v, ok := m[idx-offset]; ok {
				return v, true
			}
		}
	}
	return 0, false
}

// diffRowsFileLineRange returns the first and last lines of the file as it
// is now that the diff pane's rows start to end show, or -1, -1 when they
// show none. A '-' line is gone from the file, so it counts as the nearest
// line that still exists; an expanded fold row shows its own line.
func diffRowsFileLineRange(ctx *DiffViewContext, start, end int) (int, int) {
	_, newLineMap := createLineNumberMapping(*ctx.currentDiffText)
	first, last := -1, -1
	add := func(num int) {
		if first == -1 || num < first {
			first = num
		}
		if num > last {
			last = num
		}
	}
	addDiffLines := func(from, to int) {
		for i := from; i <= to; i++ {
			if num, ok := nearestInMap(newLineMap, i); ok {
				add(num)
			}
		}
	}

	if *ctx.isSplitView {
		rows := getCachedSplitContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot).Rows
		for r := max(start, 0); r <= end && r < len(rows); r++ {
			switch row := rows[r]; {
			case row.FileLine > 0:
				add(row.FileLine)
			case row.DiffStart >= 0:
				addDiffLines(row.DiffStart, row.DiffEnd)
			}
		}
		return first, last
	}

	lines := getCachedUnifiedContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot).Lines
	diffIdx := 0
	for r := 0; r <= end && r < len(lines); r++ {
		line := lines[r]
		if line.FoldID != "" {
			// A fold indicator or an expanded fold line, not a diff line
			if r >= start && line.FileLine > 0 {
				add(line.FileLine)
			}
			continue
		}
		if r >= start {
			addDiffLines(diffIdx, diffIdx)
		}
		diffIdx++
	}
	return first, last
}

// focusFileList gives the focus back to the file list, drawing the diff
// pane without its cursor
func focusFileList(ctx *DiffViewContext) {
	*ctx.leftPaneFocused = true
	restoreStatus(ctx.restoreStatus)
	redrawWithoutCursor(ctx)
	ctx.updateFileListView()
	ctx.app.SetFocus(ctx.fileListView)
}

// redrawWithoutCursor draws the diff pane without its cursor, for when the
// focus goes back to the file list
func redrawWithoutCursor(ctx *DiffViewContext) {
	switch {
	case inFileView(ctx):
		ctx.viewUpdater.UpdateWithoutCursor(*ctx.currentDiffText)
	case *ctx.isSplitView:
		updateSplitViewWithoutCursor(ctx.beforeView, ctx.afterView, *ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
	default:
		updateDiffViewWithoutCursor(ctx.diffView, *ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
	}
}

// inFileView reports whether the pane shows a whole file instead of a diff
func inFileView(ctx *DiffViewContext) bool {
	_, ok := ctx.viewUpdater.(*FileViewUpdater)
	return ok
}

// copyLineReference copies file/path:XX of the cursor's line, or
// file/path:XX-YY of the lines selected, which it deselects
func copyLineReference(ctx *DiffViewContext) {
	if *ctx.currentFile == "" {
		return
	}
	start, end := *ctx.cursorY, *ctx.cursorY
	if *ctx.isSelecting {
		start, end = *ctx.selectStart, *ctx.selectEnd
	}
	if start > end {
		start, end = end, start
	}

	var startLine, endLine int
	if inFileView(ctx) {
		// File viewer mode: line number = index + 1
		startLine = start + 1
		endLine = end + 1
	} else {
		startLine, endLine = diffRowsFileLineRange(ctx, start, end)
	}

	// A row with no line of the file, such as a fold, gives the
	// path alone
	ref := *ctx.currentFile
	if startLine > 0 && startLine == endLine {
		ref = fmt.Sprintf("%s:%d", *ctx.currentFile, startLine)
	} else if startLine > 0 {
		ref = fmt.Sprintf("%s:%d-%d", *ctx.currentFile, startLine, endLine)
	}
	if err := commands.CopyToClipboard(ref); err == nil {
		ctx.updateGlobalStatus("Copied "+tview.Escape(ref), "forestgreen")
	} else {
		ctx.updateGlobalStatus("Failed to copy reference", "tomato")
	}

	if *ctx.isSelecting {
		// Deselect
		*ctx.isSelecting = false
		*ctx.selectStart = -1
		*ctx.selectEnd = -1
		if ctx.viewUpdater != nil {
			ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
		}
	}
}

// diffOnlyKey reports whether event is a key that works on a diff: staging,
// discarding, undo / redo, folding, the split view and hiding whitespace
func diffOnlyKey(event *tcell.EventKey) bool {
	if event.Key() == tcell.KeyCtrlR {
		return true
	}
	return event.Key() == tcell.KeyRune && strings.ContainsRune("aAduesw", keyRune(event))
}

// getCursorFileLineNumber returns the line number of the current file that the
// cursor sits on, for opening editors and copying path:line references. The
// answer is always a line of the file as it is now: a '-' line has no place in
// it, so the nearest line that does is used instead. Returns 0 if no line
// number can be determined.
func getCursorFileLineNumber(ctx *DiffViewContext) int {
	if ctx.currentDiffText == nil || *ctx.currentDiffText == "" {
		return 0
	}

	// File viewer mode: line number is simply cursorY + 1
	if inFileView(ctx) {
		return *ctx.cursorY + 1
	}

	cursorIdx := *ctx.cursorY

	if *ctx.isSplitView {
		// Map the row to a diff line; fold rows fall back to the diff line next to them
		content := getCachedSplitContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
		// Expanded fold rows show file lines that are not in the diff
		if cursorIdx >= 0 && cursorIdx < len(content.Rows) && content.Rows[cursorIdx].FileLine > 0 {
			return content.Rows[cursorIdx].FileLine
		}
		mapped, ok := nearestInMap(content.RowToDiffIdx(), cursorIdx)
		if !ok {
			return 0
		}
		cursorIdx = mapped
	} else if ctx.foldState != nil {
		// Expanded fold lines show file lines that are not in the diff
		if line, ok := unifiedFoldFileLine(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot, cursorIdx); ok {
			return line
		}
		// For unified view, map display index to original diff index (excluding folds)
		displayMapping := MapUnifiedDisplayToOriginalIdx(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
		// Fold indicators and expanded fold content are not diff lines and are
		// absent from the mapping, so fall back to the diff line next to them.
		mapped, ok := nearestInMap(displayMapping, cursorIdx)
		if !ok {
			return 0
		}
		cursorIdx = mapped
	}

	_, newLineMap := createLineNumberMapping(*ctx.currentDiffText)
	if num, ok := nearestInMap(newLineMap, cursorIdx); ok {
		return num
	}
	return 0
}

// performSearch executes search with current searchInput and updates matches/cursor
func performSearch(ctx *DiffViewContext) {
	query := *ctx.searchInput
	if query == "" {
		*ctx.cursorY = *ctx.searchCursorYBeforeSearch
		resetSearch(ctx)
		if ctx.viewUpdater != nil {
			ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
		}
		ctx.setGlobalStatusText("[white]/[-]")
		return
	}

	// Also update searchQuery to apply real-time search highlighting
	*ctx.searchQuery = query

	matches := findSearchMatches(*ctx.currentDiffText, *ctx.isSplitView, ctx.foldState, *ctx.currentFile, ctx.repoRoot, query)
	defer markLocalSearch(ctx)
	*ctx.searchMatches = matches

	if len(matches) > 0 {
		// Find the nearest forward match from the current cursor position
		matchIdx := 0
		for i, m := range matches {
			if m >= *ctx.searchCursorYBeforeSearch {
				matchIdx = i
				break
			}
		}
		*ctx.searchMatchIndex = matchIdx
		*ctx.cursorY = matches[matchIdx]
		if ctx.viewUpdater != nil {
			ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
		}
		ctx.setGlobalStatusText(fmt.Sprintf("[white]/%s [%d/%d][-]", tview.Escape(query), matchIdx+1, len(matches)))
	} else {
		*ctx.searchMatchIndex = -1
		*ctx.cursorY = *ctx.searchCursorYBeforeSearch
		if ctx.viewUpdater != nil {
			ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
		}
		ctx.setGlobalStatusText(fmt.Sprintf("[tomato]/%s [no match][-]", tview.Escape(query)))
	}
}

// scrollDiffPaneSideways scrolls the diff pane by columns, to the right or,
// below zero, to the left
func scrollDiffPaneSideways(ctx *DiffViewContext, columns int) {
	// Wrapped, there is nothing off the right edge
	if wrapsLines(ctx.diffView) {
		return
	}
	if *ctx.isSplitView {
		row, col := ctx.beforeView.GetScrollOffset()
		ctx.beforeView.ScrollTo(row, max(col+columns, 0))
		row2, _ := ctx.afterView.GetScrollOffset()
		ctx.afterView.ScrollTo(row2, max(col+columns, 0))
		return
	}
	row, col := ctx.diffView.GetScrollOffset()
	ctx.diffView.ScrollTo(row, max(col+columns, 0))
}

// grepFileWalkEnabled reports whether n/N may cross file boundaries, which only
// applies while a diff grep narrows the file list to matching files.
// A search of the diff pane itself, with / or the word cursor, comes first:
// until it is cleared, n/N stay in the file.
func grepFileWalkEnabled(ctx *DiffViewContext) bool {
	return ctx.advanceGrepFile != nil && ctx.diffGrepQuery != nil && *ctx.diffGrepQuery != "" && !hasLocalSearch(ctx)
}

// hasLocalSearch reports whether the diff pane searches for something of its
// own, with / or the word cursor, and not for what the file list greps
func hasLocalSearch(ctx *DiffViewContext) bool {
	if *ctx.searchQuery == "" {
		return false
	}
	if ctx.diffGrepQuery == nil || *ctx.searchQuery != *ctx.diffGrepQuery {
		return true
	}
	return ctx.localSearch == *ctx.searchQuery && ctx.localSearchFile == *ctx.currentFile
}

// recountSearchMatches finds the matches of the search again, in the diff as
// it is now: it was read again, and its rows are no longer those the matches
// were found on. The cursor stays where it is.
func recountSearchMatches(ctx *DiffViewContext) {
	if *ctx.searchQuery == "" {
		return
	}
	if inFileView(ctx) {
		*ctx.searchMatches = searchInFileLines(*ctx.currentDiffText, *ctx.searchQuery)
	} else {
		*ctx.searchMatches = findSearchMatches(*ctx.currentDiffText, *ctx.isSplitView, ctx.foldState, *ctx.currentFile, ctx.repoRoot, *ctx.searchQuery)
	}
	if *ctx.searchMatchIndex >= len(*ctx.searchMatches) {
		*ctx.searchMatchIndex = len(*ctx.searchMatches) - 1
	}
}

// markLocalSearch notes that the search of the diff pane is its own
func markLocalSearch(ctx *DiffViewContext) {
	ctx.localSearch, ctx.localSearchFile = *ctx.searchQuery, *ctx.currentFile
}

// resetSearch drops the search of the diff pane: back to what the file list
// greps while it does, with its matches in the file shown, to no search
// otherwise
func resetSearch(ctx *DiffViewContext) {
	ctx.localSearch, ctx.localSearchFile = "", ""
	*ctx.searchQuery = ""
	*ctx.searchMatches = nil
	*ctx.searchMatchIndex = -1
	if ctx.diffGrepQuery == nil || *ctx.diffGrepQuery == "" {
		return
	}
	*ctx.searchQuery = *ctx.diffGrepQuery
	if inFileView(ctx) {
		*ctx.searchMatches = searchInFileLines(*ctx.currentDiffText, *ctx.searchQuery)
	} else {
		*ctx.searchMatches = findSearchMatches(*ctx.currentDiffText, *ctx.isSplitView, ctx.foldState, *ctx.currentFile, ctx.repoRoot, *ctx.searchQuery)
	}
	// On the match the cursor is on, or the last one before it
	for i, m := range *ctx.searchMatches {
		if m <= *ctx.cursorY {
			*ctx.searchMatchIndex = i
		}
	}
}

// showSearchPosition reports the current match position in the status bar,
// naming the file as well while matches span several of them.
func showSearchPosition(ctx *DiffViewContext) {
	if ctx.setGlobalStatusText == nil {
		return
	}
	matches := *ctx.searchMatches
	if len(matches) == 0 {
		ctx.setGlobalStatusText(fmt.Sprintf("[tomato]/%s [no match][-]", tview.Escape(*ctx.searchQuery)))
		return
	}
	if grepFileWalkEnabled(ctx) {
		ctx.setGlobalStatusText(fmt.Sprintf("[white]/%s [%d/%d in %s][-]",
			tview.Escape(*ctx.searchQuery), *ctx.searchMatchIndex+1, len(matches), tview.Escape(*ctx.currentFile)))
		return
	}
	ctx.setGlobalStatusText(fmt.Sprintf("[white]/%s [%d/%d][-]", tview.Escape(*ctx.searchQuery), *ctx.searchMatchIndex+1, len(matches)))
}

// moveToNextMatch moves cursor to the next search match. While a diff grep is
// active it steps into the next matching file instead of wrapping around, and
// only wraps within the current file once no further file has matches.
func moveToNextMatch(ctx *DiffViewContext) {
	matches := *ctx.searchMatches
	atLastMatch := len(matches) == 0 || *ctx.searchMatchIndex+1 >= len(matches)
	if atLastMatch && grepFileWalkEnabled(ctx) && ctx.advanceGrepFile(1) {
		showSearchPosition(ctx)
		return
	}
	if len(matches) == 0 {
		return
	}
	*ctx.searchMatchIndex = (*ctx.searchMatchIndex + 1) % len(matches)
	*ctx.cursorY = matches[*ctx.searchMatchIndex]
	if ctx.viewUpdater != nil {
		ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
	}
	showSearchPosition(ctx)
}

// moveToPrevMatch moves cursor to the previous search match, stepping into the
// previous matching file when a diff grep is active.
func moveToPrevMatch(ctx *DiffViewContext) {
	matches := *ctx.searchMatches
	atFirstMatch := len(matches) == 0 || *ctx.searchMatchIndex <= 0
	if atFirstMatch && grepFileWalkEnabled(ctx) && ctx.advanceGrepFile(-1) {
		showSearchPosition(ctx)
		return
	}
	if len(matches) == 0 {
		return
	}
	*ctx.searchMatchIndex = (*ctx.searchMatchIndex - 1 + len(matches)) % len(matches)
	*ctx.cursorY = matches[*ctx.searchMatchIndex]
	if ctx.viewUpdater != nil {
		ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
	}
	showSearchPosition(ctx)
}

// selectionToDiffDisplayRange converts the selected view rows to the diff
// display indices (header-less, fold-less) that the staging commands expect.
// Returns -1, -1 when nothing is selected, and ok=false when the selection
// covers no diff line (only fold rows).
func selectionToDiffDisplayRange(ctx *DiffViewContext) (start, end int, ok bool) {
	start, end = *ctx.selectStart, *ctx.selectEnd
	if start < 0 || end < 0 {
		return -1, -1, true
	}
	if *ctx.isSplitView {
		// Split rows pair '-' and '+' lines and include folds, so
		// convert the selected rows to the diff lines they show
		content := getCachedSplitContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
		return content.DiffRange(start, end)
	}
	// Fold rows are not diff lines, so use the diff lines the selection spans
	if start > end {
		start, end = end, start
	}
	displayMapping := MapUnifiedDisplayToOriginalIdx(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
	diffStart, diffEnd := -1, -1
	for row := start; row <= end; row++ {
		mapped, found := displayMapping[row]
		if !found {
			continue
		}
		if diffStart < 0 {
			diffStart = mapped
		}
		diffEnd = mapped
	}
	return diffStart, diffEnd, diffStart >= 0
}

// applyDiffChange shows newDiffText after an operation changed the file's
// diff: it clears the selection, places the cursor near newCursorPos (a diff
// display index) and refreshes the file list.
func applyDiffChange(ctx *DiffViewContext, newDiffText string, newCursorPos int) {
	*ctx.currentDiffText = newDiffText

	// Deselect and update cursor position
	*ctx.isSelecting = false
	*ctx.selectStart = -1
	*ctx.selectEnd = -1

	// Cursor position boundary check
	diffGone := len(strings.TrimSpace(newDiffText)) == 0
	if *ctx.isSplitView && !diffGone {
		// newCursorPos is a diff line index; find the row showing it
		content := getCachedSplitContent(newDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot)
		newCursorPos = content.RowForDiffIdx(newCursorPos)
		if newCursorPos < 0 {
			newCursorPos = 0
		}
	} else if !diffGone {
		coloredDiff := ColorizeDiff(newDiffText)
		diffLines := util.SplitLines(coloredDiff)
		maxLines := len(diffLines) - 1
		if maxLines < 0 {
			maxLines = 0
		}
		if newCursorPos > maxLines {
			newCursorPos = maxLines
		}
		if newCursorPos < 0 {
			newCursorPos = 0
		}
	} else {
		newCursorPos = 0
	}
	*ctx.cursorY = newCursorPos

	// Redraw
	if ctx.viewUpdater != nil {
		ctx.viewUpdater.UpdateWithCursor(*ctx.currentDiffText, *ctx.cursorY)
	}

	// Internally update file list
	ctx.refreshFileList()

	if diffGone {
		// If diff is gone, fully update
		if ctx.onUpdate != nil {
			ctx.onUpdate()
		}
		return
	}

	// Save currently selected file and status
	var currentlySelectedFile string
	var currentlySelectedStatus string
	if *ctx.currentSelection >= 0 && *ctx.currentSelection < len(*ctx.fileList) {
		fileEntry := (*ctx.fileList)[*ctx.currentSelection]
		currentlySelectedFile = fileEntry.Path
		currentlySelectedStatus = fileEntry.StageStatus
	}

	// Redraw file list
	ctx.updateFileListView()

	// Restore selection position (search by both filename and status)
	newSelection := -1
	for i, fileEntry := range *ctx.fileList {
		if fileEntry.Path == currentlySelectedFile && fileEntry.StageStatus == currentlySelectedStatus {
			newSelection = i
			break
		}
	}
	if newSelection >= 0 {
		*ctx.currentSelection = newSelection
	} else if *ctx.currentSelection >= len(*ctx.fileList) {
		*ctx.currentSelection = len(*ctx.fileList) - 1
	}

	// Update file list again if selection position changed
	ctx.updateFileListView()
}

// discardSelectedLines reverts the selected changes in the working tree after
// asking for confirmation. Discarded changes cannot be undone, as undo only
// restores the index.
func discardSelectedLines(ctx *DiffViewContext) {
	if *ctx.currentFile == "" || len(strings.TrimSpace(*ctx.currentDiffText)) == 0 {
		return
	}
	if *ctx.currentStatus == "staged" {
		ctx.updateGlobalStatus("Cannot discard staged changes. Use 'a' to unstage first.", "tomato")
		return
	}
	if !*ctx.isSelecting {
		ctx.updateGlobalStatus("Select lines with 'V' to discard them", "yellow")
		return
	}

	selectStart, selectEnd, ok := selectionToDiffDisplayRange(ctx)
	if !ok || !commands.HasChangesInRange(*ctx.currentDiffText, selectStart, selectEnd) {
		ctx.updateGlobalStatus("No changes to discard in the selection", "yellow")
		return
	}

	file := *ctx.currentFile
	status := *ctx.currentStatus
	diffText := *ctx.currentDiffText

	returnToDiff := func() {
		ctx.app.SetRoot(ctx.mainView, true)
		if *ctx.isSplitView {
			ctx.app.SetFocus(ctx.splitViewFlex)
		} else {
			ctx.app.SetFocus(ctx.diffView)
		}
	}

	modal := tview.NewModal().
		SetText("Discard the selected changes in " + file + "?\nThis cannot be undone.").
		AddButtons([]string{"Discard", "Cancel"}).
		SetDoneFunc(func(buttonIndex int, buttonLabel string) {
			returnToDiff()
			if buttonLabel != "Discard" {
				return
			}

			err := commands.DiscardSelectedLines(commands.DiscardSelectedLinesParams{
				SelectStart:     selectStart,
				SelectEnd:       selectEnd,
				CurrentFile:     file,
				CurrentDiffText: diffText,
				RepoRoot:        ctx.repoRoot,
			})
			if err != nil {
				ctx.updateGlobalStatus(err.Error(), "tomato")
				return
			}

			var newDiffText string
			ctx.updateCurrentDiffText(file, status, ctx.repoRoot, &newDiffText, *ctx.ignoreWhitespace)
			applyDiffChange(ctx, newDiffText, selectStart)
			ctx.updateGlobalStatus("Selected changes discarded", "forestgreen")
		})

	pages := tview.NewPages().
		AddPage("main", ctx.mainView, true, true).
		AddPage("modal", modal, true, true)
	ctx.app.SetRoot(pages, true)
}
