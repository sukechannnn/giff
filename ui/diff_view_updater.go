package ui

import (
	"fmt"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/rivo/tview"
	"github.com/sukechannnn/giff/util"
)

// DiffViewUpdater interface for updating diff views
type DiffViewUpdater interface {
	UpdateWithoutCursor(diffText string)
	UpdateWithCursor(diffText string, cursorY int)
	UpdateWithSelection(diffText string, cursorY int, selectStart int, selectEnd int, isSelecting bool)
}

// UnifiedViewUpdater implements DiffViewUpdater for unified diff view
type UnifiedViewUpdater struct {
	diffView    *tview.TextView
	foldState   *FoldState
	filePath    *string
	repoRoot    string
	searchQuery *string // search query (for character-level highlighting)
}

// NewUnifiedViewUpdater creates a new UnifiedViewUpdater
func NewUnifiedViewUpdater(diffView *tview.TextView, foldState *FoldState, filePath *string, repoRoot string) *UnifiedViewUpdater {
	return &UnifiedViewUpdater{
		diffView:  diffView,
		foldState: foldState,
		filePath:  filePath,
		repoRoot:  repoRoot,
	}
}

// UpdateWithoutCursor updates unified view without cursor
func (u *UnifiedViewUpdater) UpdateWithoutCursor(diffText string) {
	filePath := ""
	if u.filePath != nil {
		filePath = *u.filePath
	}
	updateDiffViewWithoutCursor(u.diffView, diffText, u.foldState, filePath, u.repoRoot)
}

// UpdateWithCursor updates unified view with cursor
func (u *UnifiedViewUpdater) UpdateWithCursor(diffText string, cursorY int) {
	filePath := ""
	if u.filePath != nil {
		filePath = *u.filePath
	}
	var query string
	if u.searchQuery != nil {
		query = *u.searchQuery
	}
	renderUnifiedView(u.diffView, diffText, cursorY, -1, -1, false, u.foldState, filePath, u.repoRoot, query)
}

// UpdateWithSelection updates unified view with selection
func (u *UnifiedViewUpdater) UpdateWithSelection(diffText string, cursorY int, selectStart int, selectEnd int, isSelecting bool) {
	filePath := ""
	if u.filePath != nil {
		filePath = *u.filePath
	}
	var query string
	if u.searchQuery != nil {
		query = *u.searchQuery
	}
	renderUnifiedView(u.diffView, diffText, cursorY, selectStart, selectEnd, isSelecting, u.foldState, filePath, u.repoRoot, query)
}

// SplitViewUpdater implements DiffViewUpdater for split diff view
type SplitViewUpdater struct {
	beforeView  *tview.TextView
	afterView   *tview.TextView
	foldState   *FoldState
	filePath    *string
	repoRoot    string
	searchQuery *string // search query (for character-level highlighting)
}

// NewSplitViewUpdater creates a new SplitViewUpdater
func NewSplitViewUpdater(beforeView, afterView *tview.TextView, foldState *FoldState, filePath *string, repoRoot string, searchQuery *string) *SplitViewUpdater {
	return &SplitViewUpdater{
		beforeView:  beforeView,
		afterView:   afterView,
		foldState:   foldState,
		filePath:    filePath,
		repoRoot:    repoRoot,
		searchQuery: searchQuery,
	}
}

// query returns the current search query, or "" without one
func (s *SplitViewUpdater) query() string {
	if s.searchQuery == nil {
		return ""
	}
	return *s.searchQuery
}

// UpdateWithoutCursor updates split view without cursor
func (s *SplitViewUpdater) UpdateWithoutCursor(diffText string) {
	filePath := ""
	if s.filePath != nil {
		filePath = *s.filePath
	}
	renderSplitView(s.beforeView, s.afterView, diffText, -1, -1, -1, false, s.foldState, filePath, s.repoRoot, "")
}

