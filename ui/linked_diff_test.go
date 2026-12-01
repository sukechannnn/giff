package ui

import (
	"reflect"
	"testing"

	"github.com/sukechannnn/giff/git"
)

func TestLocalRows(t *testing.T) {
	diff := "diff --git a/f.go b/f.go\n--- a/f.go\n+++ b/f.go\n@@ -1,4 +1,4 @@\n one\n-two\n+TWO\n three\n-four\n+FOUR\n"
	rows := func(ctx *DiffViewContext) (after, before []int) {
		a, b := localRows(ctx)
		for r := 0; r < 10; r++ {
			if a[r] {
				after = append(after, r)
			}
			if b[r] {
				before = append(before, r)
			}
		}
		return after, before
	}

	// Outside the linked diff, nothing is marked
	ctx := newWordCursorContext(diff)
	if after, before := rows(ctx); after != nil || before != nil {
		t.Errorf("localRows() outside the linked diff = %v, %v", after, before)
	}

	// Nothing differs from what is pushed and no commit pushed touched the
	// base: the remote still has the lines removed, so their removal is not pushed
	ctx.localChange = func() (git.LocalChange, bool) { return git.LocalChange{}, true }
	if after, before := rows(ctx); !reflect.DeepEqual(after, []int{1, 4}) || before != nil {
		t.Errorf("localRows() in the unified view = %v, %v; want the rows of the lines removed", after, before)
	}
	if got := rowBaseLines(ctx); !reflect.DeepEqual(got, []int{0, 2, 0, 0, 4, 0}) {
		t.Errorf("rowBaseLines() = %v", got)
	}

	// An untracked file is not pushed at all
	ctx.localChange = func() (git.LocalChange, bool) { return git.LocalChange{All: true}, true }
	if after, _ := rows(ctx); !reflect.DeepEqual(after, []int{0, 2, 3, 5}) {
		t.Errorf("localRows() of an untracked file = %v, want every line of the file", after)
	}

	// Not known for the file shown: nothing yet
	ctx.localChange = func() (git.LocalChange, bool) { return git.LocalChange{All: true}, false }
	if after, before := rows(ctx); after != nil || before != nil {
		t.Errorf("localRows() while unknown = %v, %v", after, before)
	}
}
