package ui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rivo/tview"
)

// openInEditor opens the file at path of the repository in $EDITOR, or
// vim when it is not set, on line when it is not 0, and returns once the
// editor is closed
func openInEditor(app *tview.Application, repoRoot, path string, line int) error {
	editor := strings.TrimSpace(os.Getenv("EDITOR"))
	if editor == "" {
		editor = "vim"
	}
	cmd := editorCommand(editor, path, line)
	cmd.Dir = repoRoot
	var err error
	app.Suspend(func() {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		err = cmd.Run()
	})
	// Not found or not executable, as the shell tells it. Any other status is
	// the editor's own: it ran.
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() == 126 || exit.ExitCode() == 127) {
		return fmt.Errorf("failed to run the editor (%s)", editor)
	}
	return nil
}

// editorCommand is the command that opens path in editor. The shell reads
// editor, as Git has it do, since it may come with options: "code --wait".
func editorCommand(editor, path string, line int) *exec.Cmd {
	args := append([]string{"-c", editor + ` "$@"`, editor}, editorArgs(editor, path, line)...)
	return exec.Command("sh", args...)
}

// editorArgs is what to pass editor to open path on line, each editor having
// its own way to be told the line. One not known here gets the path alone.
func editorArgs(editor, path string, line int) []string {
	if fields := strings.Fields(editor); line > 0 && len(fields) > 0 {
		switch filepath.Base(fields[0]) {
		case "vi", "vim", "nvim", "nano", "emacs", "emacsclient":
			return []string{fmt.Sprintf("+%d", line), path}
		case "code", "code-insiders", "cursor", "codium", "windsurf":
			return []string{"-g", fmt.Sprintf("%s:%d", path, line)}
		case "zed", "subl", "hx":
			return []string{fmt.Sprintf("%s:%d", path, line)}
		}
	}
	return []string{path}
}