// UpdateWithCursor updates split view with cursor
func (s *SplitViewUpdater) UpdateWithCursor(diffText string, cursorY int) {
	filePath := ""
	if s.filePath != nil {
		filePath = *s.filePath
	}
	renderSplitView(s.beforeView, s.afterView, diffText, cursorY, -1, -1, false, s.foldState, filePath, s.repoRoot, s.query())
}

// UpdateWithSelection updates split view with selection
func (s *SplitViewUpdater) UpdateWithSelection(diffText string, cursorY int, selectStart int, selectEnd int, isSelecting bool) {
	filePath := ""
	if s.filePath != nil {
		filePath = *s.filePath
	}
	renderSplitView(s.beforeView, s.afterView, diffText, cursorY, selectStart, selectEnd, isSelecting, s.foldState, filePath, s.repoRoot, s.query())
}

// ----------↓↓↓ unified_view_functions ↓↓↓----------

// unifiedContentCache caches the generated unified view content to avoid regeneration on cursor moves
var unifiedContentCache struct {
	diffText string
	filePath string
	content  *UnifiedViewContent
}

func getCachedUnifiedContent(diffText string, foldState *FoldState, filePath, repoRoot string) *UnifiedViewContent {
	if unifiedContentCache.diffText == diffText && unifiedContentCache.filePath == filePath && unifiedContentCache.content != nil {
		return unifiedContentCache.content
	}
	oldLineMap, newLineMap := createLineNumberMapping(diffText)
	content := generateUnifiedViewContent(diffText, oldLineMap, newLineMap, foldState, filePath, repoRoot)
	unifiedContentCache.diffText = diffText
	unifiedContentCache.filePath = filePath
	unifiedContentCache.content = content
	return content
}

// InvalidateUnifiedContentCache clears the unified content cache (call when fold state changes)
func InvalidateUnifiedContentCache() {
	unifiedContentCache.content = nil
}

func updateDiffViewWithoutCursor(diffView *tview.TextView, diffText string, foldState *FoldState, filePath, repoRoot string) {
	renderUnifiedView(diffView, diffText, -1, -1, -1, false, foldState, filePath, repoRoot, "")
}

// updateDiffViewHighlighted renders the unified view with the given query
// highlighted, used while the file list still holds the focus and a diff grep
// is narrowing it.
func updateDiffViewHighlighted(diffView *tview.TextView, diffText string, cursorY int, foldState *FoldState, filePath, repoRoot, searchQuery string) {
	renderUnifiedView(diffView, diffText, cursorY, -1, -1, false, foldState, filePath, repoRoot, searchQuery)
}

func updateDiffViewWithCursor(diffView *tview.TextView, diffText string, cursorY int, foldState *FoldState, filePath, repoRoot string) {
	renderUnifiedView(diffView, diffText, cursorY, -1, -1, false, foldState, filePath, repoRoot, "")
}

func updateDiffViewWithSelection(diffView *tview.TextView, diffText string, cursorY int, selectStart int, selectEnd int, isSelecting bool, foldState *FoldState, filePath, repoRoot string) {
	renderUnifiedView(diffView, diffText, cursorY, selectStart, selectEnd, isSelecting, foldState, filePath, repoRoot, "")
}

