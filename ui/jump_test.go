package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestJumpList(t *testing.T) {
	var l jumpList
	a, b, c := jumpPoint{path: "a", row: 1}, jumpPoint{path: "b", row: 2}, jumpPoint{path: "c", row: 3}

	if _, ok := l.goBack(a); ok {
		t.Fatal("goBack() on an empty list went somewhere")
	}
	// go from a to b, then from b to c
	l.record(a)
	l.record(b)
	if to, ok := l.goBack(c); !ok || to != b {
		t.Fatalf("goBack(c) = %v, %v; want b", to, ok)
	}
	if to, ok := l.goBack(b); !ok || to != a {
		t.Fatalf("goBack(b) = %v, %v; want a", to, ok)
	}
	if to, ok := l.goForward(a); !ok || to != b {
		t.Fatalf("goForward(a) = %v, %v; want b", to, ok)
	}
	// A new jump from b leaves nothing to go forward to
	l.record(b)
	if _, ok := l.goForward(a); ok {
		t.Error("goForward() after a new jump went somewhere")
	}
	if to, ok := l.goBack(a); !ok || to != b {
		t.Errorf("goBack() after a new jump = %v, %v; want b", to, ok)
	}
}

func TestShowLineInDiffOpensTheFold(t *testing.T) {
	repo := t.TempDir()
	content := ""
	for i := 1; i <= 40; i++ {
		content += "line\n"
	}
	if err := os.WriteFile(filepath.Join(repo, "f.go"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	diff := "diff --git a/f.go b/f.go\n--- a/f.go\n+++ b/f.go\n@@ -38,3 +38,3 @@\n line\n-old\n+line\n line\n"
	ctx := newWordCursorContext(diff)
	ctx.repoRoot = repo
	ctx.viewUpdater.(*UnifiedViewUpdater).repoRoot = repo
	defer InvalidateUnifiedContentCache()
	InvalidateUnifiedContentCache()

	// Line 39 is in the hunk, line 5 in the fold above it
	if !showLineInDiff(ctx, 39) || rowFileLines(ctx)[*ctx.cursorY] != 39 {
		t.Fatalf("showLineInDiff(39): cursor on row %d, want the row of line 39", *ctx.cursorY)
	}
	if !showLineInDiff(ctx, 5) || rowFileLines(ctx)[*ctx.cursorY] != 5 {
		t.Fatalf("showLineInDiff(5): cursor on row %d, want the row of line 5 in the opened fold", *ctx.cursorY)
	}
	if showLineInDiff(ctx, 400) {
		t.Error("showLineInDiff(400) = true for a line the file does not have")
	}
}
