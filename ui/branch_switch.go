package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/sukechannnn/giff/git"
	"github.com/sukechannnn/giff/ui/commands"
	"github.com/sukechannnn/giff/util"
)

// branchPickerRows is how many branches the picker lists at once
const branchPickerRows = 16

// branchLabel is how the picker lists b: its name, its pull request, and
// where it is on the chain of bases of the current branch
func branchLabel(b git.Branch) string {
	// The branches of the issue the current one works on stand out, with a
	// line rather than the dot that tells of comments
	label := "  " + tview.Escape(b.Name)
	switch {
	case b.Current:
		label = "[steelblue]┃[-] " + tview.Escape(b.Name)
	case b.SameIssue:
		label = "[deepskyblue]┃[-] " + tview.Escape(b.Name)
	}
	if b.PR != nil {
		label += fmt.Sprintf("  [%s]#%d[-] %s%s", util.FileListTitleColor, b.PR.Number, pullRequestState(*b.PR), tview.Escape(b.PR.Title))
	}
	switch {
	case b.BaseDepth == 1:
		label += fmt.Sprintf("  [%s](base)[-]", util.ModeTitleColor)
	case b.BaseDepth > 1:
		label += fmt.Sprintf("  [%s](base of base ×%d)[-]", util.ModeTitleColor, b.BaseDepth-1)
	}
	return label
}

// pullRequestState is what became of a pull request, to show before its
// title
func pullRequestState(pr git.PullRequest) string {
	switch {
	case pr.State == "MERGED":
		return "[mediumpurple](merged)[-] "
	case pr.State == "CLOSED":
		return "[tomato](closed)[-] "
	case pr.IsDraft:
		return "[gray](draft)[-] "
	case pr.ReviewDecision == "APPROVED":
		return "[forestgreen](approved)[-] "
	case pr.ReviewDecision == "CHANGES_REQUESTED":
		return "[tomato](changes requested)[-] "
	}
	return "[forestgreen](open)[-] "
}

// branchMatches reports whether b has query in its name or its pull
// request's number or title, ignoring case
func branchMatches(b git.Branch, query string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	text := b.Name
	if b.Issue > 0 {
		text += fmt.Sprintf(" #%d", b.Issue)
	}
	if b.SameIssue {
		text += " same issue"
	}
	if b.PR != nil {
		text += fmt.Sprintf(" #%d %s %s", b.PR.Number, b.PR.Title, stripTviewTags(pullRequestState(*b.PR)))
	}
	return strings.Contains(strings.ToLower(text), query)
}

// showNotice shows text in a box over view, for the views that do not show
// the status line of the main view. It returns fail, which turns the box
// into a message that any key dismisses, and done, which takes the box away;
// both give the keys back to focusBack. hold keeps the box, with another
// text and the keys, until another view takes the place of this one.
func showNotice(app *tview.Application, view, focusBack tview.Primitive, text string) (fail func(text string), done func(), hold func(text string)) {
	background := util.ModalBackgroundColor.ToTcellColor()
	box := tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter)
	box.SetBackgroundColor(background)
	box.SetBorder(true).SetBorderColor(tcell.GetColor(string(util.CommitAreaBorderColor)))
	box.SetText("[dimgray]" + text + "[-]")
	rows := tview.NewFlex().SetDirection(tview.FlexRow)
	closed := false
	done = func() {
		if closed {
			return
		}
		closed = true
		setRoot(app, view)
		app.SetFocus(focusBack)
	}
	fail = func(text string) {
		if closed {
			return
		}
		// A message of several lines, such as the files in the way of a
		// checkout, is shown whole and from the left
		if lines := strings.Count(text, "\n") + 1; lines > 1 {
			box.SetTextAlign(tview.AlignLeft)
			rows.ResizeItem(box, lines+2, 0)
		}
		box.SetText("[tomato]" + text + "[-]")
		box.SetTitle(" press any key ")
		box.SetInputCapture(func(*tcell.EventKey) *tcell.EventKey {
			done()
			return nil
		})
	}
	hold = func(text string) {
		box.SetText("[dimgray]" + text + "[-]")
		app.SetFocus(box)
	}
	// Keys wait until the box is gone
	box.SetInputCapture(func(*tcell.EventKey) *tcell.EventKey { return nil })
	rows.AddItem(nil, 0, 1, false).
		AddItem(box, 3, 0, true).
		AddItem(nil, 0, 1, false)
	modal := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(rows, 0, 8, true).
		AddItem(nil, 0, 1, false)
	pages := tview.NewPages().
		AddPage("main", view, true, true).
		AddPage("notice", modal, true, true)
	setRoot(app, pages)
	app.SetFocus(box)
	return fail, done, hold
}

