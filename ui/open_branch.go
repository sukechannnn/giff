package ui

import (
	"github.com/rivo/tview"
	"github.com/sukechannnn/giff/git"
)

// openBranchInBrowser opens the pull request of the branch checked out in
// the browser, or the branch on GitHub when it has none, and tells through
// status, which takes a message and its color
func openBranchInBrowser(app *tview.Application, repoRoot string, status func(string, string)) {
	if status == nil {
		status = func(string, string) {}
	}
	status("Opening the pull request...", "dimgray")
	go func() {
		opened, err := git.OpenBranchInBrowser(repoRoot)
		app.QueueUpdateDraw(func() {
			if err != nil {
				status("Failed to open the pull request: "+tview.Escape(err.Error()), "tomato")
				return
			}
			status("Opened "+tview.Escape(opened), "forestgreen")
		})
	}()
}
