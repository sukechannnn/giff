package ui

import (
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// answeringMark goes before what says that Claude Code is answering. It moves
// while it is on the screen: only its cell is written over once the screen is
// drawn, so the diff under it is not built again for each frame.
const answeringMark = "✻"

// answeringFrames are what the mark turns into, one after the other
var answeringFrames = []rune("·✢✶✻✽✻✶✢")

const answeringFrameInterval = 150 * time.Millisecond

// answeringTickPending is whether the draw of the next frame is on its way.
// Like the marks, it is only touched while drawing or in a queued update.
var answeringTickPending bool

// animateAnsweringMarks draws the marks on the screen as the frame of now,
// and has the screen drawn again for the next one. With no mark on the screen
// nothing is scheduled, and giff goes back to drawing only when needed.
func animateAnsweringMarks(app *tview.Application, screen tcell.Screen) {
	if !drawAnsweringMarks(screen, time.Now()) || answeringTickPending {
		return
	}
	answeringTickPending = true
	time.AfterFunc(answeringFrameInterval, func() {
		app.QueueUpdateDraw(func() { answeringTickPending = false })
	})
}

// drawAnsweringMarks writes the frame of now over the marks on the screen,
// and returns whether there is any. A mark is told from the same character in
// a file by its color.
func drawAnsweringMarks(screen tcell.Screen, now time.Time) bool {
	mark, gold := []rune(answeringMark)[0], tcell.GetColor("gold")
	frame := answeringFrames[now.UnixMilli()/answeringFrameInterval.Milliseconds()%int64(len(answeringFrames))]
	found := false
	width, height := screen.Size()
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r, _, style, _ := screen.GetContent(x, y)
			if r != mark {
				continue
			}
			if fg, _, _ := style.Decompose(); fg != gold {
				continue
			}
			screen.SetContent(x, y, frame, nil, style)
			found = true
		}
	}
	return found
}
