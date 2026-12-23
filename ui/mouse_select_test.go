package ui

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/sukechannnn/giff/comments"
)

func TestDragWithinAComment(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	const listWidth, width, height = 10, 40, 20
	screen.SetSize(listWidth+width, height)

	repo := t.TempDir()
	t.Setenv("GIFF_COMMENTS_DIR", t.TempDir())
	answer := "The answer is long enough to be wrapped in here, twice.\n日本語の段落も、折り返した行をつないでコピーします。\n- one\n- two"
	c, err := comments.Add(repo, comments.Comment{Path: "a.go", StartLine: 1, EndLine: 1, Question: "why?"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := comments.SetAnswer(repo, c.ID, answer); err != nil {
		t.Fatal(err)
	}

	list := tview.NewTextView().SetText("the list\nof files")
	view := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	text := "1 ● +code\n"
	block := commentBlock(commentsOf(repo), width)
	for _, line := range block {
		text += line + "\n"
	}
	view.SetText(text + "2 │ +more")
	root := tview.NewFlex().AddItem(list, listWidth, 0, false).AddItem(withFitTitle(view, view.Box), 0, 1, true)
	root.SetRect(0, 0, listWidth+width, height)
	root.Draw(screen)

	split, wrote := false, "+code"
	commentHosts[view] = &DiffViewContext{repoRoot: repo, isSplitView: &split, currentDiffText: &wrote}
	rootView, screenNow = root, screen
	t.Cleanup(func() {
		delete(commentHosts, view)
		rootView, screenNow, mouseDrag = nil, nil, nil
	})

	drag := func(x0, y0, x1, y1 int) string {
		d := startDrag(x0, y0)
		if d == nil {
			t.Fatalf("startDrag(%d, %d) = nil", x0, y0)
		}
		d.moveTo(x1, y1)
		return d.text(screen)
	}
	last := len(block) // the bottom of the comment, under the row of the code
	if got := drag(listWidth, 3, 200, height+5); got != answer {
		t.Errorf("dragged over the answer = %q, want %q", got, answer)
	}
	if got := drag(listWidth+width-1, last, 0, 3); got != answer {
		t.Errorf("dragged up over the answer = %q, want %q", got, answer)
	}
	if got := drag(listWidth, 0, listWidth+width-1, last+1); got != "code\nmore" {
		t.Errorf("dragged over the code = %q, want it without the comment", got)
	}
	if got := drag(0, 0, listWidth+width-1, 1); got != "the list\nof files" {
		t.Errorf("dragged over the list = %q, want the list alone", got)
	}
}
