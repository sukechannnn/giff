package ui

import "github.com/rivo/tview"

// pasteAtOnce makes text pasted into input, a text area or an input field,
// go in as a whole rather than key by key, each of them drawn: the terminal
// is asked to tell a paste from typing while input has the keys. Elsewhere it
// is not, so the searches typed on the status line still take a paste.
func pasteAtOnce(app *tview.Application, input interface {
	SetFocusFunc(func()) *tview.Box
	SetBlurFunc(func()) *tview.Box
}) {
	// Off the event loop: tview holds its lock while it blurs. What has the
	// keys by then decides, so going from one input to another keeps it on.
	sync := func() {
		go func() {
			switch app.GetFocus().(type) {
			case *tview.TextArea, *tview.InputField:
				app.EnablePaste(true)
			default:
				app.EnablePaste(false)
			}
		}()
	}
	input.SetFocusFunc(sync)
	input.SetBlurFunc(sync)
}