// showBranchPicker lists branches over mainView. Enter calls onPick with the
// selected one, Esc closes the picker and gives focus back to focusBack, and
// '/' narrows the list by name or pull request. It returns what lists the
// branches anew, for when the pull requests are in: loading tells whether
// they are still awaited. The selection stays on its branch, and nothing
// happens once the picker is closed.
func showBranchPicker(app *tview.Application, repoRoot string, mainView, focusBack tview.Primitive, branches []git.Branch, current string, loading bool, onPick func(git.Branch)) (update func(branches []git.Branch, loading bool)) {
	closed := false
	closePicker := func() {
		closed = true
		setRoot(app, mainView)
		app.SetFocus(focusBack)
	}

	background := util.ModalBackgroundColor.ToTcellColor()
	borderColor := tcell.GetColor(string(util.CommitAreaBorderColor))

	list := tview.NewList().ShowSecondaryText(false).SetHighlightFullLine(true)
	list.SetBackgroundColor(background)
	list.SetMainTextStyle(tcell.StyleDefault.Foreground(util.MainTextColor.ToTcellColor()).Background(background))
	list.SetSelectedBackgroundColor(tcell.GetColor(string(util.CursorLineColor)))
	// While the filter is typed into, the selection is drawn as in a pane
	// without focus, so it is clear which one the keys go to
	list.SetFocusFunc(func() { list.SetSelectedBackgroundColor(tcell.GetColor(string(util.CursorLineColor))) })
	list.SetBlurFunc(func() { list.SetSelectedBackgroundColor(tcell.GetColor(string(util.NotSelectedFileLineColor))) })

	filter := tview.NewInputField().SetLabel("/")
	pasteAtOnce(app, filter)
	filter.SetBackgroundColor(background)
	filter.SetLabelStyle(tcell.StyleDefault.Foreground(util.MainTextColor.ToTcellColor()).Background(background))
	filter.SetFieldStyle(tcell.StyleDefault.Foreground(util.MainTextColor.ToTcellColor()).Background(background))

	// The branches the filter lets through, in the order of the list
	var shown []git.Branch
	fill := func() {
		shown = shown[:0]
		list.Clear()
		for _, b := range branches {
			if branchMatches(b, filter.GetText()) {
				shown = append(shown, b)
				list.AddItem(branchLabel(b), "", 0, nil)
			}
		}
	}
	fill()
	// From the branch checked out, its neighbours are a key away
	for i, b := range shown {
		if b.Current {
			list.SetCurrentItem(i)
			break
		}
	}

	list.SetSelectedFunc(func(i int, _, _ string, _ rune) {
		if i < len(shown) {
			closePicker()
			onPick(shown[i])
		}
	})
	// copied tells in the title of the picker what y copied or o opened
	var copied func(text string)
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch {
		case event.Key() == tcell.KeyRune && keyRune(event) == 'y':
			// The name of the branch, to paste elsewhere
			if i := list.GetCurrentItem(); i >= 0 && i < len(shown) {
				if err := commands.CopyToClipboard(shown[i].Name); err == nil {
					copied("[forestgreen]Copied " + tview.Escape(shown[i].Name) + "[-]")
				} else {
					copied("[tomato]Failed to copy the branch name[-]")
				}
			}
			return nil
		case event.Key() == tcell.KeyRune && keyRune(event) == 'o':
			// The pull request of the branch, or the branch, in the browser
			if i := list.GetCurrentItem(); i >= 0 && i < len(shown) {
				b := shown[i]
				copied("[dimgray]Opening " + tview.Escape(b.Name) + "...[-]")
				go func() {
					opened, err := b.OpenInBrowser(repoRoot)
					app.QueueUpdateDraw(func() {
						if err != nil {
							copied("[tomato]Failed to open: " + tview.Escape(err.Error()) + "[-]")
							return
						}
						copied("[forestgreen]Opened " + tview.Escape(opened) + "[-]")
					})
				}()
			}
			return nil
		case event.Key() == tcell.KeyEsc && filter.GetText() != "":
			filter.SetText("")
			fill()
			return nil
		case event.Key() == tcell.KeyEsc, event.Key() == tcell.KeyRune && keyRune(event) == 'q':
			closePicker()
			return nil
		case event.Key() == tcell.KeyRune && keyRune(event) == '/':
			app.SetFocus(filter)
			return nil
		case event.Key() == tcell.KeyRune && keyRune(event) == 'j':
			return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
		case event.Key() == tcell.KeyRune && keyRune(event) == 'k':
			return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
		}
		return event
	})

	filter.SetChangedFunc(func(string) { fill() })
	filter.SetDoneFunc(func(key tcell.Key) {
		// Narrowed down to one, Enter switches to it right away
		if key == tcell.KeyEnter && len(shown) == 1 {
			closePicker()
			onPick(shown[0])
			return
		}
		if key == tcell.KeyEsc {
			filter.SetText("")
			fill()
		}
		app.SetFocus(list)
	})
	filter.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		// Pick from the narrowed list without leaving the filter
		switch event.Key() {
		case tcell.KeyDown, tcell.KeyCtrlN:
			list.SetCurrentItem(min(list.GetCurrentItem()+1, max(list.GetItemCount()-1, 0)))
			return nil
		case tcell.KeyUp, tcell.KeyCtrlP:
			list.SetCurrentItem(max(list.GetCurrentItem()-1, 0))
			return nil
		}
		return event
	})

	box := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(filter, 1, 0, false).
		AddItem(list, 0, 1, true)
	box.SetBackgroundColor(background)
	box.SetBorder(true).SetBorderColor(borderColor)
	// Short, as a title too long for the box is cut at both ends: the
	// branch checked out is in the bar at the top
	// titleLoading is what the title last told of the loading
	titleLoading := false
	setTitle := func(loading bool) {
		titleLoading = loading
		title := "Switch branch"
		same, issue := 0, 0
		for _, b := range branches {
			if b.SameIssue && !b.Current {
				same++
				issue = b.Issue
			}
		}
		if same > 0 {
			title += fmt.Sprintf("  [deepskyblue]┃ %d more of issue #%d[-]", same, issue)
		}
		if loading {
			title += "  [gray]updating PRs...[-]"
		}
		box.SetTitle(" " + title + "  (Enter:switch  o:open PR  y:copy name  /:filter  Esc:cancel) ")
	}
	// The message gives the title back after a while, unless another one
	// took its place
	told := 0
	copied = func(text string) {
		box.SetTitle(" " + text + " ")
		told++
		mine := told
		go func() {
			time.Sleep(3 * time.Second)
			app.QueueUpdateDraw(func() {
				if !closed && told == mine {
					setTitle(titleLoading)
				}
			})
		}()
	}
	setTitle(loading)
	update = func(fresh []git.Branch, loading bool) {
		if closed {
			return
		}
		// The selection stays on its branch
		selected := ""
		if i := list.GetCurrentItem(); i >= 0 && i < len(shown) {
			selected = shown[i].Name
		}
		branches = fresh
		fill()
		for i, b := range shown {
			if b.Name == selected {
				list.SetCurrentItem(i)
				break
			}
		}
		setTitle(loading)
	}

	// Centred over the main view, which shows around it
	// Tall enough for the pull requests' branches still to come
	height := min(len(branches), branchPickerRows) + 3
	if loading {
		height = branchPickerRows + 3
	}
	modal := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(box, height, 0, true).
			AddItem(nil, 0, 1, false), 0, 8, true).
		AddItem(nil, 0, 1, false)

	pages := tview.NewPages().
		AddPage("main", mainView, true, true).
		AddPage("branches", modal, true, true)
	setRoot(app, pages)
	app.SetFocus(list)
	return update
}
