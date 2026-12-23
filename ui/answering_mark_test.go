package ui

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/sukechannnn/giff/comments"
)

func TestDrawAnsweringMarks(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(60, 6)
	draw := func(status string) {
		screen.Clear()
		view := tview.NewTextView().SetDynamicColors(true)
		view.SetRect(0, 0, 60, 6)
		text := "✻ in a file\n"
		for _, line := range commentBlock([]comments.Comment{{Status: status}}, 60) {
			text += line + "\n"
		}
		view.SetText(text).Draw(screen)
	}
	at := func(x, y int) rune {
		r, _, _, _ := screen.GetContent(x, y)
		return r
	}

	for i, want := range answeringFrames {
		draw(comments.StatusInProgress)
		if !drawAnsweringMarks(screen, time.UnixMilli(int64(i)*answeringFrameInterval.Milliseconds())) {
			t.Fatal("drawAnsweringMarks() = false while Claude Code is answering")
		}
		if got := at(4, 1); got != want {
			t.Errorf("frame %d = %q, want %q", i, got, want)
		}
		if got := at(0, 0); got != '✻' {
			t.Errorf("the character in the file = %q, want it as it is", got)
		}
	}

	draw(comments.StatusAnswered)
	if drawAnsweringMarks(screen, time.UnixMilli(0)) {
		t.Error("drawAnsweringMarks() = true with no comment being answered")
	}
}
