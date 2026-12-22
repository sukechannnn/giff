package ui

import (
	"reflect"
	"testing"
)

func TestEditorArgs(t *testing.T) {
	for _, c := range []struct {
		editor string
		line   int
		want   []string
	}{
		{"vim", 3, []string{"+3", "a b.go"}},
		{"/usr/local/bin/nvim -u NONE", 3, []string{"+3", "a b.go"}},
		{"code --wait", 3, []string{"-g", "a b.go:3"}},
		{"zed", 3, []string{"a b.go:3"}},
		{"ed", 3, []string{"a b.go"}},
		{"vim", 0, []string{"a b.go"}},
	} {
		if got := editorArgs(c.editor, "a b.go", c.line); !reflect.DeepEqual(got, c.want) {
			t.Errorf("editorArgs(%q, %d) = %q, want %q", c.editor, c.line, got, c.want)
		}
	}
}

// The options of $EDITOR are its own arguments, and a path with a space is one
func TestEditorCommand(t *testing.T) {
	out, err := editorCommand("printf '[%s]' --wait", "a b.go", 0).Output()
	if err != nil || string(out) != "[--wait][a b.go]" {
		t.Errorf("got %q, %v", out, err)
	}
}