func renderUnifiedView(diffView *tview.TextView, diffText string, cursorY int, selectStart int, selectEnd int, isSelecting bool, foldState *FoldState, filePath, repoRoot string, searchQuery string) {
	// The comments show on the pane once it is drawn
	defer decorateComments(diffView, cursorY)
	syncWrap(diffView)
	diffView.Clear()

	content := getCachedUnifiedContent(diffText, foldState, filePath, repoRoot)

	for i, line := range content.Lines {
		var bg string
		var lineNumFg string
		highlightedRow := false // the cursor or a selected row
		if isSelecting && isLineSelected(i, selectStart, selectEnd) {
			bg = "dimgrey"
			lineNumFg = string(util.MainTextColor)
			highlightedRow = true
		} else if i == cursorY {
			bg = string(util.CursorLineColor)
			lineNumFg = string(util.MainTextColor)
			highlightedRow = true
		} else if line.BgColor != "" {
			bg = line.BgColor
			lineNumFg = "dimgray"
		}

		// Apply character-level highlighting if search query exists
		lineContent := line.Content
		if searchQuery != "" && !line.IsFoldIndicator {
			lineContent = highlightSearchInTaggedText(lineContent, searchQuery)
		}

		if bg != "" {
			lineNum := util.ReplaceBackground(line.LineNumber, bg)
			var highlighted string
			if searchQuery != "" {
				highlighted = util.ReplaceBackgroundPreserving(lineContent, bg, []string{util.SearchHighlightBg})
			} else {
				highlighted = util.ReplaceBackground(lineContent, bg)
			}
			if highlightedRow {
				highlighted = util.EnsureReadableForeground(highlighted, bg)
			}
			diffView.Write([]byte("[" + lineNumFg + ":" + bg + "]" + lineNum + highlighted + strings.Repeat(" ", 500) + "[-:-]\n"))
		} else {
			diffView.Write([]byte("[dimgray]" + line.LineNumber + "[-]" + lineContent + "\n"))
		}
	}

	// Wrapped, a row is not a line of the view: the scroll follows the
	// cursor once the rows are wrapped
	if wrapsLines(diffView) {
		return
	}

	// Adjust scroll position (keep cursor visible)
	_, _, _, height := diffView.GetInnerRect()
	currentRow, _ := diffView.GetScrollOffset()

	// If cursor is below the screen
	if cursorY >= currentRow+height-1 {
		diffView.ScrollTo(cursorY-height+2, 0)
	}
	// If cursor is above the screen
	if cursorY < currentRow {
		diffView.ScrollTo(cursorY, 0)
	}
}

// getUnifiedViewLineCount gets valid line count for unified view
func getUnifiedViewLineCount(diffText string) int {
	oldLineMap, newLineMap := createLineNumberMapping(diffText)
	content := generateUnifiedViewContent(diffText, oldLineMap, newLineMap, nil, "", "")
	return len(content.Lines)
}

// ----------↑↑↑ unified_view_functions ↑↑↑----------

// ----------↓↓↓ split_view_functions ↓↓↓----------

// splitContentCache caches the generated split view content to avoid regeneration on cursor moves
var splitContentCache struct {
	diffText string
	filePath string
	content  *SplitViewContent
}

func getCachedSplitContent(diffText string, foldState *FoldState, filePath, repoRoot string) *SplitViewContent {
	if splitContentCache.diffText == diffText && splitContentCache.filePath == filePath && splitContentCache.content != nil {
		return splitContentCache.content
	}
	oldLineMap, newLineMap := createLineNumberMapping(diffText)
	content := generateSplitViewContent(diffText, oldLineMap, newLineMap, foldState, filePath, repoRoot)
	splitContentCache.diffText = diffText
	splitContentCache.filePath = filePath
	splitContentCache.content = content
	return content
}

// InvalidateSplitContentCache clears the split content cache (call when fold state changes)
func InvalidateSplitContentCache() {
	splitContentCache.content = nil
}

// getSplitViewLineCount gets valid line count for split view
func getSplitViewLineCount(diffText string, foldState *FoldState, filePath, repoRoot string) int {
	content := getCachedSplitContent(diffText, foldState, filePath, repoRoot)
	return len(content.BeforeLines)
}

func updateSplitViewWithoutCursor(beforeView, afterView *tview.TextView, diffText string, foldState *FoldState, filePath, repoRoot string) {
	renderSplitView(beforeView, afterView, diffText, -1, -1, -1, false, foldState, filePath, repoRoot, "")
}

// updateSplitViewHighlighted renders the split view with the given query
// highlighted, used while the file list still holds the focus and a diff grep
// is narrowing it.
func updateSplitViewHighlighted(beforeView, afterView *tview.TextView, diffText string, cursorY int, foldState *FoldState, filePath, repoRoot, searchQuery string) {
	renderSplitView(beforeView, afterView, diffText, cursorY, -1, -1, false, foldState, filePath, repoRoot, searchQuery)
}

