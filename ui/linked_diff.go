package ui

import (
	"reflect"
	"time"

	"github.com/rivo/tview"
	"github.com/sukechannnn/giff/git"
)

// linkedDiff is what makes a read-only diff the linked one, the pull request
// diff and the local changes as one: its files may be untracked, what is not
// pushed yet is marked, and it is read again as the files change
type linkedDiff struct {
	// untracked reports whether the file at path is untracked, and so shown
	// as added whole
	untracked func(path string) bool
	// localChange tells what of the diff of the file at path is not
	// pushed yet
	localChange func(path string) git.LocalChange
	// stale reports whether the diff is no longer that of the branch checked
	// out: another one was switched to outside giff
	stale func() bool
	// reopen opens the linked diff anew in place of this one, which leave
	// closes
	reopen func(leave func())
}

// linkedReloadInterval is how often the linked diff looks for changes
const linkedReloadInterval = 2 * time.Second

// localMark is the mark on the line number of a line not pushed yet
const localMark = "[darkorange]┃[-]"

// rowBaseLines returns, for every row of the diff pane, the line of the file
// before the change that the row removes, 0 for a row that removes none
func rowBaseLines(ctx *DiffViewContext) []int {
	oldLineMap, newLineMap := createLineNumberMapping(*ctx.currentDiffText)
	removed := func(diffIdx int) int {
		if _, kept := newLineMap[diffIdx]; kept {
			return 0
		}
		return oldLineMap[diffIdx]
	}
	if *ctx.isSplitView {
		rows := getCachedSplitContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot).Rows
		lines := make([]int, len(rows))
		for r, row := range rows {
			if row.FileLine > 0 || row.DiffStart < 0 {
				continue
			}
			for i := row.DiffStart; i <= row.DiffEnd && lines[r] == 0; i++ {
				lines[r] = removed(i)
			}
		}
		return lines
	}
	content := getCachedUnifiedContent(*ctx.currentDiffText, ctx.foldState, *ctx.currentFile, ctx.repoRoot).Lines
	lines := make([]int, len(content))
	diffIdx := 0
	for r, line := range content {
		if line.FoldID != "" {
			continue
		}
		if line.LineType == '-' {
			lines[r] = removed(diffIdx)
		}
		diffIdx++
	}
	return lines
}

// localRows returns the rows of the diff pane that show a line not pushed
// yet: those of the after side, and in split view those of the before side
// apart, which shows the lines removed. Both are nil outside the linked diff
// and in the file view.
func localRows(ctx *DiffViewContext) (after, before map[int]bool) {
	if ctx.localChange == nil || inFileView(ctx) {
		return nil, nil
	}
	change, ok := ctx.localChange()
	if !ok {
		return nil, nil
	}
	after, before = map[int]bool{}, map[int]bool{}
	removals := before
	if !*ctx.isSplitView {
		// One pane shows both
		removals = after
	}
	if change.Any() {
		for r, line := range rowFileLines(ctx) {
			// A fold shows lines no commit of the branch changed
			if line > 0 && change.Added(line) {
				after[r] = true
			}
		}
	}
	if !change.All {
		for r, line := range rowBaseLines(ctx) {
			if line > 0 && change.Removed(line) {
				removals[r] = true
			}
		}
	}
	return after, before
}

// startLinkedReload reads the linked diff again every few seconds while the
// view is open, until stop is closed, and shows what changed: the files, the
// diff of the one shown, and what of it is not pushed. hasKeys reports
// whether the view has the keys: behind another view or a dialog, it waits.
func startLinkedReload(app *tview.Application, s readOnlyReloadState, linked *linkedDiff, stop <-chan struct{}, leave func(), hasKeys func() bool, readDiff func(path string) string, local func() (git.LocalChange, string), setLocal func(git.LocalChange, string)) {
	go func() {
		ticker := time.NewTicker(linkedReloadInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
			// Read off the UI goroutine, as git takes its time
			path := make(chan string, 1)
			app.QueueUpdate(func() { path <- *s.currentFile })
			var shown string
			select {
			case shown = <-path:
			case <-stop:
				return
			}
			// On another branch, the diff is another one altogether
			if linked.stale != nil && linked.reopen != nil && linked.stale() {
				reopened := make(chan bool, 1)
				app.QueueUpdateDraw(func() {
					select {
					case <-stop:
						reopened <- true
						return
					default:
					}
					// Behind another view or a dialog, it waits
					if !hasKeys() {
						reopened <- false
						return
					}
					linked.reopen(leave)
					reopened <- true
				})
				if <-reopened {
					return
				}
				continue
			}
			newFiles, err := s.reload()
			if err != nil {
				continue
			}
			newDiff, newLocal := "", git.LocalChange{}
			if shown != "" {
				newDiff, newLocal = readDiff(shown), linked.localChange(shown)
			}
			app.QueueUpdateDraw(func() {
				select {
				case <-stop:
					return
				default:
				}
				// The whole file shown with f is read by itself, and the
				// file may have changed while git read
				if !hasKeys() || inFileView(s.diffContext) || *s.currentFile != shown {
					return
				}
				oldLocal, oldLocalFile := local()
				filesChanged := !reflect.DeepEqual(*s.files, newFiles)
				localChanged := shown != "" && (oldLocalFile != shown || !reflect.DeepEqual(oldLocal, newLocal))
				if !filesChanged && !localChanged && newDiff == *s.diffText {
					return
				}
				if shown != "" {
					setLocal(newLocal, shown)
				}
				applyReadOnlyReload(s, newFiles, newDiff)
				// The marks change with a push, though the diff does not
				redrawPaneAsIs(s.diffContext)
			})
		}
	}()
}
