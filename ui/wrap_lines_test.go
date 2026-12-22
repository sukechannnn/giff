package ui

import (
	"strings"
	"testing"

	"github.com/rivo/tview"
	"github.com/sukechannnn/giff/util"
)

func plainLines(w wrappedRow) []string {
	var out []string
	for _, l := range w.lines {
		out = append(out, util.StripTviewTags(l))
	}
	return out
}

func TestWrapTaggedLineWrapsUnderTheText(t *testing.T) {
	// 5 columns of line number, then 26 letters into 12 columns of text
	w := wrapTaggedLine("[dimgray] 1 │ [-][red]abcdefghijklm[-]nopqrstuvwxyz", 17)
	got := plainLines(w)
	want := []string{" 1 │ abcdefghijkl", "     mnopqrstuvwx", "     yz"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("wrapped to\n%q\nwant\n%q", got, want)
	}
	// The second line goes on in red, after line numbers in their own colour
	if !strings.HasPrefix(w.lines[1], styleReset+"[dimgray]     [-][red]m") {
		t.Errorf("second line = %q", w.lines[1])
	}
	for _, l := range w.lines {
		if width := tview.TaggedStringWidth(l); width > 17 {
			t.Errorf("%q is %d wide", l, width)
		}
	}
}

func TestWrapTaggedLineLeavesAShortRowAsItIs(t *testing.T) {
	line := "[dimgray] 1 │ [-]short"
	w := wrapTaggedLine(line, 40)
	if len(w.lines) != 1 || w.lines[0] != line {
		t.Errorf("wrapped to %q", w.lines)
	}
}

func TestWrapTaggedLineFillsARowWithItsBackground(t *testing.T) {
	line := "[white:blue] 1 │ abcdefghijklmno" + strings.Repeat(" ", rowPaddingColumns) + "[-:-]"
	w := wrapTaggedLine(line, 17)
	got := plainLines(w)
	want := []string{" 1 │ abcdefghijkl", "     mno         "}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("wrapped to\n%q\nwant\n%q", got, want)
	}
	if plain := util.StripTviewTags(w.blank); plain != strings.Repeat(" ", 17) {
		t.Errorf("blank line = %q", plain)
	}
}

func TestWrapTaggedLineKeepsBracketsAndWideCharacters(t *testing.T) {
	// "[red[]" shows as "[red]", and a wide character is not cut in two
	w := wrapTaggedLine("1 │ ab[red[]cdef日本語", 15)
	got := plainLines(w)
	want := []string{"1 │ ab[red]cdef", "    日本語"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("wrapped to\n%q\nwant\n%q", got, want)
	}
}

func TestPaneLayoutTellsRowsFromLines(t *testing.T) {
	// Row 0 on 1 line, row 1 on 3, row 2 on 1
	l := &paneLayout{offsets: []int{0, 1, 4, 5}}
	for line, row := range []int{0, 1, 1, 1, 2, 2} {
		if got := l.rowAt(line); got != row {
			t.Errorf("rowAt(%d) = %d, want %d", line, got, row)
		}
	}
	if got := l.first(2); got != 4 {
		t.Errorf("first(2) = %d, want 4", got)
	}
	var none *paneLayout
	if none.first(3) != 3 || none.rowAt(3) != 3 {
		t.Error("a pane not wrapped has a row a line")
	}
}

func TestWrapTaggedLineStopsTabsWhereTheViewDoes(t *testing.T) {
	// The tab after 6 columns goes up to the 8th
	w := wrapTaggedLine("1 │ +\tabcdefghijklmnop", 20)
	got := plainLines(w)
	want := []string{"1 │ +   abcdefghijkl", "    mnop"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("wrapped to\n%q\nwant\n%q", got, want)
	}
}