// updateSplitViewWithCursor updates split view with cursor
func updateSplitViewWithCursor(beforeView, afterView *tview.TextView, diffText string, cursorY int, foldState *FoldState, filePath, repoRoot string) {
	renderSplitView(beforeView, afterView, diffText, cursorY, -1, -1, false, foldState, filePath, repoRoot, "")
}

func renderSplitView(beforeView, afterView *tview.TextView, diffText string, cursorY int, selectStart int, selectEnd int, isSelecting bool, foldState *FoldState, filePath, repoRoot string, searchQuery string) {
	// The comments show on the pane once it is drawn
	defer decorateComments(afterView, cursorY)
	syncWrap(afterView)
	beforeView.Clear()
	afterView.Clear()

	content := getCachedSplitContent(diffText, foldState, filePath, repoRoot)
	beforeLines := content.BeforeLines
	afterLines := content.AfterLines
	beforeLineNums := content.BeforeLineNums
	afterLineNums := content.AfterLineNums

	// Get actual index of cursor line (simplified)
	// cursorY is treated as a display line index
	cursorIndex := -1
	if cursorY >= 0 && cursorY < len(beforeLines) {
		cursorIndex = cursorY
	}

	// Update display
	writeSplitSide(beforeView, beforeLines, beforeLineNums, content.Rows, cursorIndex, selectStart, selectEnd, isSelecting, searchQuery)
	writeSplitSide(afterView, afterLines, afterLineNums, content.Rows, cursorIndex, selectStart, selectEnd, isSelecting, searchQuery)

	// Wrapped, the scroll follows the cursor once the rows are wrapped
	if wrapsLines(afterView) {
		return
	}

	// Synchronize scroll position
	if cursorIndex >= 0 {
		_, _, _, height := beforeView.GetInnerRect()
		currentRow, _ := beforeView.GetScrollOffset()

		// If cursor is below the screen
		if cursorIndex >= currentRow+height-1 {
			scrollPos := cursorIndex - height + 2
			beforeView.ScrollTo(scrollPos, 0)
			afterView.ScrollTo(scrollPos, 0)
		}
		// If cursor is above the screen
		if cursorIndex < currentRow {
			beforeView.ScrollTo(cursorIndex, 0)
			afterView.ScrollTo(cursorIndex, 0)
		}
	} else {
		// Without cursor, scroll to top
		beforeView.ScrollTo(0, 0)
		afterView.ScrollTo(0, 0)
	}
}

// writeSplitSide writes one side of the split view, highlighting searchQuery
// matches so they stay visible on the cursor, selected and fold rows too
func writeSplitSide(view *tview.TextView, lines, lineNums []string, rows []SplitViewRow, cursorIndex, selectStart, selectEnd int, isSelecting bool, searchQuery string) {
	preserve := []string{util.SearchHighlightBg}
	fill := func(line, bg string) string {
		if searchQuery != "" {
			return util.ReplaceBackgroundPreserving(line, bg, preserve)
		}
		return util.ReplaceBackground(line, bg)
	}
	// The cursor and selected rows also keep their text readable
	fillReadable := func(line, bg string) string {
		return util.EnsureReadableForeground(fill(line, bg), bg)
	}

	for i, line := range lines {
		// Add line number
		lineNum := lineNums[i] + " │ "
		if searchQuery != "" && !rows[i].IsFoldIndicator {
			line = highlightSearchInTaggedText(line, searchQuery)
		}

		if isSelecting && isLineSelected(i, selectStart, selectEnd) {
			// Selected line: replace background with dimgrey
			view.Write([]byte("[" + string(util.MainTextColor) + ":dimgrey]" + lineNum + "[-:-]" + fillReadable(line, "dimgrey") + "[-:-]\n"))
		} else if cursorIndex >= 0 && i == cursorIndex {
			// Cursor line: replace background with the cursor color
			cursorBg := string(util.CursorLineColor)
			view.Write([]byte("[" + string(util.MainTextColor) + ":" + cursorBg + "]" + lineNum + "[-:-]" + fillReadable(line, cursorBg) + "[-:-]\n"))
		} else if bg := rows[i].BgColor; bg != "" {
			// Expanded fold row: fill the whole row like unified view does
			view.Write([]byte("[dimgray:" + bg + "]" + lineNum + "[-:-]" + fill(line, bg) + "[:" + bg + "]" + strings.Repeat(" ", 500) + "[-:-]\n"))
		} else {
			view.Write([]byte("[dimgray]" + lineNum + "[-]" + line + "\n"))
		}
	}
}

