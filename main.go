package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	dbg "runtime/debug"
	"strings"
	"syscall"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/sukechannnn/giff/comments"
	"github.com/sukechannnn/giff/git"
	"github.com/sukechannnn/giff/ui"
	"github.com/sukechannnn/giff/util"
)

var version = "dev"

func main() {
	// `giff comment ...` is the command line of the comments left with 'i', for
	// Claude Code to read and answer
	if len(os.Args) > 1 && os.Args[1] == "comment" {
		os.Exit(comments.Run(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}

	var watch, noWatch bool
	var showVersion bool
	flag.BoolVar(&noWatch, "no-watch", false, "Do not refresh when files change")
	// Watching is the default: these are still taken from when it was not
	flag.BoolVar(&watch, "watch", true, "Refresh when files change (the default)")
	flag.BoolVar(&watch, "w", true, "Refresh when files change (shorthand)")
	flag.BoolVar(&showVersion, "v", false, "Show version")
	flag.Parse()

	if showVersion {
		if version == "dev" {
			if info, ok := dbg.ReadBuildInfo(); ok && info.Main.Version != "(devel)" {
				version = info.Main.Version
			}
		}
		fmt.Printf("%s\n", version)
		return
	}

	// Read-only git commands (status, diff) opportunistically take index.lock
	// to refresh the index. In watch mode they run every few seconds and make
	// the user's own git commands fail with "index.lock: File exists".
	// Operations that really write the index still lock it.
	os.Setenv("GIT_OPTIONAL_LOCKS", "0")

	// Create shell snapshot for terminal command aliases
	util.CreateShellSnapshot()
	defer util.CleanupShellSnapshot()

	// Detect the Git repository root. Missing repo is only fatal if the user
	// did not also pass a file path to open directly — external paths can be
	// viewed without a surrounding git repo.
	repoPath, repoErr := git.FindGitRoot(".")
	if repoErr != nil && flag.NArg() == 0 {
		log.Fatalf("Git repository not found: %v", repoErr)
	}

	app := tview.NewApplication()

	// SIGINT (Ctrl+c) signal handler
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT)
	go func() {
		<-sigChan
		log.Println("SIGINT received, cleaning up and exiting...")
		util.CleanupShellSnapshot()
		app.Stop()
		os.Exit(0)
	}()

	// Application-level key input capture (Ctrl+c workaround)
	app.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyCtrlC {
			log.Println("Ctrl+c captured at application level, sending SIGINT...")
			gid, err := syscall.Getpgid(os.Getpid())
			if err == nil {
				syscall.Kill(-gid, syscall.SIGINT)
			}
			return nil // Stop propagating the event
		}
		return event // Process other events normally
	})

	// Get files with changes. Skip entirely if no repo was found — we only
	// reach this point when an external file argument was supplied.
	var stagedFiles, modifiedFiles, untrackedFiles []git.FileInfo
	if repoErr == nil {
		var err error
		stagedFiles, modifiedFiles, untrackedFiles, err = git.GetChangedFiles(repoPath)
		if err != nil {
			log.Fatalf("Failed to get modified files: %v", err)
		}
	}

	// Resolve an optional file argument. A path inside the repo with pending
	// changes opens in diff view; anything else (outside the repo, untouched
	// in-repo files, or any file when no repo is present) opens in file view.
	var initialFile, externalFile string
	if args := flag.Args(); len(args) > 0 {
		abs, err := filepath.Abs(args[0])
		if err != nil {
			fmt.Fprintf(os.Stderr, "giff: %v\n", err)
			os.Exit(1)
		}
		if _, err := os.Stat(abs); err != nil {
			fmt.Fprintf(os.Stderr, "giff: %v\n", err)
			os.Exit(1)
		}

		if repoErr == nil {
			rel, relErr := filepath.Rel(repoPath, abs)
			if relErr == nil {
				rel = filepath.ToSlash(rel)
				if rel != ".." && !strings.HasPrefix(rel, "../") &&
					fileInChangedList(rel, stagedFiles, modifiedFiles, untrackedFiles) {
					initialFile = rel
				}
			}
		}
		if initialFile == "" {
			externalFile = abs
		}
	}

	// Without a real repo, fall back to the external file's parent so that
	// UI components expecting a non-empty repoRoot still get a valid value.
	if repoErr != nil {
		repoPath = filepath.Dir(externalFile)
	}

	initialView := ui.RootEditor(app, stagedFiles, modifiedFiles, untrackedFiles, repoPath, watch && !noWatch, initialFile, externalFile)
	app.SetRoot(initialView, true)
	ui.EnableMouse(app, initialView)

	// Run the application only once in main
	if err := app.Run(); err != nil {
		log.Fatalf("Error running application: %v", err)
	}
}

func fileInChangedList(path string, lists ...[]git.FileInfo) bool {
	for _, list := range lists {
		for _, fi := range list {
			if fi.Path == path {
				return true
			}
		}
	}
	return false
}