// ----------↑↑↑ split_view_functions ↑↑↑----------

// isLineSelected checks if line is in selection range
func isLineSelected(index, start, end int) bool {
	if start == -1 || end == -1 {
		return false
	}
	min := start
	max := end
	if min > max {
		min, max = max, min
	}
	return index >= min && index <= max
}

// createLineNumberMapping creates line number mapping from diff text
func createLineNumberMapping(diffText string) (map[int]int, map[int]int) {
	oldLineMap := make(map[int]int)
	newLineMap := make(map[int]int)

	lines := strings.Split(diffText, "\n")
	displayLine := 0
	var oldLineNum, newLineNum int
	inHunk := false

	for _, line := range lines {
		// Skip header lines (same logic as ColorizeDiff)
		if strings.HasPrefix(line, "diff --git") ||
			strings.HasPrefix(line, "index ") ||
			strings.HasPrefix(line, "--- ") ||
			strings.HasPrefix(line, "+++ ") ||
			strings.HasPrefix(line, "@@") {
			// Get line numbers from hunk header
			if strings.HasPrefix(line, "@@") {
				// @@ -oldStart,oldCount +newStart,newCount @@
				var oldStart, newStart int
				fmt.Sscanf(line, "@@ -%d", &oldStart)
				parts := strings.Split(line, " +")
				if len(parts) >= 2 {
					fmt.Sscanf(parts[1], "%d", &newStart)
				}
				oldLineNum = oldStart
				newLineNum = newStart
				inHunk = true
			}
			continue
		}

		if !inHunk {
			continue
		}

		// Actual diff lines (only count lines displayed by ColorizeDiff)
		if strings.HasPrefix(line, "-") {
			oldLineMap[displayLine] = oldLineNum
			oldLineNum++
		} else if strings.HasPrefix(line, "+") {
			newLineMap[displayLine] = newLineNum
			newLineNum++
		} else {
			// Lines starting with space or other lines (context lines)
			oldLineMap[displayLine] = oldLineNum
			newLineMap[displayLine] = newLineNum
			oldLineNum++
			newLineNum++
		}

		displayLine++
	}

	return oldLineMap, newLineMap
}

// FileViewUpdater implements DiffViewUpdater for file content viewing
type FileViewUpdater struct {
	diffView    *tview.TextView
	filePath    *string
	searchQuery *string
	// blame, if non-nil, returns the blame gutter of the file shown, nil
	// while it is not shown
	blame func() []string
	// onCursor, if non-nil, is called with the line the cursor is put on
	onCursor func(cursorY int)
}

func (f *FileViewUpdater) UpdateWithoutCursor(content string) {
	renderFileViewWithGutter(f.diffView, content, -1, -1, -1, false, *f.filePath, f.getSearchQuery(), f.gutter())
}

func (f *FileViewUpdater) UpdateWithCursor(content string, cursorY int) {
	renderFileViewWithGutter(f.diffView, content, cursorY, -1, -1, false, *f.filePath, f.getSearchQuery(), f.gutter())
	f.cursorMoved(cursorY)
}

func (f *FileViewUpdater) UpdateWithSelection(content string, cursorY int, selectStart int, selectEnd int, isSelecting bool) {
	renderFileViewWithGutter(f.diffView, content, cursorY, selectStart, selectEnd, isSelecting, *f.filePath, f.getSearchQuery(), f.gutter())
	f.cursorMoved(cursorY)
}

func (f *FileViewUpdater) gutter() []string {
	if f.blame != nil {
		return f.blame()
	}
	return nil
}

func (f *FileViewUpdater) cursorMoved(cursorY int) {
	if f.onCursor != nil && cursorY >= 0 {
		f.onCursor(cursorY)
	}
}

func (f *FileViewUpdater) getSearchQuery() string {
	if f.searchQuery != nil {
		return *f.searchQuery
	}
	return ""
}

// renderFileView renders file content with syntax highlighting and line numbers
func renderFileView(diffView *tview.TextView, content string, cursorY int, selectStart int, selectEnd int, isSelecting bool, filePath string, searchQuery string) {
	renderFileViewWithGutter(diffView, content, cursorY, selectStart, selectEnd, isSelecting, filePath, searchQuery, nil)
}

// renderFileViewWithGutter renders the file like renderFileView, with
// gutter[i], when gutter is non-nil, to the left of line i: the blame
func renderFileViewWithGutter(diffView *tview.TextView, content string, cursorY int, selectStart int, selectEnd int, isSelecting bool, filePath string, searchQuery string, gutter []string) {
	// The comments show on the pane once it is drawn
	defer decorateComments(diffView, cursorY)
	syncWrap(diffView)
	diffView.Clear()

	if content == "" {
		diffView.SetText("[dimgray]Empty file[-]")
		return
	}

	lines := strings.Split(content, "\n")
	// Remove trailing empty line from Split
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	// Tokenize for syntax highlighting
	var allTokens [][]chroma.Token
	if filePath != "" {
		allTokens = util.TokenizeCode(filePath, lines)
	}

	// Calculate line number width
	maxDigits := len(fmt.Sprintf("%d", len(lines)))

	for i, line := range lines {
		lineNum := fmt.Sprintf("[dimgray]%*d │ [-]", maxDigits, i+1)
		prefix := ""
		if gutter != nil {
			if i < len(gutter) {
				prefix = gutter[i] + " "
			} else {
				prefix = strings.Repeat(" ", blameGutterWidth+1)
			}
		}

		var lineContent string
		if allTokens != nil && i < len(allTokens) && len(allTokens[i]) > 0 {
			lineContent = util.RenderHighlightedLine(allTokens[i], "")
		} else {
			lineContent = tview.Escape(line)
		}

		// Apply search highlighting
		if searchQuery != "" {
			lineContent = highlightSearchInTaggedText(lineContent, searchQuery)
		}

		// Apply cursor/selection background
		bg := ""
		lineNumFg := "dimgray"
		if isSelecting && isLineSelected(i, selectStart, selectEnd) {
			bg = "dimgrey"
			lineNumFg = string(util.MainTextColor)
		} else if cursorY >= 0 && i == cursorY {
			bg = string(util.CursorLineColor)
			lineNumFg = string(util.MainTextColor)
		}

		if bg != "" {
			highlighted := util.ReplaceBackground(lineContent, bg)
			if searchQuery != "" {
				highlighted = util.ReplaceBackgroundPreserving(lineContent, bg, []string{util.SearchHighlightBg})
			}
			highlighted = util.EnsureReadableForeground(highlighted, bg)
			diffView.Write([]byte("[:" + bg + "]" + prefix + "[" + lineNumFg + ":" + bg + "]" + fmt.Sprintf("%*d │ ", maxDigits, i+1) + highlighted + strings.Repeat(" ", 500) + "[-:-]\n"))
		} else {
			diffView.Write([]byte(prefix + lineNum + lineContent + "\n"))
		}
	}

	// Scroll to keep cursor visible
	if cursorY >= 0 && !wrapsLines(diffView) {
		_, _, _, height := diffView.GetInnerRect()
		currentRow, _ := diffView.GetScrollOffset()
		if cursorY >= currentRow+height-1 {
			diffView.ScrollTo(cursorY-height+2, 0)
		} else if cursorY < currentRow {
			diffView.ScrollTo(cursorY, 0)
		}
	}
}
